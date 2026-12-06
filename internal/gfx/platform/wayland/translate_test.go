package wayland

import (
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/gfx/style"
	internalevent "github.com/masterkeysrd/kite/internal/event"
)

func TestWLFixedToFloat32(t *testing.T) {
	for _, tc := range []struct {
		raw  int32
		want float32
	}{
		{0, 0},
		{256, 1},
		{384, 1.5},
		{-256, -1},
		{128, 0.5},
	} {
		if got := wlFixedToFloat32(tc.raw); got != tc.want {
			t.Errorf("wlFixedToFloat32(%d) = %v, want %v", tc.raw, got, tc.want)
		}
	}
}

func TestScales(t *testing.T) {
	if got := fractionalScale(0); got != 1 {
		t.Errorf("fractionalScale(0) = %v, want 1", got)
	}
	if got := fractionalScale(120); got != 1 {
		t.Errorf("fractionalScale(120) = %v, want 1", got)
	}
	if got := fractionalScale(150); got != 1.25 {
		t.Errorf("fractionalScale(150) = %v, want 1.25", got)
	}
	if got := fractionalScale(240); got != 2 {
		t.Errorf("fractionalScale(240) = %v, want 2", got)
	}
	if got := integerScale(0); got != 1 {
		t.Errorf("integerScale(0) = %v, want 1", got)
	}
	if got := integerScale(-2); got != 1 {
		t.Errorf("integerScale(-2) = %v, want 1", got)
	}
	if got := integerScale(2); got != 2 {
		t.Errorf("integerScale(2) = %v, want 2", got)
	}
}

func TestPointerTranslation(t *testing.T) {
	if got := translatePointerButton(10, 20, btnLeft, pointerButtonPressed, key.ModShift); got == nil ||
		*got != (internalevent.RawMouse{X: 10, Y: 20, Button: event.ButtonLeft, Mod: key.ModShift}) {
		t.Errorf("left press = %+v", got)
	}
	if got := translatePointerButton(10, 20, btnRight, pointerButtonReleased, 0); got == nil ||
		*got != (internalevent.RawMouse{X: 10, Y: 20, Button: event.ButtonRight, Up: true}) {
		t.Errorf("right release = %+v", got)
	}
	if got := translatePointerButton(10, 20, btnMiddle, pointerButtonPressed, key.ModCtrl); got == nil ||
		*got != (internalevent.RawMouse{X: 10, Y: 20, Button: event.ButtonMiddle, Mod: key.ModCtrl}) {
		t.Errorf("middle press = %+v", got)
	}
	if got := translatePointerButton(10, 20, 0x199, pointerButtonPressed, 0); got != nil {
		t.Errorf("unknown button = %+v, want nil", got)
	}
	if got := translatePointerAxis(5, 6, pointerAxisVertical, 256*15, 0); got == nil || got.DeltaY != 15 {
		t.Errorf("vertical axis = %+v", got)
	}
	if got := translatePointerAxis(5, 6, pointerAxisHorizontal, -256*10, 0); got == nil || got.DeltaX != -10 {
		t.Errorf("horizontal axis = %+v", got)
	}
	if got := translatePointerAxis(5, 6, pointerAxisVertical, 0, 0); got != nil {
		t.Errorf("zero axis = %+v, want nil", got)
	}
}

func TestCursorNames(t *testing.T) {
	shapes := []style.CursorShape{
		style.CursorDefault,
		style.CursorPointer,
		style.CursorText,
		style.CursorNotAllowed,
		style.CursorGrab,
		style.CursorResizeEW,
		style.CursorResizeNS,
	}
	seen := make(map[string]bool)
	for _, s := range shapes {
		names := cursorNames(s)
		if len(names) == 0 || names[0] == "" {
			t.Errorf("cursorNames(%v) empty", s)
		}
		if seen[names[0]] {
			t.Errorf("duplicate primary cursor name %q", names[0])
		}
		seen[names[0]] = true
	}
}

