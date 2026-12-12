package engine

import (
	"math"
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/gfx/backend"

	"github.com/masterkeysrd/kite/core/theme"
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
	ConfigureOpacityHost(e, &OpacityHost{
		OnSetTransparency: func(transparency float32, applied func(bool)) {
			got = append(got, transparency)
			applied(true)
		},
	})
	for _, opacity := range []float32{1, 0.25, 0, 2} {
		SetOpacity(e, opacity)
		e.Flush()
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

	ConfigureOpacityHost(e, &OpacityHost{
		OnSetTransparency: func(_ float32, applied func(bool)) { applied(false) },
	})

	if got := Opacity(e); got != 1 {
		t.Fatalf("initial Opacity = %v, want 1", got)
	}

	SetOpacity(e, 0)
	e.Flush()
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
	e.Flush()
	if got := Opacity(e); got != 0 {
		t.Fatalf("Opacity after SetOpacity(-0.5) = %v, want 0", got)
	}
	if got := e.painter.SceneTransparency(); got != 1 {
		t.Fatalf("Painter scene transparency after SetOpacity(-0.5) = %v, want 1", got)
	}

	SetOpacity(e, 1)
	e.Flush()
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

	ConfigureOpacityHost(e, &OpacityHost{
		OnSetTransparency: func(_ float32, applied func(bool)) { applied(false) },
	})

	baseColor := canvasColor(e.Theme().Scheme)
	if got := e.painter.CanvasColor(); got != baseColor {
		t.Fatalf("opaque canvas = %+v, want the theme color %+v", got, baseColor)
	}

	SetOpacity(e, 0.5)
	SetOpacity(e, 0.5)
	e.Flush()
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

func TestEngineTransparentBackdropKeepsCanvasAcrossThemeAndBackdrop(t *testing.T) {
	rec := &gputest.Recorder{}
	e := New(Options{
		Width:       320,
		Height:      240,
		ScaleFactor: 1,
	})
	e.Bind(rec, rec)
	defer e.Close()

	host := &stubBackdropHost{eng: e, supported: true}
	ConfigureBackdropHost(e, host)

	if got := e.painter.CanvasColor(); got.A != 1 {
		t.Fatalf("opaque canvas = %+v, want the opaque theme color", got)
	}
	e.SetBackdrop(theme.BackdropTransparent)
	if !e.BackdropActive() {
		t.Fatal("no backdrop active after SetBackdrop(BackdropTransparent)")
	}
	if got := e.EffectiveBackdrop(); got != theme.BackdropTransparent {
		t.Fatalf("effective backdrop = %v, want transparent", got)
	}
	if got := e.painter.CanvasColor(); got != (backend.Color{}) {
		t.Fatalf("transparent canvas = %+v, want transparent", got)
	}

	e.SetColorSchemePreference(theme.PreferenceLight)
	if got := e.painter.CanvasColor(); got != (backend.Color{}) {
		t.Fatalf("canvas after switching to light = %+v, want still transparent", got)
	}
	e.SetColorSchemePreference(theme.PreferenceDark)
	if got := e.painter.CanvasColor(); got != (backend.Color{}) {
		t.Fatalf("canvas after switching to dark = %+v, want still transparent", got)
	}

	e.SetBackdrop(theme.BackdropWindow)
	if !e.BackdropActive() {
		t.Fatal("no backdrop active after SetBackdrop(BackdropWindow)")
	}
	if got := e.painter.CanvasColor(); got != (backend.Color{}) {
		t.Fatalf("canvas under BackdropWindow = %+v, want transparent", got)
	}
	e.SetBackdrop(theme.BackdropOpaque)
	if e.BackdropActive() {
		t.Fatal("a backdrop is still active after SetBackdrop(BackdropOpaque)")
	}
	want := canvasColor(theme.SchemeDark)
	if got := e.painter.CanvasColor(); got != want {
		t.Fatalf("canvas after BackdropOpaque = %+v, want the dark theme color %+v", got, want)
	}
}

func TestCanvasColorFollowsScheme(t *testing.T) {
	light := backend.RGBA8(0xed, 0xf3, 0xf5, 0xff)
	dark := backend.RGBA8(0x0e, 0x1a, 0x1f, 0xff)
	if got := canvasColor(theme.SchemeLight); got != light {
		t.Errorf("light canvas = %+v, want %+v", got, light)
	}
	if got := canvasColor(theme.SchemeDark); got != dark {
		t.Errorf("dark canvas = %+v, want %+v", got, dark)
	}
}
