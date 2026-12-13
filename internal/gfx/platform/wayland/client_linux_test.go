//go:build linux && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

package wayland

import (
	"os"
	"strings"
	"testing"
	"unsafe"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/gfx/backend"
)

func TestABILayouts(t *testing.T) {
	if got := unsafe.Sizeof(wlMessage{}); got != 24 {
		t.Errorf("sizeof(wl_message) = %d, want 24", got)
	}
	if got := unsafe.Sizeof(wlInterface{}); got != 40 {
		t.Errorf("sizeof(wl_interface) = %d, want 40", got)
	}
	if got := unsafe.Offsetof(wlInterface{}.Methods); got != 16 {
		t.Errorf("offsetof(wl_interface.methods) = %d, want 16", got)
	}
	if got := unsafe.Offsetof(wlInterface{}.Events); got != 32 {
		t.Errorf("offsetof(wl_interface.events) = %d, want 32", got)
	}
	if got := unsafe.Sizeof(wlArg(0)); got != 8 {
		t.Errorf("sizeof(wl_argument) = %d, want 8", got)
	}
	if got := unsafe.Sizeof(wlCursor{}); got != 24 {
		t.Errorf("sizeof(wl_cursor) = %d, want 24", got)
	}
	if got := unsafe.Sizeof(wlCursorImage{}); got != 20 {
		t.Errorf("sizeof(wl_cursor_image) = %d, want 20", got)
	}
	if got := unsafe.Sizeof(wlArray{}); got != 24 {
		t.Errorf("sizeof(wl_array) = %d, want 24", got)
	}
	if got := unsafe.Offsetof(wlArray{}.Data); got != 16 {
		t.Errorf("offsetof(wl_array.data) = %d, want 16", got)
	}
	if got := unsafe.Sizeof(libdecorInterface{}); got != 88 {
		t.Errorf("sizeof(libdecor_interface) = %d, want 88", got)
	}
	if got := unsafe.Offsetof(libdecorInterface{}.Error); got != 0 {
		t.Errorf("offsetof(libdecor_interface.error) = %d, want 0", got)
	}
	if got := unsafe.Offsetof(libdecorInterface{}.Reserved); got != 8 {
		t.Errorf("offsetof(libdecor_interface.reserved) = %d, want 8", got)
	}
	if got := unsafe.Sizeof(libdecorFrameInterface{}); got != 112 {
		t.Errorf("sizeof(libdecor_frame_interface) = %d, want 112", got)
	}
	if got := unsafe.Offsetof(libdecorFrameInterface{}.Configure); got != 0 {
		t.Errorf("offsetof(libdecor_frame_interface.configure) = %d, want 0", got)
	}
	if got := unsafe.Offsetof(libdecorFrameInterface{}.Close); got != 8 {
		t.Errorf("offsetof(libdecor_frame_interface.close) = %d, want 8", got)
	}
	if got := unsafe.Offsetof(libdecorFrameInterface{}.Commit); got != 16 {
		t.Errorf("offsetof(libdecor_frame_interface.commit) = %d, want 16", got)
	}
	if got := unsafe.Offsetof(libdecorFrameInterface{}.DismissPopup); got != 24 {
		t.Errorf("offsetof(libdecor_frame_interface.dismiss_popup) = %d, want 24", got)
	}
	if got := unsafe.Offsetof(libdecorFrameInterface{}.Reserved); got != 32 {
		t.Errorf("offsetof(libdecor_frame_interface.reserved) = %d, want 32", got)
	}
}

