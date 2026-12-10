package gfx

import (
	"testing"

	"github.com/masterkeysrd/kite/internal/gfx/engine"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
)

func TestWindowConfigTitleBarArea(t *testing.T) {
	tests := []struct {
		name          string
		area          TitleBarArea
		wantStyle     platform.TitleBarStyle
		wantFrameless bool
	}{
		{"zero is the OS titlebar", TitleBarAreaNative, platform.TitleBarNative, false},
		{"overlay extends content", TitleBarAreaOverlay, platform.TitleBarCustom, false},
		{"none removes the frame", TitleBarAreaNone, platform.TitleBarNative, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			o := WindowConfig{TitleBar: TitleBarConfig{Area: tc.area}}.spec().options()
			if o.TitleBarStyle != tc.wantStyle || o.Frameless != tc.wantFrameless {
				t.Errorf("style=%v frameless=%v, want %v %v",
					o.TitleBarStyle, o.Frameless, tc.wantStyle, tc.wantFrameless)
			}
			if got := platform.TitleBarAreaOf(o); got != tc.area {
				t.Errorf("area round trip = %v, want %v", got, tc.area)
			}
		})
	}
}

func TestPanelConfigStaysFrameless(t *testing.T) {
	o := resolvePanelConfig(PanelConfig{}).spec.options()
	if !o.Frameless || o.TitleBarStyle != platform.TitleBarNative {
		t.Errorf("panel frameless=%v style=%v, want frameless native", o.Frameless, o.TitleBarStyle)
	}
}

func TestEngineSetTitleBarStyleNoEngine(t *testing.T) {
	if engine.SetTitleBarStyle(nil, uint8(platform.TitleBarCustom)) {
		t.Error("engine.SetTitleBarStyle(nil, ...) = true, want false")
	}
}
