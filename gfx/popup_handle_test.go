package gfx_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/backend"
)

func TestPopupHandleRoles(t *testing.T) {
	app := newRig(t, gfx.AppConfig{}, 0).app
	w := app.CreateWindow(gfx.WindowConfig{})
	t.Cleanup(w.Destroy)
	p := app.CreatePopup(w, gfx.PopupConfig{})
	t.Cleanup(p.Destroy)
	body := p.Body()
	if gfx.HostOf(body) != p || gfx.WindowOf(body) != nil || gfx.PanelOf(body) != nil {
		t.Fatal("incorrect popup document owner")
	}
	for _, name := range []string{"Maximize", "Minimize", "SetFullscreen", "SetTitleBar", "Focus"} {
		if _, ok := reflect.TypeOf(p).MethodByName(name); ok {
			t.Errorf("popup exposes %s", name)
		}
	}
}

func TestWaylandPopupDismiss(t *testing.T) {
	for _, tc := range []struct {
		name                 string
		manualParent, refuse bool
	}{
		{name: "grab"},
		{name: "manual ancestor", manualParent: true},
		{name: "compositor refusal", refuse: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base := newMockPlatformApp()
			be := &mockWaylandApp{mockPlatformApp: base}
			be.refuseGrab.Store(tc.refuse)
			app := newMockApp(t, gfx.AppConfig{}, be)
			app.ObserveLoops(base.driver.Observer(nil))
			w := app.TestWindow(gfx.WindowConfig{})
			base.hostOn(testHost(w))
			var parent gfx.Window = w
			manual := app.CreatePopup(w, gfx.PopupConfig{Dismiss: gfx.DismissManual})
			if tc.manualParent {
				parent = manual
			}
			p := app.CreatePopup(parent, gfx.PopupConfig{Width: 160, Height: 80})
			checkWarnings := func(want int) {
				t.Helper()
				got := 0
				for _, warning := range app.ResolvedConfig().Warnings {
					if warning.Field == "PopupConfig.Dismiss" {
						got++
					}
				}
				if got != want {
					t.Errorf("grab warnings = %d, want %d", got, want)
				}
			}
			warnings := 0
			if tc.manualParent {
				warnings++
			}
			checkWarnings(warnings)
			done := make(chan error, 1)
			go func() { done <- app.Run(context.Background()) }()
			<-base.ready
			ready := make(chan struct{})
			w.Post(func() { close(ready) })
			<-ready
			t.Cleanup(func() {
				app.Quit()
				if err := <-done; err != nil {
					t.Error(err)
				}
			})
			be.mu.Lock()
			root := be.mainWin
			be.mu.Unlock()
			visible := func(i int) *mockWaylandPopup {
				var native *mockWaylandPopup
				base.check(t, func() bool {
					root.popupMu.Lock()
					defer root.popupMu.Unlock()
					if len(root.popups) <= i {
						return false
					}
					native = root.popups[i]
					return native.Visible()
				}, "popup visible")
				return native
			}
			anchor := gfx.Rect{Origin: gfx.Point{X: 10, Y: 15}, Size: gfx.Size{Width: 50, Height: 20}}
			manual.ShowAt(anchor, gfx.Placement{})
			m := visible(0)
			m.relMu.Lock()
			if m.grab {
				t.Error("manual popup grabbed")
			}
			m.relMu.Unlock()
			if tc.refuse {
				warnings++
			}
			for _, raw := range []backend.RawEvent{
				&backend.RawKeyEvent{Key: key.Key{Code: key.KeyEscape}},
				&backend.RawMouseEvent{Button: event.ButtonLeft},
				&backend.RawFocusEvent{Focused: false},
			} {
				p.ShowAt(anchor, gfx.Placement{Side: gfx.SideRight})
				native := visible(1)
				base.check(t, func() bool { return p.State().Visible }, "popup state visible")
				native.relMu.Lock()
				if native.grab != (warnings == 0) || native.anchor != anchor {
					t.Errorf("grab=%v anchor=%v", native.grab, native.anchor)
				}
				native.relMu.Unlock()
				checkWarnings(warnings)
				root.base.emit(raw)
				base.check(t, func() bool {
					return !native.Visible() && !p.State().Visible
				}, "light dismissal")
				if !m.Visible() {
					t.Errorf("manual popup dismissed on %T", raw)
				}
			}
			manual.Hide()
			base.check(t, func() bool { return !m.Visible() }, "explicit manual hide")
		})
	}
}

func TestWaylandPopupReplacesMenu(t *testing.T) {
	base := newMockPlatformApp()
	be := &mockWaylandApp{mockPlatformApp: base}
	app := newMockApp(t, gfx.AppConfig{}, be)
	app.ObserveLoops(base.driver.Observer(nil))
	w := app.TestWindow(gfx.WindowConfig{})
	base.hostOn(testHost(w))
	p := app.CreatePopup(w, gfx.PopupConfig{})
	done := make(chan error, 1)
	go func() { done <- app.Run(context.Background()) }()
	<-base.ready
	ready := make(chan struct{})
	w.Post(func() { close(ready) })
	<-ready
	t.Cleanup(func() {
		app.Quit()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	be.mu.Lock()
	root := be.mainWin
	be.mu.Unlock()
	w.Post(func() { w.ShowContextMenu(rigMenu(), gfx.Point{}, gfx.ContextMenuOptions{}) })
	base.check(t, func() bool {
		root.popupMu.Lock()
		defer root.popupMu.Unlock()
		return len(root.popups) == 1 && root.popups[0].Visible()
	}, "menu grab")
	p.ShowAt(gfx.Rect{}, gfx.Placement{})
	base.check(t, func() bool {
		root.popupMu.Lock()
		defer root.popupMu.Unlock()
		return len(root.popups) == 2 && !root.popups[0].Visible() && root.popups[1].Visible()
	}, "app popup replaces menu")
	root.popupMu.Lock()
	child := root.popups[1]
	root.popupMu.Unlock()
	child.relMu.Lock()
	defer child.relMu.Unlock()
	if !child.grab || child.parent != root {
		t.Error("wrong new grab owner")
	}
}
