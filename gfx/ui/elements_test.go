package ui_test

import (
	"context"
	"reflect"
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/gfx/ui"
	"github.com/masterkeysrd/kite/gfx/ui/uitest"
	"github.com/masterkeysrd/kite/internal/gfx/runtime"
	"github.com/masterkeysrd/kite/kitex"
)

func TestWindowOnStop(t *testing.T) {
	for _, when := range []string{"during shutdown", "after shutdown"} {
		t.Run(when, func(t *testing.T) {
			eng := runtime.New(runtime.Options{Dormant: true})
			calls := 0
			register := func() { eng.OnStop(func() { calls++ }) }
			if when == "during shutdown" {
				eng.OnStop(register)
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

func TestPopupBodyRoot(t *testing.T) {
	for _, when := range []string{"setup", "adopted"} {
		t.Run(when, func(t *testing.T) {
			fp := gfxtest.NewDriver()
			app := gfxtest.NewApp(t, gfx.AppConfig{}, fp)
			w := app.CreateWindow(gfx.WindowConfig{})
			defer w.Destroy()
			p := app.CreatePopup(w, gfx.PopupConfig{Sizing: gfx.PopupSizingContent})
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			var heights []float32
			var root *kitex.Root
			render := func(h float32) {
				if root == nil {
					root = ui.CreateRoot(p.Body())
				}
				root.Render(ui.Box(ui.BoxProps{
					ID: "popup-content", Style: style.S().Height(style.Px(h)),
				}))
			}
			if when == "setup" {
				render(44)
			}
			p.AddEventListener(event.EventStateChange, func(ev event.Event) {
				change, ok := ev.(*gfx.WindowStateEvent)
				if !ok {
					t.Errorf("unexpected state event %T", ev)

					return
				}
				state := change.State
				if !state.Visible {
					return
				}
				if root == nil {
					render(44)
					return
				}
				if w.Document().GetElementByID("popup-content") == nil {
					t.Error("Kitex body missing from parent document")
				}
				heights = append(heights, state.Size.Height)
				if len(heights) == 1 {
					render(80)
				} else {
					cancel()
				}
			})
			w.AddEventListener(event.EventReadyToShow, func(event.Event) { p.Show() })
			app.OnStart(func(ctx context.Context) error {
				_, err := w.Open().Await(ctx)
				return err
			})
			if err := app.Run(ctx); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(heights, []float32{44, 80}) || len(fp.Windows()) != 1 {
				t.Errorf("heights = %v, native windows = %d", heights, len(fp.Windows()))
			}
		})
	}
}

func TestCreateRootSetup(t *testing.T) {
	for _, name := range []string{"visible", "hidden"} {
		t.Run(name, func(t *testing.T) {
			app := gfxtest.NewApp(t, gfx.AppConfig{}, gfxtest.NewDriver())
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
			win.AddEventListener(event.EventReadyToShow, func(event.Event) {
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
			eng := runtime.New(runtime.Options{Dormant: true, Hidden: true})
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
				runtime.Loop(eng).RunLifecycle(func() { runtime.Activate(eng, fonts) })
				eng.PostMacro(func() { close(done) })
				if err := runtime.RunSession(eng, done); err != nil {
					t.Fatal(err)
				}
				runtime.Loop(eng).RunLifecycle(func() {
					if child == nil {
						child = body.FirstChild()
					}
					if child == nil || body.FirstChild() != child || mounted != 1 || cleaned != 0 {
						t.Fatal("close did not retain the mounted tree")
					}
				})
			}
			eng.Close()
			runtime.Loop(eng).RunLifecycle(func() {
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
			eng := runtime.New(runtime.Options{Width: 100, Height: 80})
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

func TestTextInputOnBeforeInput(t *testing.T) {
	for _, cancel := range []bool{false, true} {
		name := "allows the edit"
		if cancel {
			name = "PreventDefault cancels the edit"
		}

		t.Run(name, func(t *testing.T) {
			var before *event.InputEvent
			var inputs int

			h := uitest.Render(t, ui.TextInput(ui.TextInputProps{
				OnBeforeInput: func(ev *event.InputEvent) {
					before = ev
					if cancel {
						ev.PreventDefault()
					}
				},
				OnInput: func(*event.InputEvent) { inputs++ },
			}), gfxtest.Config{})

			field := h.Screen().GetByRole(dom.RoleTextbox, "")
			h.User().Type(field, "a")

			want, wantInputs := "a", 1
			if cancel {
				want, wantInputs = "", 0
			}
			domtest.Expect(t, field).ToHaveValue(want)
			if inputs != wantInputs {
				t.Errorf("input events = %d, want %d", inputs, wantInputs)
			}
			if before == nil {
				t.Fatal("OnBeforeInput did not run")
			}
			if before.InputType != event.InputInsertText || before.Data != "a" {
				t.Errorf("beforeinput = %q %q", before.InputType, before.Data)
			}
			if !before.Cancelable() {
				t.Error("beforeinput must be cancelable")
			}
		})
	}
}

func TestDraggableProp(t *testing.T) {
	h := uitest.Render(t, ui.Box(ui.BoxProps{ID: "src", Draggable: true}), gfxtest.Config{})

	for _, draggable := range []bool{true, false, true} {
		h.Rerender(ui.Box(ui.BoxProps{ID: "src", Draggable: draggable}))

		src := domtest.ByID[dom.Element](t, h.Environment, "src")
		if src.Draggable() != draggable {
			t.Fatalf("Draggable() = %v, want %v", src.Draggable(), draggable)
		}
	}
}

func TestPointerCaptureProps(t *testing.T) {
	var got []event.EventType

	record := func(ev *event.PointerEvent) { got = append(got, ev.Type()) }

	var src dom.Element

	h := uitest.Render(t, ui.Box(ui.BoxProps{
		ID: "src",
		OnPointerDown: func(ev *event.PointerEvent) {
			record(ev)

			if err := src.SetPointerCapture(ev.PointerID); err != nil {
				t.Errorf("SetPointerCapture = %v", err)
			}
		},
		OnGotPointerCapture:  record,
		OnPointerMove:        record,
		OnPointerUp:          record,
		OnLostPointerCapture: record,
	}, kitex.Text("Source")), gfxtest.Config{})

	src = domtest.ByID[dom.Element](t, h.Environment, "src")
	rect, _ := src.GetBoundingClientRect()

	h.DragAndDrop(rect.Origin.X+1, rect.Origin.Y+1, rect.Origin.X+20, rect.Origin.Y+20)

	want := []event.EventType{
		event.EventPointerDown,
		event.EventGotPointerCapture,
		event.EventPointerMove,
		event.EventPointerUp,
		event.EventLostPointerCapture,
	}
	if !slices.Equal(got, want) {
		t.Errorf("events = %v, want %v", got, want)
	}
}

func TestDragAndDropProps(t *testing.T) {
	var got []event.EventType

	record := func(ev *event.DragEvent) { got = append(got, ev.Type()) }

	h := uitest.Render(t, ui.Box(ui.BoxProps{},
		ui.Box(ui.BoxProps{
			ID:          "src",
			Draggable:   true,
			OnDragStart: record,
			OnDragEnd:   record,
		}, kitex.Text("Source")),
		ui.Box(ui.BoxProps{
			ID:     "dst",
			OnDrop: record,
			OnDragOver: func(ev *event.DragEvent) {
				ev.PreventDefault()
				record(ev)
			},
		}, kitex.Text("Target")),
	), gfxtest.Config{})

	src := domtest.ByID[dom.Element](t, h.Environment, "src")
	dst := domtest.ByID[dom.Element](t, h.Environment, "dst")
	from, _ := src.GetBoundingClientRect()
	to, _ := dst.GetBoundingClientRect()

	h.DragAndDrop(from.Origin.X+1, from.Origin.Y+1, to.Origin.X+1, to.Origin.Y+1)

	for _, typ := range []event.EventType{
		event.EventDragStart,
		event.EventDragOver,
		event.EventDrop,
		event.EventDragEnd,
	} {
		if !slices.Contains(got, typ) {
			t.Errorf("%s did not fire; events = %v", typ, got)
		}
	}
}
