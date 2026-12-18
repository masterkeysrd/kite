package devtools_test

import (
	"bufio"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/devtools/inspector"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	term "github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/termtest"
)

func routes(target inspector.Target) *http.ServeMux {
	mux := http.NewServeMux()
	devtools.NewDevToolsServer(target, inspector.New(target)).SetupRoutes(mux)
	return mux
}

func fetch(t *testing.T, mux http.Handler, path string, flush func()) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	done := make(chan struct{})
	go func() { mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil)); close(done) }()
	timeout := time.NewTimer(2 * time.Second)
	defer timeout.Stop()
	for {
		select {
		case <-timeout.C:
			t.Fatal("blocked inspection")
		case <-done:
			return w
		default:
			flush()
			runtime.Gosched()
		}
	}
}

func TestAutomation(t *testing.T) {
	for _, port := range []string{"gfx", "term"} {
		t.Run(port, func(t *testing.T) {
			var target inspector.Target
			var flush func()
			windowStatus := http.StatusNotFound
			if port == "gfx" {
				env := gfxtest.New(t, gfxtest.Config{
					Headless: gfxtest.WindowConfig{Caps: backend.CapScreenCoords},
				})
				field := element.TextInput("abc").WithAccessibleLabel("IME input")
				env.Window.Body().AppendChild(field)
				env.Flush()
				field.Focus()
				target, flush = env.Window.InspectorTarget(), env.Window.Flush
				windowStatus = http.StatusOK
			} else {
				env := termtest.New(t, termtest.Config{})
				env.Mount(term.Input("abc"))
				env.Flush()
				target, flush = env.Engine, env.Flush
			}
			mux := routes(target)
			before, _ := target.InspectionFrame()
			for _, tc := range []struct {
				path     string
				status   int
				contains string
			}{
				{"idle", 200, `"idle":true`}, {"window", windowStatus, ""},
				{"query?q=role=textbox", 200, `"value":"abc"`},
				{"query?q=id=absent", 200, "[]"}, {"query?q=bad", 400, ""}, {"idle?timeout=-1s", 400, ""},
			} {
				w := fetch(t, mux, "/debug/"+tc.path, flush)
				if w.Code != tc.status || !strings.Contains(w.Body.String(), tc.contains) {
					t.Errorf("%s: %d %s", tc.path, w.Code, w.Body.String())
				}
				if port == "gfx" && tc.path == "query?q=role=textbox" &&
					!strings.Contains(w.Body.String(), `"screen":{`) {
					t.Errorf("missing mapped rectangle: %s", w.Body.String())
				}
				if tc.path == "idle" {
					if after, _ := target.InspectionFrame(); after <= before {
						t.Error("no presentation")
					}
				}
			}
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/debug/idle?timeout=1ms", nil))
			if w.Code != 408 {
				t.Errorf("stopped loop: %d", w.Code)
			}
			flush()
		})
	}
}

func TestQueryComposition(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{})
	field := element.TextInput("").WithAccessibleLabel("IME input")
	env.Window.Body().AppendChild(field)
	env.Flush()
	field.Focus()
	env.Window.HandleBackendInput(&backend.RawCompositionEvent{Phase: backend.CompositionStart})
	env.Window.HandleBackendInput(&backend.RawCompositionEvent{
		Phase: backend.CompositionUpdate, Preedit: "に", Cursor: 3, CursorHidden: true,
		Clauses: []event.CompositionClause{{Start: 0, End: 3, Kind: event.ClauseTarget}},
	})
	mux := routes(env.Window.InspectorTarget())
	path := "/debug/query?q=" + url.QueryEscape(`role=textbox name="IME input"`)
	w := fetch(t, mux, path, env.Window.Flush)
	var rows []struct {
		Focused bool
		Value   string
		Preedit struct {
			Text        string
			Start, End  int
			Targets     [][2]int
			CaretHidden bool
		}
	}
	if err := json.Unmarshal(w.Body.Bytes(), &rows); err != nil || len(rows) != 1 {
		t.Fatalf("query: %s (%v)", w.Body.String(), err)
	}
	p := rows[0].Preedit
	if !rows[0].Focused || rows[0].Value != "" || p.Text != "に" || p.Start != 0 || p.End != 3 ||
		!p.CaretHidden || len(p.Targets) != 1 || p.Targets[0] != [2]int{0, 3} {
		t.Error(w.Body.String())
	}
}

func TestEventStream(t *testing.T) {
	env := termtest.New(t, termtest.Config{})
	field := term.Input("")
	env.Mount(field)
	env.Flush()
	srv := httptest.NewServer(routes(env.Engine))
	defer srv.Close()
	resp, err := getOnLoop(env.Engine, srv.URL+"/debug/events?types=input")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	env.User().Type(field, "z")
	line := make(chan string, 1)
	go func() { v, _ := bufio.NewReader(resp.Body).ReadString('\n'); line <- v }()
	select {
	case v := <-line:
		if !strings.Contains(v, `"input":"z"`) || !strings.Contains(v, `"type":"input"`) {
			t.Error(v)
		}
	case <-time.After(time.Second):
		t.Error("missing input event")
	}
}

func TestExactAddress(t *testing.T) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	for _, addr := range []string{l.Addr().String(), "0.0.0.0:0"} {
		env := termtest.New(t, termtest.Config{})
		opts := devtools.Options{ServerAddr: addr, ExactAddress: true}
		if _, err := devtools.Install(env.Engine, opts); err == nil {
			t.Errorf("accepted %s", addr)
		}
	}
}
