package cocoa

import (
	"sync"
	"sync/atomic"
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/theme"
	internalevent "github.com/masterkeysrd/kite/internal/event"
)

func TestCoordinateSpaces(t *testing.T) {
	for _, tc := range []struct {
		name             string
		y, height, scale float64
		logical          float32
		pixels           float64
	}{
		{"top edge", 100, 100, 1, 0, 0},
		{"bottom edge on Retina", 0, 100, 2, 100, 200},
		{"fractional point", 75.5, 100, 2, 24.5, 49},
		{"outside view", 105, 100, 2, -5, -10},
	} {
		t.Run(tc.name, func(t *testing.T) {
			logical := FlipY(tc.y, tc.height)
			if logical != tc.logical {
				t.Errorf("logical y = %v, want %v", logical, tc.logical)
			}
			if px := backingPixels(float64(logical), tc.scale); px != tc.pixels {
				t.Errorf("backing y = %v, want %v", px, tc.pixels)
			}
		})
	}
}

func TestScrollDelta(t *testing.T) {
	for _, tc := range []struct {
		name    string
		delta   float64
		precise bool
		want    float32
	}{
		{"trackpad", -0.5, true, -0.5},
		{"wheel", 2, false, 32},
		{"reverse wheel", -1, false, -16},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := scrollDelta(tc.delta, tc.precise); got != tc.want {
				t.Errorf("delta = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestAppearance(t *testing.T) {
	for _, tc := range []struct {
		name string
		want event.ColorScheme
	}{
		{"NSAppearanceNameDarkAqua", event.ColorSchemeDark},
		{"NSAppearanceNameAqua", event.ColorSchemeLight},
		{"NSAppearanceNameAccessibilityHighContrastDarkAqua", event.ColorSchemeDark},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := appearance(tc.name); got != tc.want {
				t.Errorf("scheme = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestBackdropMaterial(t *testing.T) {
	for _, tc := range []struct {
		name     string
		backdrop theme.Backdrop
		wantMat  int
		wantOK   bool
	}{
		{"none", theme.BackdropNone, 0, false},
		{"panel", theme.BackdropPanel, 6, true},
		{"window", theme.BackdropWindow, 21, true},
		{"sidebar", theme.BackdropSidebar, 7, true},
		{"unknown", theme.Backdrop(99), 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mat, ok := backdropMaterial(tc.backdrop)
			if mat != tc.wantMat || ok != tc.wantOK {
				t.Errorf("backdropMaterial(%v) = (%d, %v), want (%d, %v)", tc.backdrop, mat, ok, tc.wantMat, tc.wantOK)
			}
		})
	}
}

func TestAppearanceNameForPreference(t *testing.T) {
	for _, tc := range []struct {
		name string
		pref theme.Preference
		want string
	}{
		{"system", theme.PreferenceSystem, ""},
		{"light", theme.PreferenceLight, "NSAppearanceNameAqua"},
		{"dark", theme.PreferenceDark, "NSAppearanceNameDarkAqua"},
		{"unknown", theme.Preference(99), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := appearanceNameForPreference(tc.pref); got != tc.want {
				t.Errorf("appearanceNameForPreference(%v) = %q, want %q", tc.pref, got, tc.want)
			}
		})
	}
}

func TestKeyTranslation(t *testing.T) {
	for _, tc := range []struct {
		name        string
		code        uint16
		chars, base string
		flags       uint64
		want        key.Key
	}{
		{"left", 0x7b, "", "", 0, key.Key{Code: key.KeyLeft}},
		{"right", 0x7c, "", "", 0, key.Key{Code: key.KeyRight}},
		{"down", 0x7d, "", "", 0, key.Key{Code: key.KeyDown}},
		{"up", 0x7e, "", "", 0, key.Key{Code: key.KeyUp}},
		{"return", 0x24, "\r", "", 0, key.Key{Code: key.KeyEnter}},
		{"tab", 0x30, "\t", "", 0, key.Key{Code: key.KeyTab}},
		{"backspace", 0x33, "", "", 0, key.Key{Code: key.KeyBackspace}},
		{"forward delete", 0x75, "", "", 0, key.Key{Code: key.KeyDelete}},
		{"space", 0x31, " ", " ", 0, key.Key{Code: key.KeySpace, Text: " "}},
		{"F12", 0x6f, "", "", 0, key.Key{Code: key.KeyF12}},
		{"shifted letter", 0, "A", "A", shiftFlag, key.Key{Code: 'a', Text: "A", Mod: key.ModShift}},
		{"UTF-8", 0, "界", "", 0, key.Key{Code: '界', Text: "界"}},
		{"copy", 8, "c", "c", commandFlag, key.Key{Code: 'c', Mod: key.ModSuper}},
		{"cut", 7, "x", "x", commandFlag, key.Key{Code: 'x', Mod: key.ModSuper}},
		{"paste", 9, "v", "v", commandFlag, key.Key{Code: 'v', Mod: key.ModSuper}},
		{
			name:  "select all",
			chars: "a",
			base:  "a",
			flags: commandFlag,
			want:  key.Key{Code: 'a', Mod: key.ModCtrl | key.ModSuper},
		},
		{
			name:  "control and option",
			code:  8,
			chars: "\x03",
			base:  "c",
			flags: controlFlag | optionFlag,
			want:  key.Key{Code: 'c', Mod: key.ModCtrl | key.ModAlt},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := translateKey(tc.code, tc.chars, tc.base, tc.flags); got != tc.want {
				t.Errorf("translated key = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestWakeCoalescesConcurrentRequests(t *testing.T) {
	var batch wakeBatch
	for range 3 {
		if !batch.beginSleep() {
			t.Fatal("expected idle batch to enter sleep")
		}
		var workers sync.WaitGroup
		var posts atomic.Int32
		for range 100 {
			workers.Go(func() {
				if batch.request() {
					posts.Add(1)
				}
			})
		}
		workers.Wait()
		batch.endSleep()
		if n := posts.Load(); n != 1 {
			t.Fatalf("posted %d events for one batch, want 1", n)
		}
		batch.consume()
	}
}

func TestWakeSkipsPostWhileAwake(t *testing.T) {
	var batch wakeBatch
	if batch.request() {
		t.Fatal("expected no synthetic post while main loop is awake")
	}
	if batch.beginSleep() {
		t.Fatal("expected beginSleep to decline sleeping while wake is pending")
	}
	batch.consume()
	if !batch.beginSleep() {
		t.Fatal("expected beginSleep to sleep once pending wake is consumed")
	}
	if !batch.request() {
		t.Fatal("expected synthetic post while sleeping")
	}
	batch.endSleep()
}

func TestIMERectToAppKitView(t *testing.T) {
	for _, tc := range []struct {
		name         string
		rect         geom.Rect
		viewHeight   float64
		wantX, wantY float64
		wantW, wantH float64
	}{
		{
			name:       "top of view",
			rect:       geom.Rect{Origin: geom.Point{X: 12, Y: 0}, Size: geom.Size{Width: 2, Height: 18}},
			viewHeight: 600,
			wantX:      12, wantY: 582, wantW: 2, wantH: 18,
		},
		{
			name:       "mid view",
			rect:       geom.Rect{Origin: geom.Point{X: 120.5, Y: 40}, Size: geom.Size{Width: 1.5, Height: 20}},
			viewHeight: 400,
			wantX:      120.5, wantY: 340, wantW: 1.5, wantH: 20,
		},
		{
			name:       "zero size clamped to 1x1",
			rect:       geom.Rect{Origin: geom.Point{X: 5, Y: 10}, Size: geom.Size{Width: 0, Height: 0}},
			viewHeight: 100,
			wantX:      5, wantY: 89, wantW: 1, wantH: 1,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x, y, w, h := imeRectToAppKitView(tc.rect, tc.viewHeight)
			if x != tc.wantX || y != tc.wantY || w != tc.wantW || h != tc.wantH {
				t.Errorf("imeRectToAppKitView(%+v, %v) = (%v, %v, %v, %v), want (%v, %v, %v, %v)",
					tc.rect, tc.viewHeight, x, y, w, h, tc.wantX, tc.wantY, tc.wantW, tc.wantH)
			}
		})
	}
}

func TestShouldInterpretKeyEvent(t *testing.T) {
	for _, tc := range []struct {
		name      string
		code      uint16
		flags     uint64
		hasMarked bool
		want      bool
	}{
		{"plain letter", 0x00, 0, false, true},
		{"option dead key", 0x0e, optionFlag, false, true},
		{"cmd+c bypasses IME", 0x08, commandFlag, false, false},
		{"cmd+v bypasses IME while composing", 0x09, commandFlag, true, false},
		{"ctrl+a bypasses IME", 0x00, controlFlag, false, false},
		{"arrow left without marked text bypasses IME", 0x7b, 0, false, false},
		{"enter without marked text bypasses IME", 0x24, 0, false, false},
		{"backspace without marked text bypasses IME", 0x33, 0, false, false},
		{"escape without marked text bypasses IME", 0x35, 0, false, false},
		{"tab without marked text bypasses IME", 0x30, 0, false, false},
		{"arrow down during composition goes to IME", 0x7d, 0, true, true},
		{"enter during composition goes to IME", 0x24, 0, true, true},
		{"escape during composition goes to IME", 0x35, 0, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := shouldInterpretKeyEvent(tc.code, tc.flags, tc.hasMarked); got != tc.want {
				t.Errorf("shouldInterpretKeyEvent(0x%x, 0x%x, %v) = %v, want %v",
					tc.code, tc.flags, tc.hasMarked, got, tc.want)
			}
		})
	}
}

func TestClassifyInsertedText(t *testing.T) {
	if got := classifyInsertedText("", false, true, 0, false); got != nil {
		t.Fatalf("empty text = %#v, want nil", got)
	}
	if got := classifyInsertedText("a", false, true, 0, false); got == nil {
		t.Fatal("expected RawKey for single char")
	} else if rk, ok := got.(*internalevent.RawKey); !ok || rk.Key.Code != 'a' || rk.Key.Text != "a" {
		t.Fatalf("single char = %#v, want RawKey{Code:'a', Text:\"a\"}", got)
	}
	if got := classifyInsertedText("é", true, true, 0, false); got == nil {
		t.Fatal("expected RawPaste for committed dead-key")
	} else if rp, ok := got.(*internalevent.RawPaste); !ok || rp.Text != "é" {
		t.Fatalf("dead-key commit = %#v, want RawPaste{\"é\"}", got)
	}
	if got := classifyInsertedText("日本", false, true, 0, false); got == nil {
		t.Fatal("expected RawPaste for multi-rune text")
	} else if rp, ok := got.(*internalevent.RawPaste); !ok || rp.Text != "日本" {
		t.Fatalf("multi-rune = %#v, want RawPaste{\"日本\"}", got)
	}
	if got := classifyInsertedText("😀", false, false, 0, false); got == nil {
		t.Fatal("expected RawPaste for out-of-band emoji picker")
	} else if rp, ok := got.(*internalevent.RawPaste); !ok || rp.Text != "😀" {
		t.Fatalf("out-of-band = %#v, want RawPaste{\"😀\"}", got)
	}
}
