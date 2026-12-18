package devtools_test

import (
	"context"
	"errors"
	"net/http/httptest"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/devtools/inspector"
	"github.com/masterkeysrd/kite/devtools/kdp"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	term "github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/termtest"
)

// Expected wire errors are independent of the server implementation.
const (
	wantInvalidParams   = -32602
	wantUnsupportedPort = -32002
	wantStaleNode       = -32003
)

// fixture pumps the headless document loop while the client awaits a reply.
type fixture struct {
	t     *testing.T
	ctx   context.Context
	flush func()
}

// invoke checks the reply code before returning the typed result.
func invoke[P, R any](
	f fixture,
	fn func(context.Context, P) (R, error),
	params P,
	code int,
) R {
	f.t.Helper()

	var value R
	var err error
	finished := make(chan struct{})
	go func() {
		value, err = fn(f.ctx, params)
		close(finished)
	}()

	for {
		select {
		case <-f.ctx.Done():
			f.t.Fatal(f.ctx.Err())
		case <-finished:
			var failure *kdp.Error
			unexpected := !errors.As(err, &failure) || failure.Code != code
			if code == 0 && err != nil || code != 0 && unexpected {
				f.t.Fatalf("%T: expected code %d, got %v", params, code, err)
			}

			return value
		default:
			f.flush()
			runtime.Gosched()
		}
	}
}

func TestKDPRoundTrip(t *testing.T) {
	for _, kind := range []string{"terminal", "window"} {
		t.Run(kind, func(t *testing.T) {
			checkRoundTrip(t, kind)
		})
	}
}

// checkRoundTrip exercises the same command sequence on both ports.
func checkRoundTrip(t *testing.T, kind string) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	f := fixture{t: t, ctx: ctx}
	var target inspector.Target
	var field dom.Element
	if kind == "window" {
		config := gfxtest.Config{
			Headless: gfxtest.WindowConfig{Caps: backend.CapScreenCoords},
		}
		env := gfxtest.New(t, config)

		input := element.TextInput("")
		env.Window.Body().AppendChild(input)
		env.Flush()
		input.Focus()
		target, f.flush, field = env.Window.InspectorTarget(), env.Window.Flush, input
	} else {
		env := termtest.New(t, termtest.Config{})
		input := term.Input("")
		env.Mount(input)
		env.Flush()
		input.Focus()
		target, f.flush, field = env.Engine, env.Flush, input
	}

	field.SetID("name")
	field.SetAttribute("data-test", "field")

	server := httptest.NewServer(routes(target))
	defer server.Close()

	targets, err := kdp.List(ctx, server.URL)
	if err != nil || len(targets) != 1 || targets[0].Type != kind {
		t.Fatal(targets, err)
	}

	client, err := kdp.Dial(ctx, targets[0].URL)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	query := kdp.DOMQueryParams{Q: "role=textbox"}
	nodes := invoke(f, client.DOMQuery, query, 0).Nodes
	if len(nodes) != 1 || nodes[0] == 0 {
		t.Fatal(nodes)
	}

	id := nodes[0]
	again := invoke(f, client.DOMQuery, kdp.DOMQueryParams{Q: "id=name"}, 0)
	if len(again.Nodes) != 1 || again.Nodes[0] != id {
		t.Fatal(again)
	}

	invoke(f, client.DOMQuery, kdp.DOMQueryParams{Q: "invalid"}, wantInvalidParams)

	box := invoke(f, client.DOMGetBoxModel, kdp.DOMGetBoxModelParams{Node: id}, 0)
	if box.Window.Size.Width <= 0 || kind == "terminal" && box.Screen != nil {
		t.Fatal(box)
	}

	checkTyping(f, client, target, id)

	desc := kdp.DOMDescribeParams{Node: id}
	info := invoke(f, client.DOMDescribe, desc, 0)
	if info.Text == nil || info.Text.Value != "abc" || !info.States.Focused ||
		info.ID != "name" || info.Attributes["data-test"] != "field" {
		t.Fatal(info, info.Text)
	}

	shot := kdp.DocumentCaptureScreenshotParams{Node: id}
	if kind == "terminal" {
		result := invoke(f, client.DocumentCaptureScreenshot, shot, 0)
		if result.Format != "text" || !strings.Contains(result.Data, "abc") {
			t.Fatal(result)
		}

		invoke(f, client.WindowGet, kdp.WindowGetParams{}, wantUnsupportedPort)
		start := kdp.InputSetCompositionParams{Phase: "start"}
		invoke(f, client.InputSetComposition, start, wantUnsupportedPort)
	} else {
		invoke(f, client.DocumentCaptureScreenshot, shot, wantUnsupportedPort)

		win := invoke(f, client.WindowGet, kdp.WindowGetParams{}, 0)
		if win.Size.Width <= 0 || win.Scale <= 0 || win.ScreenOrigin == nil {
			t.Fatal(win)
		}

		if box.Screen == nil || box.Screen.Origin.X != box.Window.Origin.X+win.ScreenOrigin.X {
			t.Fatal("wrong screen mapping", box, win.ScreenOrigin)
		}

		checkIME(f, client, desc)
	}

	click := kdp.InputDispatchMouseEventParams{
		Type:       "click",
		X:          box.Window.Origin.X,
		Y:          box.Window.Origin.Y,
		ClickCount: 1,
	}
	invoke(f, client.InputDispatchMouseEvent, click, 0)

	field.Parent().RemoveChild(field)
	invoke(f, client.DOMDescribe, desc, wantStaleNode)
}

