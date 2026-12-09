//go:build darwin

package cocoa

import (
	"testing"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/internal/darwin/appkit"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
	"github.com/masterkeysrd/kite/internal/gfx/platform/contract"
)

func TestCustomTitleBarSafeInsetAndControls(t *testing.T) {
	onMainThread(t, func() {
		defer foundation.NewAutoreleasePool().Drain()

		app, err := OpenApp(contract.AppOptions{Accessory: true})
		if err != nil {
			t.Fatalf("OpenApp: %v", err)
		}
		defer app.Quit()

		nativeWin, err := app.OpenWindow(contract.WindowOptions{
			Title:         "NativeChrome",
			Width:         400,
			Height:        300,
			Resizable:     true,
			Hidden:        true,
			TitleBarStyle: contract.TitleBarNative,
		}, contract.Handler{})
		if err != nil {
			t.Fatalf("OpenWindow native: %v", err)
		}
		defer nativeWin.Close()

		nativeCtrl, ok := nativeWin.(contract.WindowControlsTarget)
		if !ok {
			t.Fatal("cocoa Window must implement WindowControlsTarget")
		}
		if !nativeCtrl.ControlsOnLeft() {
			t.Error("ControlsOnLeft() = false, want true on macOS")
		}
		if got := nativeCtrl.SafeInset(); got != (geom.Edges{}) {
			t.Errorf("native SafeInset() = %+v, want zero", got)
		}

		customWin, err := app.OpenWindow(contract.WindowOptions{
			Title:         "CustomChrome",
			Width:         400,
			Height:        300,
			Resizable:     true,
			Hidden:        true,
			TitleBarStyle: contract.TitleBarCustom,
		}, contract.Handler{})
		if err != nil {
			t.Fatalf("OpenWindow custom: %v", err)
		}
		defer customWin.Close()

		customCtrl := customWin.(contract.WindowControlsTarget)
		inset := customCtrl.SafeInset()
		if inset.Top < 32 || inset.Top > 56 {
			t.Errorf("custom SafeInset().Top = %v, want in [32, 56]", inset.Top)
		}
		if inset.Left < 50 || inset.Left > 120 {
			t.Errorf("custom SafeInset().Left = %v, want in [50, 120]", inset.Left)
		}
		// The unified compact toolbar centers the 14pt traffic-light buttons in
		// the 38pt titlebar strip (vertical center at ~19pt).
		if zoomBtn := customWin.(*Window).native.StandardWindowButton(nsWindowButtonZoom); !zoomBtn.IsNil() {
			bf := zoomBtn.Frame()
			if center := float32(bf.Origin.Y + bf.Size.Height/2); center < 15 || center > 23 {
				t.Errorf("traffic light vertical center = %v, want in [15, 23] (unified compact centering)", center)
			}
		}
		if inset.Right != 0 || inset.Bottom != 0 {
			t.Errorf("custom SafeInset() right/bottom = (%v, %v), want (0, 0)", inset.Right, inset.Bottom)
		}
		if customCtrl.Maximized() {
			t.Error("newly created hidden custom window reported Maximized() = true")
		}

		framelessWin, err := app.OpenWindow(contract.WindowOptions{
			Title:         "FramelessCustom",
			Width:         300,
			Height:        200,
			Frameless:     true,
			Hidden:        true,
			TitleBarStyle: contract.TitleBarCustom,
		}, contract.Handler{})
		if err != nil {
			t.Fatalf("OpenWindow frameless: %v", err)
		}
		defer framelessWin.Close()

		if got := framelessWin.(contract.WindowControlsTarget).SafeInset(); got != (geom.Edges{}) {
			t.Errorf("frameless SafeInset() = %+v, want zero", got)
		}
	})
}

