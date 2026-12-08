//go:build darwin

package appkit

import (
	"testing"

	"github.com/ebitengine/purego/objc"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
)

func TestThemeAndVisualEffectBindings(t *testing.T) {
	defer foundation.LockThreadWithPool()()
	if err := EnsureInitialized(); err != nil {
		t.Fatalf("EnsureInitialized: %v", err)
	}

	if a := AppearanceNamed(""); !a.IsNil() {
		t.Fatalf("AppearanceNamed(\"\") = %v, want nil", a)
	}
	aqua := AppearanceNamed("NSAppearanceNameAqua")
	if aqua.IsNil() {
		t.Fatal("AppearanceNamed(NSAppearanceNameAqua) returned nil")
	}
	if got := aqua.Name(); got != "NSAppearanceNameAqua" {
		t.Fatalf("aqua.Name() = %q, want NSAppearanceNameAqua", got)
	}
	dark := AppearanceNamed("NSAppearanceNameDarkAqua")
	if dark.IsNil() {
		t.Fatal("AppearanceNamed(NSAppearanceNameDarkAqua) returned nil")
	}
	if got := dark.Name(); got != "NSAppearanceNameDarkAqua" {
		t.Fatalf("dark.Name() = %q, want NSAppearanceNameDarkAqua", got)
	}

	app := SharedApplication()
	if app.IsNil() {
		t.Fatal("SharedApplication returned nil")
	}
	if name := app.EffectiveAppearanceName(); name == "" {
		t.Fatal("EffectiveAppearanceName returned empty string")
	}

	frame := foundation.Rect{Size: foundation.Size{Width: 200, Height: 120}}
	ev := NewVisualEffectView(frame)
	if ev.IsNil() {
		t.Fatal("NewVisualEffectView returned nil")
	}
	defer ev.Release()

	ev.SetMaterial(VisualEffectMaterialPopover)
	if got := ev.Material(); got != VisualEffectMaterialPopover {
		t.Fatalf("Material() = %d, want %d", got, VisualEffectMaterialPopover)
	}
	ev.SetMaterial(VisualEffectMaterialUnderWindowBackground)
	if got := ev.Material(); got != VisualEffectMaterialUnderWindowBackground {
		t.Fatalf("Material() = %d, want %d", got, VisualEffectMaterialUnderWindowBackground)
	}
	ev.SetBlendingMode(VisualEffectBlendingModeBehindWindow)
	ev.SetState(VisualEffectStateActive)
	ev.SetAutoresizingMask(ViewWidthSizable | ViewHeightSizable)
	ev.SetCornerRadius(10)
	if ev.MaskImage().IsNil() {
		t.Fatal("expected SetCornerRadius(10) to attach a non-nil MaskImage")
	}
	ev.SetCornerRadius(0)
	if !ev.MaskImage().IsNil() {
		t.Fatal("expected SetCornerRadius(0) to clear MaskImage")
	}

	child := NewView(objc.GetClass("NSView"), frame)
	if child.IsNil() {
		t.Fatal("NewView returned nil")
	}
	defer child.Release()
	child.SetAutoresizingMask(ViewWidthSizable | ViewHeightSizable)
	ev.AddSubview(child)

	accent := ControlAccentColor()
	if accent.A != 255 {
		t.Fatalf("ControlAccentColor() = %+v, want A == 255", accent)
	}

	ws, err := SharedWorkspace()
	if err != nil {
		t.Fatalf("SharedWorkspace: %v", err)
	}
	_ = ws.AccessibilityDisplayShouldReduceMotion()
	_ = ws.AccessibilityDisplayShouldIncreaseContrast()

	if GlassEffectAvailable() {
		gv := NewGlassEffectView(frame)
		if gv.IsNil() {
			t.Fatal("NewGlassEffectView returned nil on macOS 26+")
		}
		defer gv.Release()
		gv.SetCornerRadius(12)
		if got := gv.CornerRadius(); got != 12 {
			t.Fatalf("GlassEffectView.CornerRadius() = %v, want 12", got)
		}
		gv.SetClipsToBounds(true)
		if !gv.ClipsToBounds() {
			t.Fatal("expected GlassEffectView.ClipsToBounds() == true")
		}
		gv.SetStyle(GlassEffectStyleClear)
		if got := gv.Style(); got != GlassEffectStyleClear {
			t.Fatalf("GlassEffectView.Style() = %d, want %d", got, GlassEffectStyleClear)
		}
		gv.SetStyle(GlassEffectStyleRegular)
		gv.SetContentView(child)
		gv.SetContentView(View{})
	}
}

func TestColorComponentToByte(t *testing.T) {
	cases := []struct {
		in   float64
		want uint8
	}{
		{-0.25, 0},
		{0, 0},
		{0.5, 128},
		{1.0, 255},
		{1.5, 255},
	}
	for _, tc := range cases {
		if got := colorComponentToByte(tc.in); got != tc.want {
			t.Errorf("colorComponentToByte(%v) = %d, want %d", tc.in, got, tc.want)
		}
	}
}