func TestLibdecorActivation(t *testing.T) {
	if os.Getenv("WAYLAND_DISPLAY") == "" {
		t.Skip("no WAYLAND_DISPLAY available")
	}

	win, err := CreateWindow(backend.WindowOptions{
		Title:     "libdecor-smoke",
		Width:     320,
		Height:    200,
		Resizable: true,
	})
	if err != nil {
		t.Fatalf("OpenWindow: %v", err)
	}
	w := win

	decorEnv := resolveDecorOverride(w.linuxCfg.WaylandDecoration)
	hasLibdecor := initLibdecor() == nil && (hasLibdecorPlugin(w.env.LibdecorPluginDir) || strings.EqualFold(strings.TrimSpace(decorEnv), "libdecor"))
	wantMode := chooseDecorationMode(decorEnv, false, w.decorManager != 0, hasLibdecor, w.subcompositor != 0 && w.shm != 0)
	if wantMode == decorationLibdecor {
		if w.libdecorCtx == 0 || w.libdecorFrame == 0 {
			w.Close()
			t.Fatalf("expected libdecor to activate when decorManager==0 and a usable libdecor plugin is available (ctx=%v, frame=%v)",
				w.libdecorCtx, w.libdecorFrame)
		}
		if w.xdgSurface != 0 || w.xdgToplevel != 0 {
			w.Close()
			t.Fatalf("expected libdecor to own xdg_surface/xdg_toplevel (xdgSurface=%v, xdgToplevel=%v)",
				w.xdgSurface, w.xdgToplevel)
		}
	}
	if !w.configured {
		w.Close()
		t.Fatal("expected initial configure before OpenWindow returned")
	}
	lw, lh, _ := w.Size()
	if lw <= 0 || lh <= 0 {
		w.Close()
		t.Fatalf("expected positive configured size, got (%v, %v)", lw, lh)
	}
	t.Logf("wayland window state: decorManager=%#x libdecorCtx=%#x libdecorFrame=%#x libdecorFD=%d size=(%v,%v)",
		w.decorManager, w.libdecorCtx, w.libdecorFrame, w.libdecorFD, lw, lh)
	w.SetTitle("libdecor-updated")

	w.Show()
	w.Close()

	// Frameless windows must bypass libdecor and use raw xdg-shell.
	framelessWin, err := CreateWindow(backend.WindowOptions{
		Title:     "frameless-smoke",
		Width:     240,
		Height:    160,
		Frameless: true,
	})
	if err != nil {
		t.Fatalf("OpenWindow(Frameless): %v", err)
	}
	fw := framelessWin
	if fw.libdecorFrame != 0 || fw.libdecorCtx != 0 {
		fw.Close()
		t.Fatalf("frameless window must not use libdecor (ctx=%v, frame=%v)", fw.libdecorCtx, fw.libdecorFrame)
	}
	if fw.xdgToplevel == 0 {
		fw.Close()
		t.Fatal("frameless window missing xdg_toplevel")
	}
	fw.Close()
}

func TestLibdecorDummyFallsBackToBuiltinCSD(t *testing.T) {
	if os.Getenv("WAYLAND_DISPLAY") == "" {
		t.Skip("no WAYLAND_DISPLAY available")
	}
	// Point libdecor at an empty plugin directory so libdecor-0 loads its built-in dummy
	// plugin (same behavior as Ubuntu when libdecor-0-plugin-1-gtk/cairo is absent).
	win, err := CreateWindow(backend.WindowOptions{
		Title:     "dummy-fallback-smoke",
		Width:     320,
		Height:    200,
		Resizable: true,
		Env:       backend.Environment{LibdecorPluginDir: t.TempDir()},
	})
	if err != nil {
		t.Fatalf("OpenWindow: %v", err)
	}
	w := win
	defer w.Close()

	if w.decorManager != 0 {
		t.Skip("compositor advertises server-side decorations; dummy libdecor fallback not exercised")
	}
	if w.decorMode != decorationBuiltinCSD {
		t.Fatalf("decorMode = %v, want decorationBuiltinCSD (libdecorFrame=%#x csd=%v)", w.decorMode, w.libdecorFrame, w.csd)
	}
	if w.libdecorFrame != 0 || w.libdecorCtx != 0 {
		t.Fatalf("expected dummy libdecor torn down, got ctx=%#x frame=%#x", w.libdecorCtx, w.libdecorFrame)
	}
	if w.csd == nil || w.csd.titleSurface == 0 || w.csd.titleBuf == nil {
		t.Fatalf("expected active builtinCSD fallback, got %+v", w.csd)
	}
	if w.surface == 0 || w.xdgToplevel == 0 {
		t.Fatalf("expected fresh wl_surface (%#x) and xdg_toplevel (%#x)", w.surface, w.xdgToplevel)
	}

	w.Show()
}

func TestBuiltinCSDActivation(t *testing.T) {
	if os.Getenv("WAYLAND_DISPLAY") == "" {
		t.Skip("no WAYLAND_DISPLAY available")
	}

	win, err := CreateWindow(backend.WindowOptions{
		Title:     "builtin-csd-smoke",
		Width:     320,
		Height:    200,
		Resizable: true,
		Linux:     backend.LinuxWindowConfig{WaylandDecoration: backend.LinuxDecorBuiltin},
	})
	if err != nil {
		t.Fatalf("OpenWindow: %v", err)
	}
	w := win

	if w.decorMode != decorationBuiltinCSD {
		w.Close()
		t.Fatalf("w.decorMode = %v, want decorationBuiltinCSD", w.decorMode)
	}
	if w.csd == nil {
		w.Close()
		t.Fatal("expected w.csd != nil")
	}
	if w.csd.titleSurface == 0 {
		w.Close()
		t.Fatal("expected w.csd.titleSurface != 0")
	}
	if w.csd.titleBuf == nil || w.csd.titleBuf.buf == 0 {
		w.Close()
		t.Fatalf("expected w.csd.titleBuf != nil with valid wl_buffer, got %+v", w.csd.titleBuf)
	}
	if !w.configured {
		w.Close()
		t.Fatal("expected initial configure before OpenWindow returned")
	}
	lw, lh, _ := w.Size()
	if lw <= 0 || lh <= 0 {
		w.Close()
		t.Fatalf("expected positive configured size, got (%v, %v)", lw, lh)
	}
	if w.Visible() {
		w.Close()
		t.Fatal("CreateWindow must leave the window hidden until Show")
	}
	if !w.Capabilities().Has(backend.CapFullscreen) {
		w.Close()
		t.Fatal("a hidden toplevel must already report CapFullscreen")
	}

	w.SetTitle("Updated")
	if w.csd.title != "Updated" {
		w.Close()
		t.Fatalf("w.csd.title = %q, want %q", w.csd.title, "Updated")
	}

	w.Show()
	w.Close()
}

