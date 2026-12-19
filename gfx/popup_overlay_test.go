package gfx_test

import (
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/backend/headless"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
)

func TestPopupOverlay(t *testing.T) {
	for _, tc := range []struct {
		name     string
		surface  gfx.PopupSurface
		warnings int
	}{
		{name: "auto"},
		{name: "window fallback", surface: gfx.PopupSurfaceWindow, warnings: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base := newRig(t, gfx.AppConfig{}, 0)
			app := base.app

			w := app.TestWindow(gfx.WindowConfig{Width: 400, Height: 300})
			p := app.CreatePopup(w, gfx.PopupConfig{Width: 120, Height: 60, PopupSurface: tc.surface})
			manual := app.CreatePopup(w, gfx.PopupConfig{Dismiss: gfx.DismissManual})
			body := p.Body()
			host := gfx.HostOf(body)
			body.AppendChild(element.Box().WithID("popup-content"))
			base.start(t, 1)
			defer base.stop(t)
			anchor := gfx.Rect{Origin: gfx.Point{X: 30, Y: 270}, Size: gfx.Size{Height: 20}}
			manual.Show()
			base.check(t, func() bool { return manual.State().Visible }, "manual visible")
			p.ShowAt(anchor, gfx.Placement{})
			check := func(want gfx.Rect) {
				t.Helper()
				base.check(t, func() bool {
					return p.State().Visible && p.State().Size == want.Size
				}, "overlay size")
				result := make(chan gfx.Rect, 1)
				w.Post(func() {
					if p.Body() != body || gfx.HostOf(body) != host ||
						body.OwnerDocument() != w.Document() ||
						w.Document().GetElementByID("popup-content") == nil {
						t.Error("popup body, host or content missing in parent")
					}
					if _, ok := p.GetComputedStyle(body); !ok {
						t.Error("popup cannot read adopted body style")
					}
					r, _ := body.GetBoundingClientRect()
					result <- r
				})
				if got := <-result; got != want {
					t.Fatalf("popup body = %v, want %v", got, want)
				}
			}
			check(gfx.Rect{Origin: gfx.Point{X: 30, Y: 210}, Size: gfx.Size{Width: 120, Height: 60}})
			p.SetSize(gfx.Size{Width: 140, Height: 80})
			want := gfx.Rect{Origin: gfx.Point{X: 30, Y: 190}, Size: gfx.Size{Width: 140, Height: 80}}
			check(want)
			root, count := base.window(0), base.windowCount()

			if count != 1 {
				t.Fatalf("opened %d native windows", count)
			}
			root.Inject(&backend.RawMouseEvent{Button: event.ButtonLeft, X: 40, Y: 210})
			for _, raw := range []backend.RawEvent{
				&backend.RawKeyEvent{Key: key.Key{Code: key.KeyEscape}},
				&backend.RawMouseEvent{Button: event.ButtonLeft},
				&backend.RawFocusEvent{Focused: false},
			} {
				root.Inject(raw)
				base.check(t, func() bool { return !p.State().Visible }, "light dismissal")
				if !manual.State().Visible {
					t.Errorf("manual popup dismissed by %T", raw)
				}
				p.Show()
				check(want)
			}
			manual.Hide()
			base.check(t, func() bool { return !manual.State().Visible }, "manual hide")
			warnings := 0
			for _, warning := range app.ResolvedConfig().Warnings {
				if warning.Field == "PopupSurface" {
					warnings++
				}
			}
			if warnings != tc.warnings {
				t.Errorf("warnings = %d, want %d", warnings, tc.warnings)
			}
		})
	}
}

func TestPopupContentSizing(t *testing.T) {
	for _, tc := range []struct {
		name    string
		surface gfx.PopupSurface
	}{
		{"window", gfx.PopupSurfaceWindow},
		{"overlay", gfx.PopupSurfaceOverlay},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base := newRig(t, gfx.AppConfig{}, backend.CapChildPopupWindow|backend.CapWindowSize)
			app := base.app

			w := app.TestWindow(gfx.WindowConfig{Width: 400, Height: 300})
			p := app.CreatePopup(w, gfx.PopupConfig{
				Width: 150, Sizing: gfx.PopupSizingContent, PopupSurface: tc.surface,
			})
			content := element.Box().Style(style.S().Height(style.Px(44)))
			p.Body().AppendChild(content)
			render := func(h float32) {
				p.Post(func() { content.SetStyle(style.S().Height(style.Px(h))) })
			}
			first := make(chan gfx.Size, 1)
			p.AddEventListener(event.EventStateChange, func(ev event.Event) {
				change, ok := ev.(*gfx.WindowStateEvent)
				if !ok {
					t.Errorf("unexpected state event %T", ev)

					return
				}
				state := change.State
				if state.Visible {
					select {
					case first <- state.Size:
					default:
					}
				}
			})
			base.start(t, 1)
			defer base.stop(t)
			p.Show()
			base.check(t, func() bool { return len(first) > 0 }, "popup visible")
			if got := (<-first).Height; got != 44 {
				t.Fatalf("initial height = %v, want 44", got)
			}
			var native *headless.Window
			if base.windowCount() > 1 {
				native = base.window(1)
			}

			if (native != nil) != (tc.surface == gfx.PopupSurfaceWindow) {
				t.Fatal("unexpected popup surface")
			}
			if native != nil {
				calls := native.ShowCount()

				_, height, _ := native.Size()
				if calls != 1 || height != 44 {
					t.Fatalf("initial placements = %d, native height = %v", calls, height)
				}
			}
			for _, step := range []struct{ height, want float32 }{
				{135, 135}, {700, 300}, {28, 28},
			} {
				render(step.height)
				base.check(t, func() bool {
					if native != nil {
						_, height, _ := native.Size()
						if height != step.want {
							return false
						}
					}
					return p.State().Size == (gfx.Size{Width: 150, Height: step.want})
				}, "popup tracks body height")
			}
		})
	}
}
