package ui_test

import (
	"context"
	"errors"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/scheduler"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/termtest"
	"github.com/masterkeysrd/kite/term/ui"
)

type fakeLoop struct {
	hooks []func()
}

var _ internaldom.Loop = (*fakeLoop)(nil)

func (*fakeLoop) Scheduler() scheduler.Scheduler { return nil }
func (l *fakeLoop) IsClosed() bool               { return l.hooks == nil }

func (l *fakeLoop) OnStop(fn func()) {
	if l.IsClosed() {
		fn()
		return
	}
	l.hooks = append(l.hooks, fn)
}

func (l *fakeLoop) stop() {
	hooks := l.hooks
	l.hooks = nil
	for _, fn := range hooks {
		fn()
	}
}

func TestRootDocumentLoop(t *testing.T) {
	for _, tc := range []struct {
		name string
		want int
	}{
		{"body", 1},
		{"pane", 0},
		{"standalone", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			loop := &fakeLoop{hooks: []func(){}}
			doc := internaldom.NewDocument()
			if tc.name != "standalone" {
				fixture := internaldom.NewStandaloneHost(doc, loop, nil)
				internaldom.BindHost(doc, fixture, &fixture.HostLoop)
			}
			container := doc.Body()
			if tc.name == "pane" {
				container = doc.CreateElement("pane", nil)
				doc.Body().AppendChild(container)
			}
			cleanups := 0
			content := kitex.FC("Content", func(kitex.NoProps) kitex.Node {
				kitex.UseLayoutEffectCleanup(func() func() {
					return func() { cleanups++ }
				})
				return kitex.Text("mounted")
			})
			root := ui.CreateRoot(container)
			defer root.Unmount()
			root.Render(content())
			if container.FirstChild() == nil || cleanups != 0 {
				t.Fatal("expected mounted content before stop")
			}
			loop.stop()
			if cleanups != tc.want {
				t.Errorf("cleanups = %d, want %d", cleanups, tc.want)
			}
			if container.HasChildNodes() != (tc.want == 0) {
				t.Errorf("unexpected content after stop: %q", container.TextContent())
			}
		})
	}
}

func TestTerminalOnStop(t *testing.T) {
	for _, when := range []string{"during shutdown", "during stop event", "after shutdown"} {
		t.Run(when, func(t *testing.T) {
			eng := termtest.New(t, termtest.Config{Width: 40, Height: 10}).Engine
			loop := internaldom.LoopFor(eng.Document())
			calls := 0
			register := func() { loop.OnStop(func() { calls++ }) }
			switch when {
			case "during shutdown":
				loop.OnStop(register)
			case "during stop event":
				eng.OnStop(register)
			}
			eng.Stop()
			if when == "after shutdown" {
				register()
			}
			if calls != 1 {
				t.Errorf("callbacks before return = %d, want 1", calls)
			}
		})
	}
}

func TestDefaultBodyFillsViewport(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 80, Height: 24})
	doc := env.Document()
	body := doc.Body()
	for _, size := range []geom.Size{{Width: 80, Height: 24}, {Width: 42, Height: 9}} {
		env.Resize(int(size.Width), int(size.Height))
		env.Flush()
		rect, ok := dom.LayoutOf(doc).GetBoundingClientRect(body)
		if !ok || rect != (geom.Rect{Size: size}) {
			t.Errorf("body bounds = %v, found = %v, want viewport %v", rect, ok, size)
		}
	}
}

func TestBodyRootStop(t *testing.T) {
	for _, mode := range []string{"stop", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			env := termtest.New(t, termtest.Config{Width: 40, Height: 10})
			eng := env.Engine
			body := eng.Document().Body()
			cleanups := 0
			content := kitex.FC("Content", func(kitex.NoProps) kitex.Node {
				kitex.UseEffectCleanup(func() func() {
					return func() {
						cleanups++
					}
				})
				return kitex.Text("mounted")
			})
			root := ui.CreateRoot(body)
			root.Render(content())
			env.Flush()
			termtest.ExpectScreen(t, env).ToContainText("mounted")
			if eng.Document().Body() != body || body.FirstChild() == nil || cleanups != 0 {
				t.Fatal("expected live content in the original body")
			}
			eng.AddEventListener(event.EventStop, func(event.Event) {
				if body.FirstChild() != nil {
					t.Error("body still has children after root cleanup")
				}
			})
			if mode == "cancel" {
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				eng.PostMacro(cancel)
				if err := eng.Run(ctx); !errors.Is(err, context.Canceled) {
					t.Fatalf("Run returned %v, want context cancellation", err)
				}
			} else {
				eng.Stop()
			}
			if cleanups != 1 {
				t.Errorf("effect cleanups = %d, want 1", cleanups)
			}
		})
	}
}

func TestAppRootSurvivesStop(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 40, Height: 10})
	pane := element.Box()
	env.Document().Body().AppendChild(pane)
	root := ui.CreateRoot(pane)
	root.Render(kitex.Text("owned"))
	env.Flush()
	termtest.ExpectScreen(t, env).ToContainText("owned")
	child := pane.FirstChild()
	env.Engine.Stop()
	if child == nil || pane.FirstChild() != child || !pane.IsConnected() {
		t.Fatal("engine stop removed app-owned content")
	}
	root.Unmount()
	if pane.FirstChild() != nil || !pane.IsConnected() {
		t.Fatal("Unmount must clear the content but retain the pane")
	}
}