func checkTyping(f fixture, client *kdp.Client, target inspector.Target, id uint64) {
	t, ctx := f.t, f.ctx
	t.Helper()

	keyEvents := kdp.EventsEnableParams{Types: []string{"keydown", "keyup"}}
	invoke(f, client.EventsEnable, keyEvents, 0)

	for i, phase := range []string{"down", "up"} {
		stroke := kdp.InputDispatchKeyEventParams{Key: "a", Type: phase, Text: "a"}
		invoke(f, client.InputDispatchKeyEvent, stroke, 0)

		select {
		case ev := <-client.Events():
			if ev.Type != "key"+phase || ev.Target != id || ev.Seq != uint64(i+1) {
				t.Fatal(ev)
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}

	typingEvents := kdp.EventsEnableParams{Types: []string{"keydown", "paste"}}
	invoke(f, client.EventsEnable, typingEvents, 0)
	invoke(f, client.InputInsertText, kdp.InputInsertTextParams{Text: "bc"}, 0)

	before, _ := target.InspectionFrame()
	idle := invoke(f, client.DocumentWaitIdle, kdp.DocumentWaitIdleParams{}, 0)
	if after, _ := target.InspectionFrame(); !idle.Idle || after <= before {
		t.Fatal(idle, after, before)
	}

	var inserted []string
	for drained := false; !drained; {
		select {
		case ev := <-client.Events():
			inserted = append(inserted, ev.Type)
		default:
			drained = true
		}
	}

	if !slices.Equal(inserted, []string{"keydown"}) {
		t.Fatalf("insertText dispatched %v, want typing without paste", inserted)
	}

	invoke(f, client.EventsDisable, kdp.EventsDisableParams{}, 0)
}

// checkIME checks provisional and committed text across composition phases.
func checkIME(f fixture, client *kdp.Client, desc kdp.DOMDescribeParams) {
	f.t.Helper()

	for _, params := range []kdp.InputSetCompositionParams{
		{Phase: "start"},
		{
			Phase:   "update",
			Preedit: "にほん",
			Cursor:  9,
			Clauses: []kdp.Clause{{End: 9, Kind: 2}},
		},
		{Phase: "end", Commit: "日本"},
	} {
		invoke(f, client.InputSetComposition, params, 0)
		text := invoke(f, client.DOMDescribe, desc, 0).Text
		if text == nil {
			f.t.Fatal("missing control")
		}

		marked := text.Preedit != nil && text.Preedit.Text == params.Preedit
		if params.Phase == "update" && (!marked || text.Value != "abc") {
			f.t.Fatal(text)
		}

		if params.Phase == "end" && (text.Value != "abc日本" || text.Preedit != nil) {
			f.t.Fatal(text)
		}
	}
}
