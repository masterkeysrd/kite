package engine

import (
	"math"
	"testing"

	"github.com/masterkeysrd/kite/gfx/backend"

	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/gpu/gputest"
)

// Regression tests for whole-window opacity — covers MIG-008i Wave 1 audit
// fixes: SetOpacity(0) must produce fully transparent client-side scene and
// opacity reporting, and syncClearOpacity must not compound clear-color alpha
// across repeated calls or fail to restore the unscaled color at opacity 1.

func TestEngineOpacityZeroIsFullyTransparent(t *testing.T) {
	rec := &gputest.Recorder{}
	e := New(Options{
		Width:       320,
		Height:      240,
		ScaleFactor: 1,
	})
	e.Bind(rec, rec)
	defer e.Close()

	// No native opacity target: the client-side fallback owns opacity.
	ConfigureOpacityHost(e, &OpacityHost{OnSetOpacity: func(float32) bool { return false }})

	if got := Opacity(e); got != 1 {
		t.Fatalf("initial Opacity = %v, want 1", got)
	}

	SetOpacity(e, 0)
	if got := Opacity(e); got != 0 {
		t.Fatalf("Opacity after SetOpacity(0) = %v, want 0 (fully transparent must be preserved)", got)
	}
	if !ClientOpacityActive(e) {
		t.Fatal("expected client-side opacity fallback after SetOpacity(0)")
	}
	if got := e.painter.SceneOpacity(); got != 0 {
		t.Fatalf("Painter scene opacity = %v, want 0", got)
	}
	if got := e.painter.Scene.ClearColor().A; got != 0 {
		t.Fatalf("ClearColor.A after SetOpacity(0) = %v, want 0", got)
	}

	// Negative requests clamp to 0 and stay fully transparent.
	SetOpacity(e, -0.5)
	if got := Opacity(e); got != 0 {
		t.Fatalf("Opacity after SetOpacity(-0.5) = %v, want 0", got)
	}
	if got := e.painter.Scene.ClearColor().A; got != 0 {
		t.Fatalf("ClearColor.A after SetOpacity(-0.5) = %v, want 0", got)
	}

	// Restoring full opacity disables the fallback and restores alpha 1.
	SetOpacity(e, 1)
	if got := Opacity(e); got != 1 {
		t.Fatalf("Opacity after SetOpacity(1) = %v, want 1", got)
	}
	if ClientOpacityActive(e) {
		t.Fatal("expected client-side opacity disabled at full opacity")
	}
	if got := e.painter.SceneOpacity(); got != 1 {
		t.Fatalf("Painter scene opacity = %v, want 1", got)
	}
}

func TestEngineSyncClearOpacityDoesNotCompound(t *testing.T) {
	rec := &gputest.Recorder{}
	e := New(Options{
		Width:       320,
		Height:      240,
		ScaleFactor: 1,
	})
	e.Bind(rec, rec)
	defer e.Close()

	ConfigureOpacityHost(e, &OpacityHost{OnSetOpacity: func(float32) bool { return false }})

	base := style.Hex("#112233")
	e.SetClearColor(base)
	baseColor := backend.RGBA8(base.R, base.G, base.B, base.A)
	if got := e.painter.Scene.ClearColor(); got != baseColor {
		t.Fatalf("explicit clearColor = %+v, want %+v", got, baseColor)
	}

	// Repeated SetOpacity calls must not compound the clear-color alpha.
	SetOpacity(e, 0.5)
	SetOpacity(e, 0.5)
	got := e.painter.Scene.ClearColor()
	if math.Abs(float64(got.A-0.5)) > 0.01 {
		t.Fatalf("ClearColor.A after two SetOpacity(0.5) calls = %v, want ~0.5 (no compounding)", got.A)
	}

	// Returning to full opacity restores the unscaled clear color.
	SetOpacity(e, 1)
	if got := e.painter.Scene.ClearColor(); got != baseColor {
		t.Fatalf("ClearColor after restoring opacity = %+v, want unscaled %+v", got, baseColor)
	}

	// Detaching the opacity target restores the unscaled clear color too.
	SetOpacity(e, 0.5)
	ResetOpacity(e)
	if got := e.painter.Scene.ClearColor(); got != baseColor {
		t.Fatalf("ClearColor after ResetOpacity = %+v, want unscaled %+v", got, baseColor)
	}
}

// Regression test for transparent surfaces — covers the audit fix where a
// Transparent surface must keep style.Transparent as its clear color across
// theme changes and SetBackdrop(BackdropNone) without being marked explicit.
func TestEngineTransparentSurfaceKeepsClearAcrossThemeAndBackdrop(t *testing.T) {
	rec := &gputest.Recorder{}
	e := New(Options{
		Width:       320,
		Height:      240,
		ScaleFactor: 1,
	})
	e.Bind(rec, rec)
	defer e.Close()

	host := &stubBackdropHost{supported: true}
	ConfigureBackdropHost(e, host)
	SetTransparentSurface(e, true)

	if got := e.painter.Scene.ClearColor(); got != (backend.Color{}) {
		t.Fatalf("transparent surface clearColor = %+v, want style.Transparent", got)
	}
	if ExplicitClearColor(e) {
		t.Fatal("transparent surface default clear color must not be marked explicit")
	}

	// Theme switch Light -> Dark keeps the transparent clear color.
	e.SetColorSchemePreference(theme.PreferenceLight)
	if got := e.painter.Scene.ClearColor(); got != (backend.Color{}) {
		t.Fatalf("clearColor after switching to light = %+v, want still transparent", got)
	}
	e.SetColorSchemePreference(theme.PreferenceDark)
	if got := e.painter.Scene.ClearColor(); got != (backend.Color{}) {
		t.Fatalf("clearColor after switching to dark = %+v, want still transparent", got)
	}

	// A live backdrop activates, then SetBackdrop(BackdropNone) must keep the
	// transparent surface transparent rather than falling back to opaque.
	if !e.SetBackdrop(theme.BackdropWindow) {
		t.Fatal("SetBackdrop(BackdropWindow) returned false")
	}
	if got := e.painter.Scene.ClearColor(); got != (backend.Color{}) {
		t.Fatalf("clearColor under BackdropWindow = %+v, want transparent", got)
	}
	if e.SetBackdrop(theme.BackdropNone) {
		t.Fatal("SetBackdrop(BackdropNone) returned true")
	}
	if got := e.painter.Scene.ClearColor(); got != (backend.Color{}) {
		t.Fatalf("clearColor after BackdropNone on transparent surface = %+v, want still transparent", got)
	}
	if ExplicitClearColor(e) {
		t.Fatal("transparent surface must never become explicit through backdrop changes")
	}
}