func TestSetTitleBarStyleTogglesChromeAtRuntime(t *testing.T) {
	onMainThread(t, func() {
		defer foundation.NewAutoreleasePool().Drain()

		app, err := OpenApp(contract.AppOptions{Accessory: true})
		if err != nil {
			t.Fatalf("OpenApp: %v", err)
		}
		defer app.Quit()

		win, err := app.OpenWindow(contract.WindowOptions{
			Title:         "RuntimeChrome",
			Width:         400,
			Height:        300,
			Resizable:     true,
			Hidden:        true,
			TitleBarStyle: contract.TitleBarNative,
		}, contract.Handler{})
		if err != nil {
			t.Fatalf("OpenWindow: %v", err)
		}
		defer win.Close()

		tb, ok := win.(contract.TitleBarTarget)
		if !ok {
			t.Fatal("cocoa Window must implement TitleBarTarget")
		}
		ctrl := win.(contract.WindowControlsTarget)
		native := win.(*Window)

		if got := ctrl.SafeInset(); got != (geom.Edges{}) {
			t.Errorf("initial SafeInset() = %+v, want zero", got)
		}
		if native.native.StyleMask()&appkit.WindowStyleFullSizeContentView != 0 {
			t.Error("initial StyleMask() has FullSizeContentView set, want clear")
		}

		if !tb.SetTitleBarStyle(contract.TitleBarCustom) {
			t.Fatal("SetTitleBarStyle(TitleBarCustom) = false, want true")
		}
		if native.native.StyleMask()&appkit.WindowStyleFullSizeContentView == 0 {
			t.Error("StyleMask() missing FullSizeContentView after switching to custom")
		}
		if inset := ctrl.SafeInset(); inset.Top < 20 || inset.Left < 50 {
			t.Errorf("custom SafeInset() = %+v, want Top >= 20 and Left >= 50", inset)
		}
		if native.titleBarStyle != contract.TitleBarCustom {
			t.Errorf("titleBarStyle = %v, want TitleBarCustom", native.titleBarStyle)
		}

		if !tb.SetTitleBarStyle(contract.TitleBarNative) {
			t.Fatal("SetTitleBarStyle(TitleBarNative) = false, want true")
		}
		if native.native.StyleMask()&appkit.WindowStyleFullSizeContentView != 0 {
			t.Error("StyleMask() still has FullSizeContentView after switching back to native")
		}
		if got := ctrl.SafeInset(); got != (geom.Edges{}) {
			t.Errorf("native SafeInset() = %+v, want zero", got)
		}
		if native.titleBarStyle != contract.TitleBarNative {
			t.Errorf("titleBarStyle = %v, want TitleBarNative", native.titleBarStyle)
		}
	})
}

func TestStartDragDefersPerformWindowDrag(t *testing.T) {
	onMainThread(t, func() {
		defer foundation.NewAutoreleasePool().Drain()

		app, err := OpenApp(contract.AppOptions{Accessory: true})
		if err != nil {
			t.Fatalf("OpenApp: %v", err)
		}
		defer app.Quit()

		win, err := app.OpenWindow(contract.WindowOptions{
			Title:         "DragProbe",
			Width:         400,
			Height:        300,
			Resizable:     true,
			Hidden:        true,
			TitleBarStyle: contract.TitleBarCustom,
		}, contract.Handler{})
		if err != nil {
			t.Fatalf("OpenWindow: %v", err)
		}
		defer win.Close()
		w := win.(*Window)

		// Outside any event dispatch the current NSEvent is nil: StartDrag
		// must return safely without arming or performing a drag.
		w.pendingDrag = false
		w.StartDrag()
		if w.pendingDrag {
			t.Error("pendingDrag armed with a nil current event, want false")
		}

		// A closed window must never arm a pending drag.
		w.closed.Store(true)
		w.pendingDrag = false
		w.StartDrag()
		if w.pendingDrag {
			t.Error("pendingDrag armed on a closed window, want false")
		}
	})
}

func TestSetTitleBarStyleRestoresOpaqueBackground(t *testing.T) {
	onMainThread(t, func() {
		defer foundation.NewAutoreleasePool().Drain()

		app, err := OpenApp(contract.AppOptions{Accessory: true})
		if err != nil {
			t.Fatalf("OpenApp: %v", err)
		}
		defer app.Quit()

		win, err := app.OpenWindow(contract.WindowOptions{
			Title:         "OpaqueRestore",
			Width:         400,
			Height:        300,
			Resizable:     true,
			Hidden:        true,
			Transparent:   true,
			Backdrop:      theme.BackdropWindow,
			TitleBarStyle: contract.TitleBarNative,
		}, contract.Handler{})
		if err != nil {
			t.Fatalf("OpenWindow: %v", err)
		}
		defer win.Close()

		native := win.(*Window)
		tb, ok := win.(contract.TitleBarTarget)
		if !ok {
			t.Fatal("cocoa Window must implement TitleBarTarget")
		}

		if !tb.SetTitleBarStyle(contract.TitleBarCustom) {
			t.Fatal("SetTitleBarStyle(TitleBarCustom) = false, want true")
		}
		if native.native.IsOpaque() {
			t.Error("NSWindow IsOpaque() = true in TitleBarCustom, want false")
		}

		if !tb.SetTitleBarStyle(contract.TitleBarNative) {
			t.Fatal("SetTitleBarStyle(TitleBarNative) = false, want true")
		}
		if !native.native.IsOpaque() {
			t.Error("NSWindow IsOpaque() = false after switching back to TitleBarNative, want true")
		}
	})
}
