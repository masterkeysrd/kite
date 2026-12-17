package win32

import (
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/gfx/backend"
)

func TestModifiersFromState(t *testing.T) {
	tests := []struct {
		name                   string
		shift, ctrl, alt, meta bool
		want                   key.Mod
	}{
		{"none", false, false, false, false, 0},
		{"shift", true, false, false, false, key.ModShift},
		{"ctrl", false, true, false, false, key.ModCtrl},
		{"alt", false, false, true, false, key.ModAlt},
		{"meta", false, false, false, true, key.ModMeta},
		{"all", true, true, true, true, key.ModShift | key.ModCtrl | key.ModAlt | key.ModMeta},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := modifiersFromState(tc.shift, tc.ctrl, tc.alt, tc.meta); got != tc.want {
				t.Errorf("modifiersFromState = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestTranslateVirtualKey(t *testing.T) {
	tests := []struct {
		name   string
		vk     uint32
		mod    key.Mod
		repeat bool
		up     bool
		want   key.Key
		wantOK bool
	}{
		{"left", vkLeft, 0, false, false, key.Key{Code: key.KeyLeft}, true},
		{"right", vkRight, 0, false, false, key.Key{Code: key.KeyRight}, true},
		{"up", vkUp, key.ModShift, false, false, key.Key{Code: key.KeyUp, Mod: key.ModShift}, true},
		{"down repeat", vkDown, 0, true, false, key.Key{Code: key.KeyDown, IsRepeat: true}, true},
		{"down up clears repeat", vkDown, 0, true, true, key.Key{Code: key.KeyDown}, true},
		{"home", vkHome, 0, false, false, key.Key{Code: key.KeyHome}, true},
		{"end", vkEnd, 0, false, false, key.Key{Code: key.KeyEnd}, true},
		{"pgup", vkPrior, 0, false, false, key.Key{Code: key.KeyPgUp}, true},
		{"pgdown", vkNext, 0, false, false, key.Key{Code: key.KeyPgDown}, true},
		{"backspace", vkBack, 0, false, false, key.Key{Code: key.KeyBackspace}, true},
		{"delete", vkDelete, 0, false, false, key.Key{Code: key.KeyDelete}, true},
		{"insert", vkInsert, 0, false, false, key.Key{Code: key.KeyInsert}, true},
		{"enter", vkReturn, 0, false, false, key.Key{Code: key.KeyEnter}, true},
		{"tab", vkTab, key.ModShift, false, false, key.Key{Code: key.KeyTab, Mod: key.ModShift}, true},
		{"escape", vkEscape, 0, false, false, key.Key{Code: key.KeyEscape}, true},
		{"F1", vkF1, 0, false, false, key.Key{Code: key.KeyF1}, true},
		{"F2", vkF2, 0, false, false, key.Key{Code: key.KeyF2}, true},
		{"F3", vkF3, 0, false, false, key.Key{Code: key.KeyF3}, true},
		{"F4", vkF4, key.ModAlt, false, false, key.Key{Code: key.KeyF4, Mod: key.ModAlt}, true},
		{"F5", vkF5, 0, false, false, key.Key{Code: key.KeyF5}, true},
		{"F6", vkF6, 0, false, false, key.Key{Code: key.KeyF6}, true},
		{"F7", vkF7, 0, false, false, key.Key{Code: key.KeyF7}, true},
		{"F8", vkF8, 0, false, false, key.Key{Code: key.KeyF8}, true},
		{"F9", vkF9, 0, false, false, key.Key{Code: key.KeyF9}, true},
		{"F10", vkF10, 0, false, false, key.Key{Code: key.KeyF10}, true},
		{"F11", vkF11, 0, false, false, key.Key{Code: key.KeyF11}, true},
		{"F12", vkF12, 0, false, false, key.Key{Code: key.KeyF12}, true},
		{"plain space down deferred to WM_CHAR", vkSpace, 0, false, false, key.Key{}, false},
		{"ctrl+space shortcut", vkSpace, key.ModCtrl, false, false, key.Key{Code: key.KeySpace, Mod: key.ModCtrl}, true},
		{"space keyup", vkSpace, 0, false, true, key.Key{Code: key.KeySpace}, true},
		{"plain letter down deferred to WM_CHAR", vkA, 0, false, false, key.Key{}, false},
		{"shift letter down deferred to WM_CHAR", vkA, key.ModShift, false, false, key.Key{}, false},
		{"plain letter keyup", vkA, 0, false, true, key.Key{Code: 'a'}, true},
		{"ctrl+c", 'C', key.ModCtrl, false, false, key.Key{Code: 'c', Mod: key.ModCtrl}, true},
		{"ctrl+v", 'V', key.ModCtrl, false, false, key.Key{Code: 'v', Mod: key.ModCtrl}, true},
		{"ctrl+a", 'A', key.ModCtrl, false, false, key.Key{Code: 'a', Mod: key.ModCtrl}, true},
		{"ctrl+shift+z", 'Z', key.ModCtrl | key.ModShift, false, false, key.Key{Code: 'z', Mod: key.ModCtrl | key.ModShift}, true},
		{"alt+1", '1', key.ModAlt, false, false, key.Key{Code: '1', Mod: key.ModAlt}, true},
		{"meta+9", '9', key.ModMeta, false, false, key.Key{Code: '9', Mod: key.ModMeta}, true},
		{"super+k", 'K', key.ModSuper, false, false, key.Key{Code: 'k', Mod: key.ModSuper}, true},
		{"ctrl+minus", vkOemMinus, key.ModCtrl, false, false, key.Key{Code: '-', Mod: key.ModCtrl}, true},
		{"ctrl+plus", vkOemPlus, key.ModCtrl, false, false, key.Key{Code: '=', Mod: key.ModCtrl}, true},
		{"ctrl+slash", vkOem2, key.ModCtrl, false, false, key.Key{Code: '/', Mod: key.ModCtrl}, true},
		{"process key", vkProcessKey, 0, false, false, key.Key{}, true},
		{"process repeat", vkProcessKey, 0, true, false, key.Key{IsRepeat: true}, true},
		{"process up", vkProcessKey, key.ModShift, true, true, key.Key{Mod: key.ModShift}, true},
		{"pure modifier ignored", vkShift, key.ModShift, false, false, key.Key{}, false},
		{"unknown vk ignored", 0xFF, key.ModCtrl, false, false, key.Key{}, false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := translateVirtualKey(tc.vk, tc.mod, tc.repeat, tc.up)
			if ok != tc.wantOK || got != tc.want {
				t.Errorf("translateVirtualKey(0x%X, %v, %v, %v) = (%+v, %v), want (%+v, %v)",
					tc.vk, tc.mod, tc.repeat, tc.up, got, ok, tc.want, tc.wantOK)
			}
		})
	}

	// Verify translated shortcuts match Kite's Key.MatchString helpers.
	for _, sc := range []struct {
		vk   uint32
		mod  key.Mod
		expr string
	}{
		{'C', key.ModCtrl, "ctrl+c"},
		{'V', key.ModCtrl, "ctrl+v"},
		{'A', key.ModCtrl, "ctrl+a"},
		{'Z', key.ModCtrl, "ctrl+z"},
	} {
		k, ok := translateVirtualKey(sc.vk, sc.mod, false, false)
		if !ok || !k.MatchString(sc.expr) {
			t.Errorf("expected VK 0x%X + %v to match %q, got (%+v, %v)", sc.vk, sc.mod, sc.expr, k, ok)
		}
	}
}

func TestTranslateCharAndSurrogates(t *testing.T) {
	t.Run("basic and filtering", func(t *testing.T) {
		tests := []struct {
			name   string
			unit   uint16
			mod    key.Mod
			repeat bool
			want   key.Key
			wantOK bool
		}{
			{"lowercase a", 'a', 0, false, key.Key{Code: 'a', Text: "a"}, true},
			{"uppercase A with shift", 'A', key.ModShift, false, key.Key{Code: 'a', Text: "A", Mod: key.ModShift}, true},
			{"space", ' ', 0, false, key.Key{Code: key.KeySpace, Text: " "}, true},
			{"repeat", 'x', 0, true, key.Key{Code: 'x', Text: "x", IsRepeat: true}, true},
			{"CJK BMP", '界', 0, false, key.Key{Code: '界', Text: "界"}, true},
			{"control NUL filtered", 0x00, 0, false, key.Key{}, false},
			{"control CR filtered", '\r', 0, false, key.Key{}, false},
			{"control LF filtered", '\n', 0, false, key.Key{}, false},
			{"control ESC filtered", 0x1B, 0, false, key.Key{}, false},
			{"control DEL 0x7F filtered", 0x7F, 0, false, key.Key{}, false},
			{"ctrl shortcut skipped", 'c', key.ModCtrl, false, key.Key{}, false},
			{"alt shortcut skipped", 'c', key.ModAlt, false, key.Key{}, false},
			{"meta shortcut skipped", 'c', key.ModMeta, false, key.Key{}, false},
			{"altgr allowed", '@', key.ModCtrl | key.ModAlt, false, key.Key{Code: '@', Text: "@"}, true},
			{"altgr with shift allowed", '€', key.ModCtrl | key.ModAlt | key.ModShift, false, key.Key{Code: '€', Text: "€", Mod: key.ModShift}, true},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				var st surrogateState
				got, ok := translateChar(&st, tc.unit, tc.mod, tc.repeat)
				if ok != tc.wantOK || got != tc.want {
					t.Errorf("translateChar(0x%04X, %v) = (%+v, %v), want (%+v, %v)",
						tc.unit, tc.mod, got, ok, tc.want, tc.wantOK)
				}
			})
		}
	})

	t.Run("surrogate pair emoji", func(t *testing.T) {
		var st surrogateState
		// U+1F600 😀 = 0xD83D 0xDE00
		if k, ok := translateChar(&st, 0xD83D, 0, false); ok {
			t.Fatalf("high surrogate returned key %+v, want pending", k)
		}
		got, ok := translateChar(&st, 0xDE00, 0, false)
		want := key.Key{Code: '😀', Text: "😀"}
		if !ok || got != want {
			t.Fatalf("low surrogate = (%+v, %v), want (%+v, true)", got, ok, want)
		}
		// Subsequent BMP character works cleanly.
		got, ok = translateChar(&st, '!', 0, false)
		if !ok || got != (key.Key{Code: '!', Text: "!"}) {
			t.Fatalf("post-emoji char = (%+v, %v)", got, ok)
		}
	})

	t.Run("malformed surrogates", func(t *testing.T) {
		var st surrogateState
		// Lone low surrogate is discarded.
		if k, ok := translateChar(&st, 0xDC00, 0, false); ok {
			t.Fatalf("lone low surrogate emitted %+v, want false", k)
		}
		// Unpaired high surrogate replaced by a second high surrogate, then paired with valid low.
		if _, ok := translateChar(&st, 0xD800, 0, false); ok {
			t.Fatalf("first high surrogate should not emit")
		}
		if _, ok := translateChar(&st, 0xD83D, 0, false); ok {
			t.Fatalf("second high surrogate should not emit")
		}
		// U+1F680 🚀 = 0xD83D 0xDE80
		got, ok := translateChar(&st, 0xDE80, 0, false)
		if !ok || got != (key.Key{Code: '🚀', Text: "🚀"}) {
			t.Fatalf("recovered pair = (%+v, %v), want 🚀", got, ok)
		}
		// Unpaired high surrogate followed by BMP clears stale high state.
		if _, ok := translateChar(&st, 0xD83D, 0, false); ok {
			t.Fatalf("high surrogate should not emit")
		}
		got, ok = translateChar(&st, 'z', 0, false)
		if !ok || got != (key.Key{Code: 'z', Text: "z"}) {
			t.Fatalf("BMP after lone high = (%+v, %v), want z", got, ok)
		}
		// Subsequent lone low surrogate must still be rejected.
		if k, ok := translateChar(&st, 0xDE00, 0, false); ok {
			t.Fatalf("stale high surrogate leaked: got %+v", k)
		}
	})
}