func TestWindowThemeAndBackdropFallback(t *testing.T) {
	w := &Window{
		theme: theme.Theme{
			SystemScheme: theme.SchemeDark,
			Scheme:       theme.SchemeDark,
			HighContrast: true,
		},
		colorScheme: event.ColorSchemeDark,
	}

	if got := w.Theme(); got.Scheme != theme.SchemeDark || !got.HighContrast {
		t.Fatalf("initial Theme() = %+v", got)
	}
	w.SetColorSchemePreference(theme.PreferenceLight)
	if got := w.Theme(); got.Preference != theme.PreferenceLight || got.Scheme != theme.SchemeLight || got.SystemScheme != theme.SchemeDark {
		t.Fatalf("after PreferenceLight: %+v", got)
	}
	if got := w.ColorScheme(); got != event.ColorSchemeLight {
		t.Fatalf("ColorScheme() = %v, want light", got)
	}
	w.SetColorSchemePreference(theme.PreferenceSystem)
	if got := w.Theme(); got.Scheme != theme.SchemeDark {
		t.Fatalf("after PreferenceSystem: %+v", got)
	}

	if w.BackdropActive() || w.NeedsAlphaSurface() {
		t.Fatal("expected backdrop/alpha false initially")
	}
	if w.SetBackdrop(theme.BackdropWindow) {
		t.Fatal("expected SetBackdrop to return false without blurManager")
	}
	if w.BackdropActive() || w.NeedsAlphaSurface() {
		t.Fatal("expected backdrop/alpha to stay false without blurManager")
	}
	if w.SetBackdrop(theme.BackdropOpaque) {
		t.Fatal("expected SetBackdrop(BackdropOpaque) to return false")
	}

	// ext-background-effect-v1 with capability=0 (blur disabled) must stay inactive.
	w.bgEffectManager = 1
	w.surface = 1
	w.bgEffectCapsSeen = true
	w.bgEffectCaps = 0
	if w.SetBackdrop(theme.BackdropWindow) {
		t.Fatal("expected SetBackdrop to return false when ext-background-effect-v1 blur capability is unset")
	}
	if w.BackdropActive() {
		t.Fatal("expected BackdropActive() == false without blur capability")
	}
}

func TestBlurRegionRects(t *testing.T) {
	square := blurRegionRects(360, 260, 0)
	if len(square) != 1 || square[0] != ([4]int32{0, 0, 360, 260}) {
		t.Fatalf("square blurRegionRects = %v, want [[0 0 360 260]]", square)
	}

	rounded := blurRegionRects(360, 260, panelBlurCornerRadius)
	if len(rounded) != int(panelBlurCornerRadius)*2+1 {
		t.Fatalf("rounded strip count = %d, want %d", len(rounded), int(panelBlurCornerRadius)*2+1)
	}
	// Top and bottom corners must be inset while the middle band spans full width.
	if rounded[0][0] <= 0 || rounded[0][2] >= 360 {
		t.Fatalf("expected top strip inset, got %v", rounded[0])
	}
	mid := rounded[panelBlurCornerRadius]
	if mid != ([4]int32{0, panelBlurCornerRadius, 360, 260 - 2*panelBlurCornerRadius}) {
		t.Fatalf("middle band = %v", mid)
	}
	last := rounded[len(rounded)-1]
	if last[0] != rounded[0][0] || last[1] != 259 || last[2] != rounded[0][2] {
		t.Fatalf("bottom strip %v not symmetric with top strip %v", last, rounded[0])
	}
}

