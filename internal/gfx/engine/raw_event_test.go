package engine

import (
	"reflect"
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/gfx/backend"
	input "github.com/masterkeysrd/kite/internal/event"
	"github.com/masterkeysrd/kite/internal/gpu/gputest"
)

func TestConvertRawInput(t *testing.T) {
	tests := []struct {
		name string
		in   backend.RawEvent
		want input.RawInput
	}{
		{
			name: "mouse",
			in: &backend.RawMouseEvent{
				X: 1, Y: 2, DeltaX: 3, DeltaY: 4,
				Button: event.ButtonRight, Up: true, Move: true,
				Mod: event.ModShift,
			},
			want: &input.RawMouse{
				X: 1, Y: 2, DeltaX: 3, DeltaY: 4,
				Button: event.ButtonRight, Up: true, Move: true,
				Mod: event.ModShift,
			},
		},
		{
			name: "key",
			in:   &backend.RawKeyEvent{Key: key.Key{Code: key.KeyEnter, Text: "\n"}, Up: true},
			want: &input.RawKey{Key: key.Key{Code: key.KeyEnter, Text: "\n"}, Up: true},
		},
		{
			name: "paste",
			in:   &backend.RawPasteEvent{Text: "日本"},
			want: &input.RawPaste{Text: "日本"},
		},
		{
			name: "focus in",
			in:   &backend.RawFocusInEvent{},
			want: &input.RawFocusIn{},
		},
		{
			name: "focus out",
			in:   &backend.RawFocusOutEvent{},
			want: &input.RawFocusOut{},
		},
		{
			name: "resize",
			in:   &backend.RawResizeEvent{Width: 640, Height: 480},
			want: &input.RawResize{Width: 640, Height: 480},
		},
		{
			name: "color scheme",
			in:   &backend.RawColorSchemeEvent{Scheme: event.ColorSchemeDark},
			want: &input.RawColorScheme{Scheme: event.ColorSchemeDark},
		},
		{
			name: "theme",
			in: &backend.RawThemeEvent{Theme: theme.Theme{
				SystemScheme: theme.SchemeDark, ReducedMotion: true,
			}},
			want: &input.RawTheme{Theme: theme.Theme{
				SystemScheme: theme.SchemeDark, ReducedMotion: true,
			}},
		},
		{
			name: "backdrop active",
			in:   &backend.RawBackdropActiveEvent{Active: true},
			want: &input.RawBackdropActive{Active: true},
		},
		{
			name: "clipboard",
			in:   &backend.RawClipboardEvent{Content: "copied"},
			want: &input.RawClipboard{Content: "copied"},
		},
		{name: "nil", in: nil, want: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := convertRawInput(tt.in)
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("convertRawInput(%#v) = %#v, want %#v", tt.in, got, tt.want)
			}
		})
	}
}

func TestHandleBackendInputResize(t *testing.T) {
	rec := new(gputest.Recorder)
	e := New(Options{Width: 300, Height: 150, ScaleFactor: 1})
	e.Bind(rec, rec)
	t.Cleanup(e.Close)

	e.HandleBackendInput(&backend.RawResizeEvent{Width: 320, Height: 200})
	e.HandleBackendInput(nil)

	if w, h := e.options.Width, e.options.Height; w != 320 || h != 200 {
		t.Fatalf("size = %vx%v, want 320x200", w, h)
	}
}

func BenchmarkConvertRawInput(b *testing.B) {
	benchmarks := []struct {
		name string
		in   backend.RawEvent
	}{
		{"mouse", &backend.RawMouseEvent{X: 10, Y: 20, Button: event.ButtonLeft}},
		{"key", &backend.RawKeyEvent{Key: key.Key{Code: 'a', Text: "a"}}},
		{"paste", &backend.RawPasteEvent{Text: "text"}},
	}
	for _, bm := range benchmarks {
		b.Run(bm.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				convertRawInput(bm.in)
			}
		})
	}
}

func BenchmarkHandleInput(b *testing.B) {
	rec := new(gputest.Recorder)
	e := New(Options{Width: 300, Height: 150, ScaleFactor: 1})
	e.Bind(rec, rec)
	b.Cleanup(e.Close)
	move := &backend.RawMouseEvent{X: 10, Y: 20, Move: true}

	b.Run("engine", func(b *testing.B) {
		in := &input.RawMouse{X: 10, Y: 20, Move: true}
		b.ReportAllocs()
		for b.Loop() {
			e.HandleInput(in)
		}
	})
	b.Run("backend", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			e.HandleBackendInput(move)
		}
	})
}