func TestParseLParamSigned(t *testing.T) {
	pack := func(x, y int16) uintptr {
		return uintptr(uint16(x)) | (uintptr(uint16(y)) << 16)
	}

	tests := []struct {
		name  string
		x, y  int16
		wantX int32
		wantY int32
	}{
		{"origin", 0, 0, 0, 0},
		{"positive", 1920, 1080, 1920, 1080},
		{"negative both", -10, -25, -10, -25},
		{"negative one", -1, -1, -1, -1},
		{"mixed signs", -320, 480, -320, 480},
		{"extremes", -32768, 32767, -32768, 32767},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotX, gotY := parseLParamSigned(pack(tc.x, tc.y))
			if gotX != tc.wantX || gotY != tc.wantY {
				t.Errorf("parseLParamSigned(%d, %d) = (%d, %d), want (%d, %d)",
					tc.x, tc.y, gotX, gotY, tc.wantX, tc.wantY)
			}
		})
	}
}

func TestDPIScaling(t *testing.T) {
	for _, tc := range []struct {
		dpi  uint32
		want float32
	}{
		{0, 1.0},
		{96, 1.0},
		{120, 1.25},
		{144, 1.5},
		{192, 2.0},
	} {
		if got := dpiToScale(tc.dpi); got != tc.want {
			t.Errorf("dpiToScale(%d) = %v, want %v", tc.dpi, got, tc.want)
		}
	}

	if got := physicalToLogical(300, 1.5); got != 200 {
		t.Errorf("physicalToLogical(300, 1.5) = %v, want 200", got)
	}
	if got := physicalToLogical(-30, 2.0); got != -15 {
		t.Errorf("physicalToLogical(-30, 2.0) = %v, want -15", got)
	}
	if got := physicalToLogical(100, 0); got != 100 {
		t.Errorf("physicalToLogical(100, 0) = %v, want 100", got)
	}

	if got := logicalToPhysical(800, 1.5); got != 1200 {
		t.Errorf("logicalToPhysical(800, 1.5) = %v, want 1200", got)
	}
	if got := logicalToPhysical(100.4, 2.0); got != 201 {
		t.Errorf("logicalToPhysical(100.4, 2.0) = %v, want 201", got)
	}
	if got := logicalToPhysical(400, 0); got != 400 {
		t.Errorf("logicalToPhysical(400, 0) = %v, want 400", got)
	}
}

