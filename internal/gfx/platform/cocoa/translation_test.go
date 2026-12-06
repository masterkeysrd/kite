package cocoa

import (
	"sync"
	"sync/atomic"
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/key"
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
