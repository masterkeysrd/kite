package devtools_test

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/devtools/inspector"
	"github.com/masterkeysrd/kite/devtools/kdp"
	"github.com/masterkeysrd/kite/devtools/protocol"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	term "github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/termtest"
)

const automationTimeout = 2 * time.Second

func routes(target inspector.Target) *http.ServeMux {
	mux := http.NewServeMux()
	devtools.NewDevToolsServer(target, inspector.New(target)).SetupRoutes(mux)

	return mux
}

func automation(t *testing.T, target inspector.Target, flush func()) (fixture, *kdp.Client) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), automationTimeout)
	t.Cleanup(cancel)
	server := httptest.NewServer(routes(target))
	t.Cleanup(server.Close)

	list, err := kdp.List(ctx, server.URL)
	if err != nil || len(list) != 1 {
		t.Fatal(list, err)
	}

	client, err := kdp.Dial(ctx, list[0].URL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)

	return fixture{t: t, ctx: ctx, flush: flush}, client
}

func singleMatch(f fixture, client *kdp.Client, selector string) uint64 {
	f.t.Helper()
	nodes := invoke(f, client.DOMQuery, kdp.DOMQueryParams{Q: selector}, 0).Nodes
	if len(nodes) != 1 || nodes[0] == 0 {
		f.t.Fatalf("%s: expected one handle, got %v", selector, nodes)
	}

	return nodes[0]
}

func TestAutomation(t *testing.T) {
	for _, port := range []string{"gfx", "term"} {
		t.Run(port, func(t *testing.T) {
			checkAutomation(t, port)
		})
	}
}

func checkAutomation(t *testing.T, port string) {
	var target inspector.Target
	var flush func()
	windowCode := protocol.UnsupportedPort
	if port == "gfx" {
		env := gfxtest.New(t, gfxtest.Config{
			Headless: gfxtest.WindowConfig{Caps: backend.CapScreenCoords},
		})
		field := element.TextInput("abc").WithAccessibleLabel("IME input")
		env.Window.Body().AppendChild(field)
		env.Flush()
		field.Focus()
		target, flush = env.Window.InspectorTarget(), env.Window.Flush
		windowCode = 0
	} else {
		env := termtest.New(t, termtest.Config{})
		env.Mount(term.Input("abc"))
		env.Flush()
		target, flush = env.Engine, env.Flush
	}

	f, client := automation(t, target, flush)
	before, _ := target.InspectionFrame()
	idle := invoke(f, client.DocumentWaitIdle, kdp.DocumentWaitIdleParams{}, 0)
	if after, _ := target.InspectionFrame(); !idle.Idle || after <= before {
		t.Errorf("idle=%v, commits %d -> %d", idle, before, after)
	}

	win := invoke(f, client.WindowGet, kdp.WindowGetParams{}, windowCode)
	id := singleMatch(f, client, "role=textbox")
	info := invoke(f, client.DOMDescribe, kdp.DOMDescribeParams{Node: id}, 0)
	if info.Role != "textbox" || info.Text == nil || info.Text.Value != "abc" {
		t.Errorf("textbox: %+v, text: %+v", info, info.Text)
	}

	box := invoke(f, client.DOMGetBoxModel, kdp.DOMGetBoxModelParams{Node: id}, 0)
	if port == "gfx" && (win.ScreenOrigin == nil || box.Screen == nil) {
		t.Errorf("missing mapped rectangle: %+v, window: %+v", box, win)
	}

	absent := invoke(f, client.DOMQuery, kdp.DOMQueryParams{Q: "id=absent"}, 0)
	if absent.Nodes == nil || len(absent.Nodes) != 0 {
		t.Errorf("expected empty array, got %#v", absent.Nodes)
	}
	invoke(f, client.DOMQuery, kdp.DOMQueryParams{Q: "bad"}, protocol.InvalidParams)
	invalid := kdp.DocumentWaitIdleParams{TimeoutMs: -1}
	invoke(f, client.DocumentWaitIdle, invalid, protocol.InvalidParams)

	f.flush = func() {}
	short := kdp.DocumentWaitIdleParams{TimeoutMs: 1}
	invoke(f, client.DocumentWaitIdle, short, protocol.NotResponding)
	flush()
}

func TestQueryComposition(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{})
	field := element.TextInput("").WithAccessibleLabel("IME input")
	env.Window.Body().AppendChild(field)
	env.Flush()
	field.Focus()
	env.Window.HandleBackendInput(&backend.RawCompositionEvent{Phase: backend.CompositionStart})
	env.Window.HandleBackendInput(&backend.RawCompositionEvent{
		Phase:        backend.CompositionUpdate,
		Preedit:      "に",
		Cursor:       len("に"),
		CursorHidden: true,
		Clauses: []event.CompositionClause{
			{Start: 0, End: len("に"), Kind: event.ClauseTarget},
		},
	})

	f, client := automation(t, env.Window.InspectorTarget(), env.Window.Flush)
	id := singleMatch(f, client, `role=textbox name="IME input"`)
	info := invoke(f, client.DOMDescribe, kdp.DOMDescribeParams{Node: id}, 0)
	if !info.States.Focused || info.Text == nil || info.Text.Value != "" {
		t.Fatalf("unexpected control: %+v, text: %+v", info, info.Text)
	}

	p := info.Text.Preedit
	if p == nil || p.Text != "に" || p.Start != 0 || p.End != len("に") || !p.CaretHidden ||
		len(p.Targets) != 1 || p.Targets[0] != [2]int{0, len("に")} {
		t.Errorf("unexpected preedit: %+v", p)
	}
}

func TestEventStream(t *testing.T) {
	env := termtest.New(t, termtest.Config{})
	field := term.Input("")
	env.Mount(field)
	env.Flush()
	f, client := automation(t, env.Engine, env.Flush)
	id := singleMatch(f, client, "role=textbox")
	invoke(f, client.EventsEnable, kdp.EventsEnableParams{Types: []string{"input"}}, 0)
	env.User().Type(field, "z")

	select {
	case ev := <-client.Events():
		if ev.Type != "input" || ev.Payload["input"] != "z" || ev.Target != id || ev.Seq != 1 {
			t.Error(ev)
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