func TestTranslateWheel(t *testing.T) {
	tests := []struct {
		name   string
		lx, ly float32
		delta  int16
		axis   wheelAxis
		mod    key.Mod
		want   *backend.RawMouseEvent
	}{
		{
			name:  "vertical scroll up (+120 -> negative DeltaY)",
			lx:    100,
			ly:    200,
			delta: 120,
			want:  &backend.RawMouseEvent{X: 100, Y: 200, Action: event.MouseWheel, DeltaY: -48},
		},
		{
			name:  "vertical scroll down (-120 -> positive DeltaY)",
			lx:    100,
			ly:    200,
			delta: -120,
			mod:   key.ModCtrl,
			want: &backend.RawMouseEvent{
				X: 100, Y: 200, Action: event.MouseWheel, DeltaY: 48, Mod: key.ModCtrl,
			},
		},
		{
			name:  "horizontal scroll right (+120 -> positive DeltaX)",
			lx:    50,
			ly:    75,
			delta: 120,
			axis:  wheelHorizontal,
			want:  &backend.RawMouseEvent{X: 50, Y: 75, Action: event.MouseWheel, DeltaX: 48},
		},
		{
			name:  "horizontal scroll left (-120 -> negative DeltaX)",
			lx:    50,
			ly:    75,
			delta: -120,
			axis:  wheelHorizontal,
			mod:   key.ModShift,
			want: &backend.RawMouseEvent{
				X: 50, Y: 75, Action: event.MouseWheel, DeltaX: -48, Mod: key.ModShift,
			},
		},
		{
			name:  "high-resolution quarter notch",
			lx:    10,
			ly:    20,
			delta: -30,
			want:  &backend.RawMouseEvent{X: 10, Y: 20, Action: event.MouseWheel, DeltaY: 12},
		},
		{
			name:  "zero delta ignored",
			lx:    10,
			ly:    20,
			delta: 0,
			want:  nil,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			at := geom.Point{X: tc.lx, Y: tc.ly}
			got := translateWheel(at, tc.delta, tc.axis, tc.mod)
			if tc.want == nil {
				if got != nil {
					t.Fatalf("translateWheel = %+v, want nil", got)
				}
				return
			}
			if got == nil || *got != *tc.want {
				t.Errorf("translateWheel = %+v, want %+v", got, tc.want)
			}
		})
	}

	// Verify signed wheel delta extraction from wParam high word.
	negDelta := int16(-120)
	negWParam := uintptr(uint16(negDelta)) << 16
	if got := wheelDeltaFromWParam(negWParam); got != -120 {
		t.Errorf("wheelDeltaFromWParam(-120) = %d, want -120", got)
	}
	posDelta := int16(120)
	posWParam := uintptr(uint16(posDelta)) << 16
	if got := wheelDeltaFromWParam(posWParam); got != 120 {
		t.Errorf("wheelDeltaFromWParam(+120) = %d, want +120", got)
	}
}

