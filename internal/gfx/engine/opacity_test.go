package engine

import (
	"math"
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/gfx/backend"

	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/gpu/gputest"
)

func TestTransparencyOf(t *testing.T) {
	nan := float32(math.NaN())
	for _, tc := range []struct {
		name    string
		opacity float32
		want    float32
	}{
		{"opaque", 1, 0},
		{"clear", 0, 1},
		{"quarter", 0.25, 0.75},
		{"half", 0.5, 0.5},
		{"above one", 3, 0},
		{"below zero", -2, 1},
		{"NaN is opaque", nan, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := TransparencyOf(tc.opacity); got != tc.want {
				t.Errorf("TransparencyOf(%v) = %v, want %v", tc.opacity, got, tc.want)
			}
		})
	}
}

func TestSetOpacityHandsTransparencyToTheHost(t *testing.T) {
	rec := &gputest.Recorder{}
	e := New(Options{Width: 320, Height: 240, ScaleFactor: 1})
	e.Bind(rec, rec)
	defer e.Close()

	var got []float32
	ConfigureOpacityHost(e, &OpacityHost{OnSetTransparency: func(transparency float32) bool {
		got = append(got, transparency)
		return true
	}})
	for _, opacity := range []float32{1, 0.25, 0, 2} {
		SetOpacity(e, opacity)
	}
	if want := []float32{0, 0.75, 1, 0}; !slices.Equal(got, want) {
		t.Fatalf("host transparencies = %v, want %v", got, want)
	}
	if got := e.painter.SceneTransparency(); got != 0 {
		t.Fatalf("a native fade left a root layer: transparency %v", got)
	}
}

// Whole-window opacity without a native target fades the scene through one
// root layer on the painter; the opacity API itself stays CSS-style.
func TestEngineOpacityZeroIsFullyTransparent(t *testing.T) {
	rec := &gputest.Recorder{}
	e := New(Options{
		Width:       320,
		Height:      240,
		ScaleFactor: 1,
	})
	e.Bind(rec, rec)
	defer e.Close()

	ConfigureOpacityHost(e, &OpacityHost{OnSetTransparency: func(float32) bool { return false }})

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
	if got := e.painter.SceneTransparency(); got != 1 {
		t.Fatalf("Painter scene transparency = %v, want 1", got)
	}

	SetOpacity(e, -0.5)
	if got := Opacity(e); got != 0 {
		t.Fatalf("Opacity after SetOpacity(-0.5) = %v, want 0", got)
	}
	if got := e.painter.SceneTransparency(); got != 1 {
		t.Fatalf("Painter scene transparency after SetOpacity(-0.5) = %v, want 1", got)
	}

	SetOpacity(e, 1)
	if got := Opacity(e); got != 1 {
		t.Fatalf("Opacity after SetOpacity(1) = %v, want 1", got)
	}
	if ClientOpacityActive(e) {
		t.Fatal("expected client-side opacity disabled at full opacity")
	}
	if got := e.painter.SceneTransparency(); got != 0 {
		t.Fatalf("Painter scene transparency = %v, want 0", got)
	}
}

func TestEngineClientOpacityLeavesCanvasColorAlone(t *testing.T) {
	rec := &gputest.Recorder{}
	e := New(Options{
		Width:       320,
		Height:      240,
		ScaleFactor: 1,
	})
	e.Bind(rec, rec)
	defer e.Close()

	ConfigureOpacityHost(e, &OpacityHost{OnSetTransparency: func(float32) bool { return false }})

	base := style.Hex("#112233")
	e.SetClearColor(base)
	baseColor := backend.RGBA8(base.R, base.G, base.B, base.A)
	if got := e.painter.CanvasColor(); got != baseColor {
		t.Fatalf("explicit canvas = %+v, want %+v", got, baseColor)
	}

	SetOpacity(e, 0.5)
	SetOpacity(e, 0.5)
	if got := e.painter.CanvasColor(); got != baseColor {
		t.Fatalf("canvas after SetOpacity(0.5) = %+v, want %+v (the root layer fades it)", got, baseColor)
	}
	if got := e.painter.SceneTransparency(); got != 0.5 {
		t.Fatalf("scene transparency = %v, want 0.5", got)
	}

	SetOpacity(e, 0.5)
	ResetOpacity(e)
	if got := e.painter.CanvasColor(); got != baseColor {
		t.Fatalf("canvas after ResetOpacity = %+v, want %+v", got, baseColor)
	}
	if got := e.painter.SceneTransparency(); got != 0 {
		t.Fatalf("scene transparency after ResetOpacity = %v, want 0", got)
	}
}

// Regression test for transparent surfaces — covers the audit fix where a
// Transparent surface must keep a transparent canvas across theme changes and
// SetBackdrop(BackdropNone) without being marked explicit.
func TestEngineTransparentSurfaceKeepsCanvasAcrossThemeAndBackdrop(t *testing.T) {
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

	if got := e.painter.CanvasColor(); got != (backend.Color{}) {
		t.Fatalf("transparent surface canvas = %+v, want transparent", got)
	}
	if ExplicitClearColor(e) {
		t.Fatal("transparent surface default canvas must not be marked explicit")
	}

	e.SetColorSchemePreference(theme.PreferenceLight)
	if got := e.painter.CanvasColor(); got != (backend.Color{}) {
		t.Fatalf("canvas after switching to light = %+v, want still transparent", got)
	}
	e.SetColorSchemePreference(theme.PreferenceDark)
	if got := e.painter.CanvasColor(); got != (backend.Color{}) {
		t.Fatalf("canvas after switching to dark = %+v, want still transparent", got)
	}

	if !e.SetBackdrop(theme.BackdropWindow) {
		t.Fatal("SetBackdrop(BackdropWindow) returned false")
	}
	if got := e.painter.CanvasColor(); got != (backend.Color{}) {
		t.Fatalf("canvas under BackdropWindow = %+v, want transparent", got)
	}
	if e.SetBackdrop(theme.BackdropNone) {
		t.Fatal("SetBackdrop(BackdropNone) returned true")
	}
	if got := e.painter.CanvasColor(); got != (backend.Color{}) {
		t.Fatalf("canvas after BackdropNone on transparent surface = %+v, want still transparent", got)
	}
	if ExplicitClearColor(e) {
		t.Fatal("transparent surface must never become explicit through backdrop changes")
	}
}
