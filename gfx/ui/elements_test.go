package ui_test

import (
	"context"
	"reflect"
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/gfx/ui"
	"github.com/masterkeysrd/kite/internal/gfx/host"
	"github.com/masterkeysrd/kite/kitex"
)

func TestWindowOnStop(t *testing.T) {
	for _, when := range []string{"during shutdown", "after shutdown"} {
		t.Run(when, func(t *testing.T) {
			eng := host.New(host.Options{Dormant: true})
			loop := eng.Document().Loop()
			calls := 0
			register := func() { loop.OnStop(func() { calls++ }) }
			if when == "during shutdown" {
				loop.OnStop(register)
			}
			eng.Close()
			if when == "after shutdown" {
				register()
			}
			if calls != 1 {
				t.Errorf("callbacks before return = %d, want 1", calls)
			}
		})
	}
}

func TestCreateRootSetup(t *testing.T) {
	for _, name := range []string{"visible", "hidden"} {
		t.Run(name, func(t *testing.T) {
			app := gfxtest.NewApp(t, gfx.AppConfig{}, gfxtest.NewFakePlatform())
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			win := app.CreateWindow(gfx.WindowConfig{Hidden: name == "hidden"})
			defer win.Destroy()
			var order []string
			content := kitex.FC("Content", func(kitex.NoProps) kitex.Node {
				order = append(order, "render")
				kitex.UseLayoutEffectEveryRender(func() {
					if win.Body().FirstChild() == nil {
						t.Error("layout effect before commit")
					}
					order = append(order, "layout")
				})
				return ui.Box(ui.BoxProps{})
			})
			win.Document().AddEventListener(event.EventLoad, func(event.Event) {
				order = append(order, "load")
			})
			win.OnReadyToShow(func(event.Event) {
				order = append(order, "readytoshow")
				cancel()
			})
			ui.CreateRoot(win.Body()).Render(content())
			if len(order) != 0 || win.Body().FirstChild() != nil {
				t.Fatal("work ran during setup")
			}
			app.OnStart(func(ctx context.Context) error {
				_, err := win.Open().Await(ctx)
				return err
			})
			if err := app.Run(ctx); err != nil {
				t.Fatal(err)
			}
			want := []string{"render", "layout", "load", "readytoshow"}
			if !slices.Equal(order, want) {
				t.Errorf("order %v, want %v", order, want)
			}
		})
	}
}

func TestCreateRootLifetime(t *testing.T) {
	for _, tc := range []struct {
		name  string
		opens int
		want  int
	}{
		{"destroy before open", 0, 0},
		{"close and reopen", 2, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			eng := host.New(host.Options{Dormant: true, Hidden: true})
			defer eng.Close()
			body := eng.Document().Body()
			mounted, cleaned := 0, 0
			Content := kitex.FC("Content", func(kitex.NoProps) kitex.Node {
				kitex.UseLayoutEffectCleanup(func() func() {
					mounted++
					return func() { cleaned++ }
				})
				return ui.Box(ui.BoxProps{})
			})
			root := ui.CreateRoot(body)
			root.Render(Content())
			if body.FirstChild() != nil || mounted != 0 {
				t.Fatal("render or layout effect ran before Open")
			}
			var child = body.FirstChild()
			fonts := gfx.NewFontRegistry()
			for range tc.opens {
				done := make(chan struct{})
				host.Loop(eng).RunLifecycle(func() { host.Activate(eng, fonts) })
				eng.PostMacro(func() { close(done) })
				if err := host.RunSession(eng, done); err != nil {
					t.Fatal(err)
				}
				host.Loop(eng).RunLifecycle(func() {
					if child == nil {
						child = body.FirstChild()
					}
					if child == nil || body.FirstChild() != child || mounted != 1 || cleaned != 0 {
						t.Fatal("close did not retain the mounted tree")
					}
				})
			}
			eng.Close()
			host.Loop(eng).RunLifecycle(func() {
				if body.FirstChild() != nil || cleaned != tc.want {
					t.Errorf("destroy left children or ran %d cleanups, want %d", cleaned, tc.want)
				}
			})
		})
	}
}

func TestCreateRootContainer(t *testing.T) {
	for _, name := range []string{"body", "imperative subtree"} {
		t.Run(name, func(t *testing.T) {
			eng := host.New(host.Options{Width: 100, Height: 80})
			defer eng.Close()
			doc := eng.Document()
			body := doc.Body()
			container := body
			sibling := element.Box().WithID("imperative")
			if name == "imperative subtree" {
				container = element.Box()
				body.AppendChild(element.Box(sibling, container))
			}
			root := ui.CreateRoot(container)
			root.Render(ui.Box(ui.BoxProps{ID: "managed"}))
			eng.Flush()
			child := doc.GetElementByID("managed")
			if child == nil || child != container.FirstChild() || root.Container() != container {
				t.Fatal("root did not render directly into the supplied element")
			}
			root.Unmount()
			if doc.Body() != body || !container.IsConnected() || container.FirstChild() != nil {
				t.Fatal("unmount changed the container or left children behind")
			}
			if name == "imperative subtree" && doc.GetElementByID("imperative") != sibling {
				t.Error("unmount removed the imperative sibling")
			}
		})
	}
}

func TestContainerTagStyle_NilGuardAndProps(t *testing.T) {
	s := style.S().Padding(8, 12).Color(style.White)

	var nilContainer ui.ContainerTag[ui.BoxProps]
	if n := nilContainer.Style(s, kitex.Text("x")); n == nil || n.TagName() != "#empty" {
		t.Fatalf("nil ui.ContainerTag.Style() = %v, want Empty()", n)
	}

	node := ui.Box.Style(s, ui.Text.Style(s, kitex.Text("hello")))
	if node == nil || node.TagName() != "box" {
		t.Fatalf("ui.Box.Style() tag = %v, want box", node)
	}
	props, ok := node.Props().(ui.BoxProps)
	if !ok {
		t.Fatalf("ui.Box.Style() props type = %T, want ui.BoxProps", node.Props())
	}
	if !reflect.DeepEqual(props.Style, s) {
		t.Fatalf("ui.Box.Style() did not attach Style")
	}
}