func TestActiveButtonAndKeyRepeat(t *testing.T) {
	if got := activeButtonFromWParam(mkLButton); got != event.ButtonLeft {
		t.Errorf("left = %v, want ButtonLeft", got)
	}
	if got := activeButtonFromWParam(mkMButton); got != event.ButtonMiddle {
		t.Errorf("middle = %v, want ButtonMiddle", got)
	}
	if got := activeButtonFromWParam(mkRButton); got != event.ButtonRight {
		t.Errorf("right = %v, want ButtonRight", got)
	}
	if got := activeButtonFromWParam(mkShift | mkControl); got != event.ButtonNone {
		t.Errorf("none = %v, want ButtonNone", got)
	}
	if isKeyRepeat(0) {
		t.Errorf("isKeyRepeat(0) = true, want false")
	}
	if !isKeyRepeat(1 << 30) {
		t.Errorf("isKeyRepeat(1<<30) = false, want true")
	}
}

func TestWindowStyles(t *testing.T) {
	tests := []struct {
		name      string
		frameless bool
		resizable bool
		wantStyle uint32
		wantEx    uint32
	}{
		{
			name:      "framed resizable",
			frameless: false,
			resizable: true,
			wantStyle: wsOverlapped | wsCaption | wsSysMenu | wsMinimizeBox | wsThickFrame | wsMaximizeBox | wsClipSiblings | wsClipChildren,
			wantEx:    wsExAppWindow,
		},
		{
			name:      "framed fixed",
			frameless: false,
			resizable: false,
			wantStyle: wsOverlapped | wsCaption | wsSysMenu | wsMinimizeBox | wsClipSiblings | wsClipChildren,
			wantEx:    wsExAppWindow,
		},
		{
			name:      "frameless fixed",
			frameless: true,
			resizable: false,
			wantStyle: wsPopup | wsClipSiblings | wsClipChildren,
			wantEx:    wsExAppWindow,
		},
		{
			name:      "frameless resizable",
			frameless: true,
			resizable: true,
			wantStyle: wsPopup | wsClipSiblings | wsClipChildren,
			wantEx:    wsExAppWindow,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			st, ex := windowStyles(tc.frameless, tc.resizable)
			if st != tc.wantStyle || ex != tc.wantEx {
				t.Errorf("windowStyles(%v, %v) = (0x%08X, 0x%08X), want (0x%08X, 0x%08X)",
					tc.frameless, tc.resizable, st, ex, tc.wantStyle, tc.wantEx)
			}
		})
	}
}

func TestCursorResourceID(t *testing.T) {
	tests := []struct {
		shape backend.Cursor
		want  uintptr
	}{
		{backend.CursorDefault, idcArrow},
		{backend.CursorPointer, idcHand},
		{backend.CursorText, idcIBeam},
		{backend.CursorNotAllowed, idcNo},
		{backend.CursorGrab, idcSizeAll},
		{backend.CursorResizeEW, idcSizeWE},
		{backend.CursorResizeNS, idcSizeNS},
		{backend.Cursor(99), idcArrow},
	}

	seen := make(map[uintptr]bool)
	for i, tc := range tests {
		got := cursorResourceID(tc.shape)
		if got != tc.want {
			t.Errorf("cursorResourceID(%v) = %d, want %d", tc.shape, got, tc.want)
		}
		if i < 7 {
			if seen[got] {
				t.Errorf("duplicate cursor resource ID %d for shape %v", got, tc.shape)
			}
			seen[got] = true
		}
	}
}

func TestParseAppsUseLightTheme(t *testing.T) {
	tests := []struct {
		name string
		val  uint32
		ok   bool
		want event.ColorScheme
	}{
		{"dark mode", 0, true, event.ColorSchemeDark},
		{"light mode", 1, true, event.ColorSchemeLight},
		{"non-zero light", 2, true, event.ColorSchemeLight},
		{"missing defaults to light", 0, false, event.ColorSchemeLight},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := parseAppsUseLightTheme(tc.val, tc.ok); got != tc.want {
				t.Errorf("parseAppsUseLightTheme(%d, %v) = %v, want %v", tc.val, tc.ok, got, tc.want)
			}
		})
	}
}

