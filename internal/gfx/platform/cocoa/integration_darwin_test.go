//go:build darwin

package cocoa

import (
	"testing"

	"github.com/ebitengine/purego/objc"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/darwin/appkit"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
)

func TestMouseBindings(t *testing.T) {
	want := map[objc.SEL]struct {
		button event.MouseButton
		action event.MouseAction
	}{
		selMouseDown:         {event.ButtonLeft, event.MouseDown},
		selMouseUp:           {event.ButtonLeft, event.MouseUp},
		selMouseDragged:      {event.ButtonLeft, event.MouseMove},
		selRightMouseDown:    {event.ButtonRight, event.MouseDown},
		selRightMouseUp:      {event.ButtonRight, event.MouseUp},
		selRightMouseDragged: {event.ButtonRight, event.MouseMove},
		selOtherMouseDown:    {event.ButtonMiddle, event.MouseDown},
		selOtherMouseUp:      {event.ButtonMiddle, event.MouseUp},
		selOtherMouseDragged: {event.ButtonMiddle, event.MouseMove},
		selMouseMoved:        {event.ButtonNone, event.MouseMove},
		selMouseEntered:      {event.ButtonNone, event.MouseMove},
		selMouseExited:       {event.ButtonNone, event.MouseMove},
	}
	for _, got := range mouseBindings {
		tc, ok := want[got.selector]
		if !ok || got.button != tc.button || got.action != tc.action {
			t.Errorf("binding %+v, want %+v", got, tc)
		}
		delete(want, got.selector)
	}
	if len(want) != 0 {
		t.Errorf("missing bindings: %v", want)
	}
}

func TestAppPanelAndMenuIntegration(t *testing.T) {
	onMainThread(t, func() {
		defer foundation.NewAutoreleasePool().Drain()

		app, err := OpenApp(backend.StartOptions{Accessory: true})
		if err != nil {
			t.Fatalf("OpenApp: %v", err)
		}
		defer app.Close()

		mb := menu.New(
			menu.Submenu("File",
				menu.Item{ID: "open", Label: "Open", Shortcut: "primary+o"},
				menu.RoleItem(menu.RoleQuit),
			),
		)

		inbox := &testInbox{}
		winIfc, err := app.CreateWindow(backend.WindowOptions{
			Title:      "PanelTest",
			Width:      280,
			Height:     320,
			Role:       backend.WindowRolePanel,
			HideOnBlur: true,
			AppMenu:    &mb,
		}, inbox)
		if err != nil {
			t.Fatalf("OpenWindow: %v", err)
		}
		defer winIfc.Close()

		w := winIfc
		if !w.HasAppMenuHost() {
			t.Fatal("expected HasAppMenuHost to be true on macOS")
		}
		if w.Visible() {
			t.Fatal("expected a new window to start hidden")
		}

		// Empty context menu returns false without popping up.
		if w.ShowContextMenu(menu.Menu{}, 10, 10) {
			t.Fatal("expected ShowContextMenu on empty menu to return false")
		}

		// SetSize updates content bounds cleanly.
		w.SetSize(300, 350)
		gotW, gotH, _ := w.Size()
		if gotW != 300 || gotH != 350 {
			t.Fatalf("Size after SetSize = (%v, %v), want (300, 350)", gotW, gotH)
		}

		// Verify tray opens through App.
		tr, err := app.OpenTray()
		if err != nil {
			t.Fatalf("OpenTray: %v", err)
		}
		tr.SetTitle("T")
		if err := tr.Close(); err != nil {
			t.Fatalf("tray.Close: %v", err)
		}

		if w.menuBarCleanup == nil {
			t.Fatal("expected AppMenu cleanup to be registered")
		}
		w.SetAppMenu(menu.Menu{})
		if w.menuBarCleanup != nil {
			t.Fatal("expected empty SetAppMenu to clear menuBarCleanup")
		}

		// Verify panel focus/hide-on-blur state machine via delegate callbacks
		// without ordering a WindowServer window front in headless tests.
		w.native.OrderOut() // no-op while hidden
		w.visible.Store(true)
		w.SetPinned(true)
		foundation.Send1(w.view.ID(), selWindowDidBecomeKey, 0)
		foundation.Send1(w.view.ID(), selWindowDidResignKey, 0)
		if !w.Visible() {
			t.Fatal("pinned panel should remain visible on resign key")
		}

		w.SetPinned(false)
		foundation.Send1(w.view.ID(), selWindowDidBecomeKey, 0)
		foundation.Send1(w.view.ID(), selWindowDidResignKey, 0)
		if w.Visible() {
			t.Fatal("unpinned HideOnBlur panel should hide on resign key")
		}

		var visEvents []bool
		var focusEvents []bool
		for _, ev := range inbox.take() {
			switch r := ev.(type) {
			case *backend.RawVisibilityEvent:
				visEvents = append(visEvents, r.Visible)
			case *backend.RawFocusEvent:
				focusEvents = append(focusEvents, r.Focused)
			}
		}
		if len(focusEvents) != 4 || !focusEvents[0] || focusEvents[1] || !focusEvents[2] || focusEvents[3] {
			t.Fatalf("focusEvents = %v, want [true false true false]", focusEvents)
		}
		if len(visEvents) != 1 || visEvents[0] {
			t.Fatalf("visEvents = %v, want [false]", visEvents)
		}
		_ = appkit.WindowLevelFloating
	})
}