func TestNeedsAlphaSurface(t *testing.T) {
	base := func() *Window {
		return &Window{ownsDisplay: true}
	}

	w := base()
	if w.NeedsAlphaSurface() {
		t.Error("default window must not request an alpha surface")
	}
	w.transparent = true
	if !w.NeedsAlphaSurface() {
		t.Error("BackdropTransparent must request an alpha surface")
	}

	w = base()
	w.transparency = 0.5
	if !w.NeedsAlphaSurface() {
		t.Error("partial transparency must request an alpha surface")
	}

	w = base()
	w.titleBarStyle = backend.TitleBarCustom
	if !w.NeedsAlphaSurface() {
		t.Error("custom titlebar must request an alpha surface")
	}

	w = &Window{ownsDisplay: false, role: backend.WindowRolePanel}
	if !w.NeedsAlphaSurface() {
		t.Error("child panel popups must request an alpha surface")
	}
}

func TestTransparentBackdropNeedsNoBlur(t *testing.T) {
	w := &Window{linuxCfg: backend.LinuxWindowConfig{BackdropMode: backend.LinuxBackdropNone}}
	if w.SetBackdrop(theme.BackdropTransparent) {
		t.Error("a window without a surface cannot be see-through yet")
	}
	if w.backdrop != theme.BackdropTransparent {
		t.Errorf("stored backdrop = %v, want transparent even when blur is suppressed", w.backdrop)
	}
}

func TestSetTransparencyClamps(t *testing.T) {
	w := &Window{}
	if w.SetTransparency(2) {
		t.Error("SetTransparency must return false so the engine fades the content itself")
	}
	if got := w.Transparency(); got != 1 {
		t.Errorf("Transparency() = %v, want 1 after clamping high", got)
	}
	if w.SetTransparency(-1) {
		t.Error("SetTransparency must return false so the engine fades the content itself")
	}
	if got := w.Transparency(); got != 0 {
		t.Errorf("Transparency() = %v, want 0 after clamping low", got)
	}
	w.SetTransparency(0.25)
	if got := w.Transparency(); got != 0.25 {
		t.Errorf("Transparency() = %v, want 0.25", got)
	}
	if !w.NeedsAlphaSurface() {
		t.Error("partially transparent window must need an alpha surface")
	}

	nan := float32(0)
	nan = nan / nan
	if w.SetTransparency(nan) {
		t.Error("SetTransparency must return false so the engine fades the content itself")
	}
	if got := w.Transparency(); got != 0 {
		t.Errorf("Transparency() = %v after NaN, want 0", got)
	}
}

type recordingInbox struct{ posted []backend.RawEvent }

func (i *recordingInbox) Post(raw backend.RawEvent) { i.posted = append(i.posted, raw) }

func TestSurfaceReadinessTellsTheWindowWrapperWithoutPostingExpose(t *testing.T) {
	in := &recordingInbox{}
	w := &Window{in: in}
	var ready []bool
	w.OnReadyChange(func(r bool) { ready = append(ready, r) })

	for _, tc := range []struct {
		name       string
		configured bool
		wantReady  []bool
		wantExpose int
	}{
		{"initial state is reported", false, []bool{false}, 0},
		{"first configure acked", true, []bool{false, true}, 0},
		{"configure again changes nothing", true, []bool{false, true}, 0},
		{"unmapped", false, []bool{false, true, false}, 0},
		{"remapped and configured", true, []bool{false, true, false, true}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w.setConfigured(tc.configured)
			if len(ready) != len(tc.wantReady) {
				t.Fatalf("ready changes = %v, want %v", ready, tc.wantReady)
			}
			for i := range ready {
				if ready[i] != tc.wantReady[i] {
					t.Fatalf("ready changes = %v, want %v", ready, tc.wantReady)
				}
			}
			exposes := 0
			for _, raw := range in.posted {
				if _, ok := raw.(*backend.RawBeginFrameEvent); ok {
					exposes++
				}
			}
			if exposes != tc.wantExpose {
				t.Errorf("expose events = %d, want %d", exposes, tc.wantExpose)
			}
		})
	}
}

func TestBackdropModeSuppression(t *testing.T) {
	suppressed := &Window{linuxCfg: backend.LinuxWindowConfig{BackdropMode: backend.LinuxBackdropNone}}
	if suppressed.SetBackdrop(theme.BackdropWindow) {
		t.Error("LinuxBackdropNone must suppress the native blur backdrop")
	}
	if suppressed.BackdropActive() {
		t.Error("suppressed backdrop must stay inactive")
	}
	if suppressed.backdrop != theme.BackdropOpaque {
		t.Errorf("stored backdrop = %v, want BackdropOpaque under LinuxBackdropNone", suppressed.backdrop)
	}

	allowed := &Window{linuxCfg: backend.LinuxWindowConfig{BackdropMode: backend.LinuxBackdropBlur}}
	if allowed.SetBackdrop(theme.BackdropWindow) {
		t.Error("blur backdrop cannot activate without compositor blur objects")
	}
	if allowed.backdrop != theme.BackdropWindow {
		t.Errorf("stored backdrop = %v, want BackdropWindow under LinuxBackdropBlur", allowed.backdrop)
	}
}