func TestIMECaretPhysicalRect(t *testing.T) {
	tests := []struct {
		name                       string
		rect                       geom.Rect
		scale                      float32
		wantL, wantT, wantR, wantB int32
	}{
		{
			name:  "1x DPI",
			rect:  geom.Rect{Origin: geom.Point{X: 24, Y: 40}, Size: geom.Size{Width: 2, Height: 18}},
			scale: 1.0,
			wantL: 24, wantT: 40, wantR: 26, wantB: 58,
		},
		{
			name:  "1.5x DPI",
			rect:  geom.Rect{Origin: geom.Point{X: 10.5, Y: 20}, Size: geom.Size{Width: 1.5, Height: 16}},
			scale: 1.5,
			wantL: 16, wantT: 30, wantR: 18, wantB: 54,
		},
		{
			name:  "2x DPI",
			rect:  geom.Rect{Origin: geom.Point{X: 100, Y: 50}, Size: geom.Size{Width: 1, Height: 20}},
			scale: 2.0,
			wantL: 200, wantT: 100, wantR: 202, wantB: 140,
		},
		{
			name:  "zero scale and zero size clamped",
			rect:  geom.Rect{Origin: geom.Point{X: 5, Y: 7}, Size: geom.Size{Width: 0, Height: 0}},
			scale: 0,
			wantL: 5, wantT: 7, wantR: 6, wantB: 8,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			l, top, r, b := imeCaretPhysicalRect(tc.rect, tc.scale)
			if l != tc.wantL || top != tc.wantT || r != tc.wantR || b != tc.wantB {
				t.Errorf("imeCaretPhysicalRect(%+v, %v) = (%d, %d, %d, %d), want (%d, %d, %d, %d)",
					tc.rect, tc.scale, l, top, r, b, tc.wantL, tc.wantT, tc.wantR, tc.wantB)
			}
		})
	}
}

func BenchmarkTranslateVirtualKey(b *testing.B) {
	b.ReportAllocs()
	var sink key.Key
	var ok bool
	for b.Loop() {
		sink, ok = translateVirtualKey('C', key.ModCtrl, false, false)
	}
	_, _ = sink, ok
}

func BenchmarkTranslateWheel(b *testing.B) {
	b.ReportAllocs()
	var sink *backend.RawMouseEvent
	for b.Loop() {
		sink = translateWheel(geom.Point{X: 320, Y: 240}, -120, wheelVertical, key.ModShift)
	}
	_ = sink
}

func BenchmarkParseLParamSigned(b *testing.B) {
	b.ReportAllocs()
	nx, ny := int16(-10), int16(-25)
	lParam := uintptr(uint16(nx)) | (uintptr(uint16(ny)) << 16)
	var sx, sy int32
	for b.Loop() {
		sx, sy = parseLParamSigned(lParam)
	}
	_, _ = sx, sy
}

func BenchmarkTranslateCharSurrogate(b *testing.B) {
	b.ReportAllocs()
	var st surrogateState
	var sink key.Key
	var ok bool
	for b.Loop() {
		_, _ = translateChar(&st, 0xD83D, 0, false)
		sink, ok = translateChar(&st, 0xDE00, 0, false)
	}
	_, _ = sink, ok
}

