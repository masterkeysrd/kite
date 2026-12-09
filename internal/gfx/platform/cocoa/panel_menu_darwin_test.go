//go:build darwin

package cocoa

import (
	"os"
	"runtime"
	"testing"

	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/internal/darwin/appkit"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
	"github.com/masterkeysrd/kite/internal/gfx/platform/contract"
)

var mainTestQueue = make(chan func())

func TestMain(m *testing.M) {
	runtime.LockOSThread()
	done := make(chan int, 1)
	go func() {
		done <- m.Run()
	}()
	for {
		select {
		case fn := <-mainTestQueue:
			fn()
		case code := <-done:
			os.Exit(code)
		}
	}
}

func onMainThread(t *testing.T, fn func()) {
	t.Helper()
	done := make(chan struct{})
	mainTestQueue <- func() {
		defer close(done)
		fn()
	}
	<-done
}

func TestAppPanelAndMenuIntegration(t *testing.T) {
	onMainThread(t, func() {
		defer foundation.NewAutoreleasePool().Drain()

		app, err := OpenApp(contract.AppOptions{Accessory: true})
		if err != nil {
			t.Fatalf("OpenApp: %v", err)
		}
		defer app.Quit()

		var visEvents []bool
		var focusEvents []bool

		mb := menu.New(
			menu.Submenu("File",
				menu.Item{ID: "open", Label: "Open", Shortcut: "primary+o"},
				menu.RoleItem(menu.RoleQuit),
			),
		)

		winIfc, err := app.OpenWindow(contract.WindowOptions{
			Title:      "PanelTest",
			Width:      280,
			Height:     320,
			Role:       contract.WindowRolePanel,
			Hidden:     true,
			HideOnBlur: true,
			AppMenu:    &mb,
		}, contract.Handler{
			OnVisibilityChange: func(v bool) { visEvents = append(visEvents, v) },
			OnFocusChange:      func(f bool) { focusEvents = append(focusEvents, f) },
		})
		if err != nil {
			t.Fatalf("OpenWindow: %v", err)
		}
		defer winIfc.Close()

		w := winIfc.(*Window)
		if !w.HasAppMenuHost() {
			t.Fatal("expected HasAppMenuHost to be true on macOS")
		}
		if w.Visible() {
			t.Fatal("expected Hidden: true panel to start hidden")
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

		if len(focusEvents) != 4 || !focusEvents[0] || focusEvents[1] || !focusEvents[2] || focusEvents[3] {
			t.Fatalf("focusEvents = %v, want [true false true false]", focusEvents)
		}
		if len(visEvents) != 1 || visEvents[0] {
			t.Fatalf("visEvents = %v, want [false]", visEvents)
		}
		_ = appkit.WindowLevelFloating
	})
}