func TestChooseDecorationMode(t *testing.T) {
	tests := []struct {
		name           string
		override       string
		frameless      bool
		hasServerDecor bool
		hasLibdecor    bool
		hasBuiltinCSD  bool
		want           decorationMode
	}{
		{
			name:           "frameless suppresses all decoration tiers",
			override:       "builtin",
			frameless:      true,
			hasServerDecor: true,
			hasLibdecor:    true,
			hasBuiltinCSD:  true,
			want:           decorationNone,
		},
		{
			name:           "frameless without decorations",
			frameless:      true,
			hasServerDecor: false,
			hasLibdecor:    false,
			hasBuiltinCSD:  false,
			want:           decorationNone,
		},
		{
			name:           "server-side decoration preferred over libdecor and builtin",
			hasServerDecor: true,
			hasLibdecor:    true,
			hasBuiltinCSD:  true,
			want:           decorationServerSide,
		},
		{
			name:           "server-side decoration without libdecor",
			hasServerDecor: true,
			hasLibdecor:    false,
			hasBuiltinCSD:  true,
			want:           decorationServerSide,
		},
		{
			name:           "libdecor used when no server-side decoration manager",
			hasServerDecor: false,
			hasLibdecor:    true,
			hasBuiltinCSD:  true,
			want:           decorationLibdecor,
		},
		{
			name:           "builtin CSD used when no ssd or libdecor",
			hasServerDecor: false,
			hasLibdecor:    false,
			hasBuiltinCSD:  true,
			want:           decorationBuiltinCSD,
		},
		{
			name:           "raw xdg-shell fallback when nothing available",
			hasServerDecor: false,
			hasLibdecor:    false,
			hasBuiltinCSD:  false,
			want:           decorationNone,
		},
		{
			name:           "override auto behaves like empty",
			override:       "auto",
			hasServerDecor: false,
			hasLibdecor:    false,
			hasBuiltinCSD:  true,
			want:           decorationBuiltinCSD,
		},
		{
			name:           "override builtin forces Tier 3 even when ssd and libdecor exist",
			override:       "builtin",
			hasServerDecor: true,
			hasLibdecor:    true,
			hasBuiltinCSD:  true,
			want:           decorationBuiltinCSD,
		},
		{
			name:           "override libdecor prefers libdecor over ssd",
			override:       "libdecor",
			hasServerDecor: true,
			hasLibdecor:    true,
			hasBuiltinCSD:  true,
			want:           decorationLibdecor,
		},
		{
			name:           "override ssd picks ssd when available",
			override:       "ssd",
			hasServerDecor: true,
			hasLibdecor:    true,
			hasBuiltinCSD:  true,
			want:           decorationServerSide,
		},
		{
			name:           "override none disables decorations",
			override:       "none",
			hasServerDecor: true,
			hasLibdecor:    true,
			hasBuiltinCSD:  true,
			want:           decorationNone,
		},
		{
			name:           "override builtin falls back to none when subcompositor/shm missing",
			override:       "builtin",
			hasServerDecor: false,
			hasLibdecor:    false,
			hasBuiltinCSD:  false,
			want:           decorationNone,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := chooseDecorationMode(tc.override, tc.frameless, tc.hasServerDecor, tc.hasLibdecor, tc.hasBuiltinCSD); got != tc.want {
				t.Errorf("chooseDecorationMode(%q, %v, %v, %v, %v) = %v, want %v",
					tc.override, tc.frameless, tc.hasServerDecor, tc.hasLibdecor, tc.hasBuiltinCSD, got, tc.want)
			}
		})
	}
}

func TestParseColorSchemeOutput(t *testing.T) {
	tests := []struct {
		name      string
		gsettings string
		gtk       string
		xdg       string
		want      event.ColorScheme
	}{
		{"gsettings prefer-dark", "'prefer-dark'\n", "", "ubuntu:GNOME", event.ColorSchemeDark},
		{"gsettings prefer-light", "'prefer-light'\n", "", "ubuntu:GNOME", event.ColorSchemeLight},
		{"gsettings default", "'default'\n", "", "ubuntu:GNOME", event.ColorSchemeLight},
		{"gtk dark overrides prefer-light", "'prefer-light'\n", "Adwaita:dark", "GNOME", event.ColorSchemeDark},
		{"gtk light overrides prefer-dark", "'prefer-dark'\n", "Yaru-light", "ubuntu:GNOME", event.ColorSchemeLight},
		{"gtk neutral honors gsettings prefer-dark", "'prefer-dark'\n", "Adwaita", "GNOME", event.ColorSchemeDark},
		{"empty fallback light", "", "", "", event.ColorSchemeLight},
		{"empty fallback xdg dark", "", "", "Custom-Dark", event.ColorSchemeDark},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := parseColorSchemeOutput(tc.gsettings, tc.gtk, tc.xdg); got != tc.want {
				t.Errorf("parseColorSchemeOutput(%q, %q, %q) = %v, want %v",
					tc.gsettings, tc.gtk, tc.xdg, got, tc.want)
			}
		})
	}
}

func BenchmarkWLFixedToFloat32(b *testing.B) {
	b.ReportAllocs()
	var sink float32
	for b.Loop() {
		sink = wlFixedToFloat32(384)
	}
	_ = sink
}

func BenchmarkTranslatePointerButton(b *testing.B) {
	b.ReportAllocs()
	var sink *internalevent.RawMouse
	for b.Loop() {
		sink = translatePointerButton(100, 200, btnLeft, pointerButtonPressed, key.ModShift)
	}
	_ = sink
}

func BenchmarkTranslatePointerAxis(b *testing.B) {
	b.ReportAllocs()
	var sink *internalevent.RawMouse
	for b.Loop() {
		sink = translatePointerAxis(100, 200, pointerAxisVertical, 256*15, 0)
	}
	_ = sink
}