func TestWindowStylesForOptions(t *testing.T) {
	tests := []struct {
		name      string
		opts      backend.WindowOptions
		wantStyle uint32
		wantEx    uint32
	}{
		{
			name:      "panel role uses popup + caption + toolwindow + topmost",
			opts:      backend.WindowOptions{Role: backend.WindowRolePanel, Resizable: true},
			wantStyle: wsPopup | wsCaption | wsClipSiblings | wsClipChildren,
			wantEx:    wsExToolWindow | wsExTopMost,
		},
		{
			name:      "normal always on top",
			opts:      backend.WindowOptions{Resizable: true, AlwaysOnTop: true},
			wantStyle: wsOverlapped | wsCaption | wsSysMenu | wsMinimizeBox | wsThickFrame | wsMaximizeBox | wsClipSiblings | wsClipChildren,
			wantEx:    wsExAppWindow | wsExTopMost,
		},
		{
			name:      "normal skip taskbar",
			opts:      backend.WindowOptions{Frameless: true, SkipTaskbar: true},
			wantStyle: wsPopup | wsClipSiblings | wsClipChildren,
			wantEx:    wsExToolWindow,
		},
		{
			name:      "normal skip taskbar + always on top",
			opts:      backend.WindowOptions{Frameless: true, SkipTaskbar: true, AlwaysOnTop: true},
			wantStyle: wsPopup | wsClipSiblings | wsClipChildren,
			wantEx:    wsExToolWindow | wsExTopMost,
		},
		{
			name:      "backdrop window adds WS_EX_NOREDIRECTIONBITMAP",
			opts:      backend.WindowOptions{Resizable: true, Backdrop: theme.BackdropWindow},
			wantStyle: wsOverlapped | wsCaption | wsSysMenu | wsMinimizeBox | wsThickFrame | wsMaximizeBox | wsClipSiblings | wsClipChildren,
			wantEx:    wsExAppWindow | wsExNoRedirectionBitmap,
		},
		{
			name:      "backdrop panel adds WS_CAPTION + WS_EX_NOREDIRECTIONBITMAP",
			opts:      backend.WindowOptions{Role: backend.WindowRolePanel, Backdrop: theme.BackdropPanel},
			wantStyle: wsPopup | wsCaption | wsClipSiblings | wsClipChildren,
			wantEx:    wsExToolWindow | wsExTopMost | wsExNoRedirectionBitmap,
		},
		{
			name:      "non-activating panel popup adds WS_EX_NOACTIVATE",
			opts:      backend.WindowOptions{Role: backend.WindowRolePanel, NonActivating: true},
			wantStyle: wsPopup | wsClipSiblings | wsClipChildren,
			wantEx:    wsExToolWindow | wsExTopMost | wsExNoActivate,
		},
		{
			name:      "non-activating backdrop menu popup uses DirectComposition without WS_CAPTION",
			opts:      backend.WindowOptions{Role: backend.WindowRolePanel, NonActivating: true, Backdrop: theme.BackdropPanel},
			wantStyle: wsPopup | wsClipSiblings | wsClipChildren,
			wantEx:    wsExToolWindow | wsExTopMost | wsExNoActivate | wsExNoRedirectionBitmap,
		},
		{
			name:      "tray panel (NonActivating false) has no WS_EX_NOACTIVATE",
			opts:      backend.WindowOptions{Role: backend.WindowRolePanel, NonActivating: false},
			wantStyle: wsPopup | wsCaption | wsClipSiblings | wsClipChildren,
			wantEx:    wsExToolWindow | wsExTopMost,
		},
		{
			name:      "non-activating normal window adds WS_EX_NOACTIVATE",
			opts:      backend.WindowOptions{Frameless: true, NonActivating: true},
			wantStyle: wsPopup | wsClipSiblings | wsClipChildren,
			wantEx:    wsExAppWindow | wsExNoActivate,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			st, ex := windowStylesForOptions(tc.opts)
			if st != tc.wantStyle || ex != tc.wantEx {
				t.Errorf("windowStylesForOptions(%+v) = (0x%08X, 0x%08X), want (0x%08X, 0x%08X)",
					tc.opts, st, ex, tc.wantStyle, tc.wantEx)
			}
		})
	}
}

func TestShouldHidePanelOnActivate(t *testing.T) {
	tests := []struct {
		name        string
		hideOnBlur  bool
		pinned      bool
		visible     bool
		inPopupMenu bool
		activeState uint16
		want        bool
	}{
		{"hides on WA_INACTIVE when visible unpinned", true, false, true, false, waInactive, true},
		{"stays visible on WA_ACTIVE", true, false, true, false, waActive, false},
		{"stays visible on WA_CLICKACTIVE", true, false, true, false, waClickActive, false},
		{"stays visible when pinned", true, true, true, false, waInactive, false},
		{"stays visible while popup menu active", true, false, true, true, waInactive, false},
		{"ignored when already hidden", true, false, false, false, waInactive, false},
		{"ignored when hideOnBlur is false", false, false, true, false, waInactive, false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := shouldHidePanelOnActivate(tc.hideOnBlur, tc.pinned, tc.visible, tc.inPopupMenu, tc.activeState)
			if got != tc.want {
				t.Errorf("shouldHidePanelOnActivate = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestRectToLogicalAndUnanchoredPanelPos(t *testing.T) {
	r := rectToLogical(150, 300, 750, 900, 1.5)
	wantRect := geom.Rect{
		Origin: geom.Point{X: 100, Y: 200},
		Size:   geom.Size{Width: 400, Height: 400},
	}
	if r != wantRect {
		t.Errorf("rectToLogical = %+v, want %+v", r, wantRect)
	}

	workArea := geom.Rect{Origin: geom.Point{X: 0, Y: 0}, Size: geom.Size{Width: 1920, Height: 1040}}
	pos := computeUnanchoredPanelPos(workArea, 320, 400, 8)
	if pos != (geom.Point{X: 1592, Y: 632}) {
		t.Errorf("computeUnanchoredPanelPos = %+v, want {1592 632}", pos)
	}

	clamped := computeUnanchoredPanelPos(geom.Rect{Origin: geom.Point{X: 10, Y: 20}, Size: geom.Size{Width: 200, Height: 200}}, 300, 300, -4)
	if clamped != (geom.Point{X: 10, Y: 20}) {
		t.Errorf("computeUnanchoredPanelPos clamped = %+v, want {10 20}", clamped)
	}
}

func TestAnchorRectForTaskbar(t *testing.T) {
	tests := []struct {
		name     string
		anchor   geom.Rect
		workArea geom.Rect
		panelW   float32
		panelH   float32
		gap      float32
		want     geom.Point
	}{
		{
			name:     "bottom taskbar right-aligned",
			anchor:   geom.Rect{Origin: geom.Point{X: 1620, Y: 1044}, Size: geom.Size{Width: 24, Height: 32}},
			workArea: geom.Rect{Origin: geom.Point{X: 0, Y: 0}, Size: geom.Size{Width: 1920, Height: 1040}},
			panelW:   300,
			panelH:   400,
			gap:      12,
			want:     geom.Point{X: 1608, Y: 628},
		},
		{
			name:     "bottom taskbar right edge clamped",
			anchor:   geom.Rect{Origin: geom.Point{X: 1840, Y: 1040}, Size: geom.Size{Width: 24, Height: 40}},
			workArea: geom.Rect{Origin: geom.Point{X: 0, Y: 0}, Size: geom.Size{Width: 1920, Height: 1040}},
			panelW:   300,
			panelH:   400,
			gap:      8,
			want:     geom.Point{X: 1612, Y: 632},
		},
		{
			name:     "bottom taskbar left-half pins left",
			anchor:   geom.Rect{Origin: geom.Point{X: 10, Y: 1040}, Size: geom.Size{Width: 24, Height: 40}},
			workArea: geom.Rect{Origin: geom.Point{X: 0, Y: 0}, Size: geom.Size{Width: 1920, Height: 1040}},
			panelW:   300,
			panelH:   400,
			gap:      8,
			want:     geom.Point{X: 8, Y: 632},
		},
		{
			name:     "top taskbar",
			anchor:   geom.Rect{Origin: geom.Point{X: 1800, Y: 4}, Size: geom.Size{Width: 24, Height: 32}},
			workArea: geom.Rect{Origin: geom.Point{X: 0, Y: 40}, Size: geom.Size{Width: 1920, Height: 1040}},
			panelW:   300,
			panelH:   400,
			gap:      8,
			want:     geom.Point{X: 1612, Y: 48},
		},
		{
			name:     "left taskbar bottom-aligned",
			anchor:   geom.Rect{Origin: geom.Point{X: 10, Y: 500}, Size: geom.Size{Width: 40, Height: 32}},
			workArea: geom.Rect{Origin: geom.Point{X: 60, Y: 0}, Size: geom.Size{Width: 1860, Height: 1080}},
			panelW:   300,
			panelH:   400,
			gap:      12,
			want:     geom.Point{X: 72, Y: 668},
		},
		{
			name:     "right taskbar bottom-aligned",
			anchor:   geom.Rect{Origin: geom.Point{X: 1860, Y: 720}, Size: geom.Size{Width: 60, Height: 32}},
			workArea: geom.Rect{Origin: geom.Point{X: 0, Y: 0}, Size: geom.Size{Width: 1860, Height: 1080}},
			panelW:   300,
			panelH:   400,
			gap:      12,
			want:     geom.Point{X: 1548, Y: 668},
		},
		{
			name:     "overflow flyout icon anchors cleanly to work area bottom",
			anchor:   geom.Rect{Origin: geom.Point{X: 1740, Y: 920}, Size: geom.Size{Width: 32, Height: 32}},
			workArea: geom.Rect{Origin: geom.Point{X: 0, Y: 0}, Size: geom.Size{Width: 1920, Height: 1040}},
			panelW:   300,
			panelH:   400,
			gap:      8,
			want:     geom.Point{X: 1612, Y: 632},
		},
		{
			name:     "auto-hide bottom taskbar inside full work area",
			anchor:   geom.Rect{Origin: geom.Point{X: 1700, Y: 1048}, Size: geom.Size{Width: 24, Height: 32}},
			workArea: geom.Rect{Origin: geom.Point{X: 0, Y: 0}, Size: geom.Size{Width: 1920, Height: 1080}},
			panelW:   300,
			panelH:   400,
			gap:      8,
			want:     geom.Point{X: 1612, Y: 640},
		},
		{
			name:     "secondary monitor negative origin",
			anchor:   geom.Rect{Origin: geom.Point{X: -200, Y: 1040}, Size: geom.Size{Width: 24, Height: 40}},
			workArea: geom.Rect{Origin: geom.Point{X: -1920, Y: 0}, Size: geom.Size{Width: 1920, Height: 1040}},
			panelW:   300,
			panelH:   400,
			gap:      8,
			want:     geom.Point{X: -308, Y: 632},
		},
		{
			name:     "panel larger than work area clamps to work origin",
			anchor:   geom.Rect{Origin: geom.Point{X: 500, Y: 600}, Size: geom.Size{Width: 24, Height: 40}},
			workArea: geom.Rect{Origin: geom.Point{X: 50, Y: 20}, Size: geom.Size{Width: 400, Height: 580}},
			panelW:   600,
			panelH:   700,
			gap:      -5,
			want:     geom.Point{X: 50, Y: 20},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := anchorRectForTaskbar(tc.anchor, tc.workArea, tc.panelW, tc.panelH, tc.gap)
			if got != tc.want {
				t.Errorf("anchorRectForTaskbar = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestAnchorRectWithExclusion(t *testing.T) {
	// Right-side vertical taskbar with open Windows 11 overflow flyout and icon INSIDE it:
	// panel sits overflowGap (4) left of the overflow popup and edgeMargin (12) above bottom edge.
	got := anchorRectWithExclusion(
		geom.Rect{Origin: geom.Point{X: 1800, Y: 740}, Size: geom.Size{Width: 32, Height: 32}},
		geom.Rect{Origin: geom.Point{X: 0, Y: 0}, Size: geom.Size{Width: 1860, Height: 1080}},
		geom.Rect{Origin: geom.Point{X: 1790, Y: 700}, Size: geom.Size{Width: 56, Height: 180}},
		true,
		320, 260, 4, 12,
	)
	want := geom.Point{X: 1466, Y: 808}
	if got != want {
		t.Fatalf("right taskbar overflow = %+v, want %+v", got, want)
	}

	// Open overflow flyout is IGNORED when our tray icon is pinned directly on the taskbar
	// (outside the overflow rect) so the panel stays anchored directly to the taskbar.
	gotPinnedOnBar := anchorRectWithExclusion(
		geom.Rect{Origin: geom.Point{X: 1868, Y: 880}, Size: geom.Size{Width: 32, Height: 32}},
		geom.Rect{Origin: geom.Point{X: 0, Y: 0}, Size: geom.Size{Width: 1860, Height: 1080}},
		geom.Rect{Origin: geom.Point{X: 1790, Y: 700}, Size: geom.Size{Width: 56, Height: 180}},
		true,
		320, 260, 12, 12,
	)
	wantPinnedOnBar := geom.Point{X: 1528, Y: 808}
	if gotPinnedOnBar != wantPinnedOnBar {
		t.Fatalf("right taskbar icon outside overflow = %+v, want %+v", gotPinnedOnBar, wantPinnedOnBar)
	}

	// Bottom taskbar with open overflow popup and icon INSIDE it: panel sits overflowGap (4)
	// above the overflow popup and right-aligned with edgeMargin (12) from the right screen edge.
	gotBottom := anchorRectWithExclusion(
		geom.Rect{Origin: geom.Point{X: 1720, Y: 960}, Size: geom.Size{Width: 32, Height: 32}},
		geom.Rect{Origin: geom.Point{X: 0, Y: 0}, Size: geom.Size{Width: 1920, Height: 1032}},
		geom.Rect{Origin: geom.Point{X: 1680, Y: 920}, Size: geom.Size{Width: 160, Height: 100}},
		true,
		320, 260, 4, 12,
	)
	wantBottom := geom.Point{X: 1588, Y: 656}
	if gotBottom != wantBottom {
		t.Fatalf("bottom taskbar overflow = %+v, want %+v", gotBottom, wantBottom)
	}

	// Zero barGap still preserves edgeMargin (12) on the perpendicular axis.
	gotFlush := anchorRectWithExclusion(
		geom.Rect{Origin: geom.Point{X: 1860, Y: 720}, Size: geom.Size{Width: 60, Height: 32}},
		geom.Rect{Origin: geom.Point{X: 0, Y: 0}, Size: geom.Size{Width: 1860, Height: 1080}},
		geom.Rect{}, false,
		320, 260, 0, 12,
	)
	wantFlush := geom.Point{X: 1540, Y: 808}
	if gotFlush != wantFlush {
		t.Fatalf("right taskbar flush barGap = %+v, want %+v", gotFlush, wantFlush)
	}
}

func BenchmarkAnchorRectWithExclusion(b *testing.B) {
	anchor := geom.Rect{Origin: geom.Point{X: 1800, Y: 740}, Size: geom.Size{Width: 32, Height: 32}}
	workArea := geom.Rect{Origin: geom.Point{X: 0, Y: 0}, Size: geom.Size{Width: 1860, Height: 1080}}
	exclusion := geom.Rect{Origin: geom.Point{X: 1790, Y: 700}, Size: geom.Size{Width: 56, Height: 180}}

	b.ReportAllocs()
	var sink geom.Point
	for b.Loop() {
		sink = anchorRectWithExclusion(anchor, workArea, exclusion, true, 320, 260, 4, 12)
	}
	_ = sink
}

func TestStyleForResizable(t *testing.T) {
	const base = wsOverlapped | wsCaption | wsSysMenu | wsMinimizeBox | wsClipSiblings
	tests := []struct {
		name      string
		style     uint32
		resizable bool
		want      uint32
	}{
		{"add", base, true, base | wsThickFrame | wsMaximizeBox},
		{"remove", base | wsThickFrame | wsMaximizeBox, false, base},
		{"add twice", base | wsThickFrame | wsMaximizeBox, true, base | wsThickFrame | wsMaximizeBox},
		{"remove twice", base, false, base},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := styleForResizable(tc.style, tc.resizable); got != tc.want {
				t.Errorf("styleForResizable(%#x, %v) = %#x, want %#x",
					tc.style, tc.resizable, got, tc.want)
			}
		})
	}
}

func TestFullscreenStyleRoundTrip(t *testing.T) {
	const visible = 0x10000000
	cur := wsOverlapped | wsCaption | wsSysMenu | wsMinimizeBox | wsThickFrame |
		wsMaximizeBox | wsClipSiblings | visible
	bare := styleWithoutChrome(cur)
	if bare&chromeStyleBits != 0 {
		t.Errorf("chrome bits left in %#x", bare)
	}
	if bare&visible == 0 || bare&wsClipSiblings == 0 {
		t.Errorf("non-chrome bits lost: %#x", bare)
	}
	if got := styleWithChrome(bare, cur); got != cur {
		t.Errorf("round trip = %#x, want %#x", got, cur)
	}
}

func TestClampAxis(t *testing.T) {
	tests := []struct {
		name      string
		v, lo, hi float32
		want      float32
	}{
		{"inside", 300, 100, 500, 300},
		{"below", 50, 100, 500, 100},
		{"above", 900, 100, 500, 500},
		{"no limits", 900, 0, 0, 900},
		{"only max", 900, 0, 500, 500},
		{"only min", 50, 100, 0, 100},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := clampAxis(tc.v, tc.lo, tc.hi); got != tc.want {
				t.Errorf("clampAxis(%v, %v, %v) = %v, want %v", tc.v, tc.lo, tc.hi, got, tc.want)
			}
		})
	}
}
