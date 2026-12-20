package runtime

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/core/blob"
	"github.com/masterkeysrd/kite/core/datatransfer"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/mouse"
	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/element"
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
				Button: mouse.ButtonRight, Action: mouse.ActionWheel,
				Mod: key.ModShift,
			},
			want: &input.RawMouse{
				X: 1, Y: 2, DeltaX: 3, DeltaY: 4,
				Button: mouse.ButtonRight, Action: mouse.ActionWheel,
				Mod: key.ModShift,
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
			in:   &backend.RawFocusEvent{Focused: true},
			want: &input.RawFocus{Focused: true},
		},
		{
			name: "focus out",
			in:   &backend.RawFocusEvent{Focused: false},
			want: &input.RawFocus{Focused: false},
		},
		{
			name: "visibility",
			in:   &backend.RawVisibilityEvent{Visible: true},
			want: &input.RawVisibility{Visible: true},
		},
		{
			name: "occlusion",
			in:   &backend.RawOcclusionEvent{Occluded: true},
			want: &input.RawOcclusion{Occluded: true},
		},
		{
			name: "window state",
			in:   &backend.RawWindowStateEvent{State: backend.DisplayStateMinimized},
			want: &input.RawWindowState{State: input.DisplayMinimized},
		},
		{
			name: "resize",
			in:   &backend.RawResizeEvent{Width: 640, Height: 480},
			want: &input.RawResize{Width: 640, Height: 480},
		},
		{
			name: "color scheme",
			in:   &backend.RawThemeEvent{Theme: theme.Theme{Scheme: theme.SchemeDark}},
			want: &input.RawTheme{Theme: theme.Theme{Scheme: theme.SchemeDark}},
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
			in:   &backend.RawPasteEvent{Text: "copied"},
			want: &input.RawPaste{Text: "copied"},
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
	e.Bind(rec)
	t.Cleanup(e.Close)

	e.HandleBackendInput(&backend.RawResizeEvent{Width: 320, Height: 200})
	e.HandleBackendInput(nil)

	if w, h := e.options.Width, e.options.Height; w != 320 || h != 200 {
		t.Fatalf("size = %vx%v, want 320x200", w, h)
	}
}

func TestLoopResizeFacts(t *testing.T) {
	for _, tc := range []struct {
		name         string
		width, scale float32
		want         int
	}{
		{"size", 320, 1, 1},
		{"scale only", 300, 2, 1},
		{"back to initial", 300, 1, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := New(Options{Width: 300, Height: 150, ScaleFactor: 1})
			t.Cleanup(e.Close)
			count := 0
			e.AddEventListener(event.EventResize, func(ev event.Event) {
				count++
				r, ok := ev.(*event.ResizeEvent)
				if !ok || r.Width != tc.width || r.Height != 150 || e.ScaleFactor() != tc.scale {
					t.Errorf("resize = %+v, scale %v", ev, e.ScaleFactor())
				}
			})
			loop := Loop(e)
			loop.Post(&backend.RawResizeEvent{Width: 400, Height: 200, Scale: 1})
			loop.Post(&backend.RawResizeEvent{Width: tc.width, Height: 150, Scale: tc.scale})
			if err := loop.Frame(nil); err != nil {
				t.Fatal(err)
			}
			if count != tc.want {
				t.Errorf("got %d resize events, want %d", count, tc.want)
			}
		})
	}
}

func TestDispatchWindowCapsSnapshot(t *testing.T) {
	e := New(Options{Width: 300, Height: 150, ScaleFactor: 1})
	t.Cleanup(e.Close)
	for _, caps := range []backend.Caps{
		backend.CapBackdrop | backend.CapDisplay, backend.CapAppMenu, 0,
	} {
		update := DispatchWindow(e, &backend.RawCapsChangeEvent{Caps: caps})
		if !update.CapsChanged || e.Caps() != caps {
			t.Errorf("caps %v changed=%v, want %v", e.Caps(), update.CapsChanged, caps)
		}
	}
}

func TestDispatchWindowFocusChange(t *testing.T) {
	in, out := &backend.RawFocusEvent{Focused: true}, &backend.RawFocusEvent{Focused: false}
	e := New(Options{Width: 300, Height: 150, ScaleFactor: 1})
	t.Cleanup(e.Close)
	if !e.Document().HasFocus() {
		t.Fatal("standalone window should start focused")
	}
	DispatchWindow(e, in)
	for i, step := range []struct {
		raw  backend.RawEvent
		want FocusChange
	}{
		{out, FocusLost},
		{out, FocusUnchanged},
		{in, FocusGained},
		{in, FocusUnchanged},
	} {
		if got := DispatchWindow(e, step.raw).Focus; got != step.want {
			t.Errorf("step %d: Focus = %d, want %d", i, got, step.want)
		}
	}
}

func TestRawDropEventDeliversFiles(t *testing.T) {
	e := New(Options{Width: 300, Height: 150, ScaleFactor: 1})
	e.Bind(new(gputest.Recorder))
	t.Cleanup(e.Close)
	e.Mount(element.Box(element.Span("drop zone")))
	e.StepFrame()

	diskPath := filepath.Join(t.TempDir(), "disk.txt")
	if err := os.WriteFile(diskPath, []byte("on disk"), 0o600); err != nil {
		t.Fatal(err)
	}

	var (
		seen  []event.EventType
		files []*blob.File
		trans *datatransfer.DataTransfer
	)
	doc := e.Document()
	doc.AddEventListener(event.EventDragOver, func(ev event.Event) {
		seen = append(seen, ev.Type())
		ev.PreventDefault()
	})
	doc.AddEventListener(event.EventDrop, func(ev event.Event) {
		seen = append(seen, ev.Type())
		drag := ev.(*event.DragEvent)
		trans = drag.DataTransfer()
		files = trans.Files()
		ev.PreventDefault()
	})

	at := geom.Point{X: 5, Y: 5}
	e.HandleBackendInput(&backend.RawDropEvent{Phase: backend.DropEnter, Position: at})
	e.HandleBackendInput(&backend.RawDropEvent{Phase: backend.DropOver, Position: at})
	e.HandleBackendInput(&backend.RawDropEvent{
		Phase:    backend.DropPerform,
		Position: at,
		Files: []backend.DroppedFile{
			{Path: diskPath, Type: "text/plain"},
			{Name: "mem.png", Type: "image/png", Data: []byte("png")},
			{Path: filepath.Join(t.TempDir(), "missing.txt")},
			{Path: t.TempDir()},
		},
	})

	if !slices.Contains(seen, event.EventDrop) {
		t.Fatalf("events = %v, want a drop", seen)
	}
	if len(files) != 2 {
		t.Fatalf("got %d files, want 2 (missing and directory skipped)", len(files))
	}
	for i, want := range []struct{ name, typ, data string }{
		{"disk.txt", "text/plain", "on disk"},
		{"mem.png", "image/png", "png"},
	} {
		got, err := files[i].Bytes()
		if err != nil {
			t.Fatal(err)
		}
		if files[i].Name() != want.name || files[i].Type() != want.typ ||
			string(got) != want.data {
			t.Errorf("file %d = %q %q %q, want %+v",
				i, files[i].Name(), files[i].Type(), got, want)
		}
	}
	if left := trans.Files(); len(left) != 0 {
		t.Errorf("Files() after drop = %d, want none (store disabled)", len(left))
	}
}

func TestRawDropEventLeaveCancels(t *testing.T) {
	e := New(Options{Width: 300, Height: 150, ScaleFactor: 1})
	e.Bind(new(gputest.Recorder))
	t.Cleanup(e.Close)
	e.Mount(element.Box(element.Span("drop zone")))
	e.StepFrame()

	var seen []event.EventType
	doc := e.Document()
	for _, typ := range []event.EventType{
		event.EventDragEnter, event.EventDragLeave, event.EventDrop,
	} {
		doc.AddEventListener(typ, func(ev event.Event) { seen = append(seen, ev.Type()) })
	}

	at := geom.Point{X: 5, Y: 5}
	e.HandleBackendInput(&backend.RawDropEvent{Phase: backend.DropEnter, Position: at})
	e.HandleBackendInput(&backend.RawDropEvent{Phase: backend.DropLeave})

	if slices.Contains(seen, event.EventDrop) {
		t.Errorf("events = %v, a left drag must not drop", seen)
	}
	if !slices.Contains(seen, event.EventDragLeave) {
		t.Errorf("events = %v, want a dragleave", seen)
	}
}

func TestRepeatedWindowFactsDoNotAllocate(t *testing.T) {
	for _, tc := range []struct {
		name string
		raw  backend.RawEvent
	}{
		{"focus", &backend.RawFocusEvent{Focused: true}},
		{"visibility", &backend.RawVisibilityEvent{Visible: true}},
		{"occlusion", &backend.RawOcclusionEvent{Occluded: true}},
		{"state", &backend.RawWindowStateEvent{State: backend.DisplayStateNormal}},
		{"theme", &backend.RawThemeEvent{}},
		{"backdrop", &backend.RawBackdropActiveEvent{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := New(Options{Width: 300, Height: 150, ScaleFactor: 1})
			t.Cleanup(e.Close)
			DispatchWindow(e, tc.raw)
			allocs := testing.AllocsPerRun(100, func() { DispatchWindow(e, tc.raw) })
			if allocs != 0 {
				t.Errorf("got %v allocations per duplicate, want zero", allocs)
			}
		})
	}
}

func BenchmarkConvertRawInput(b *testing.B) {
	benchmarks := []struct {
		name string
		in   backend.RawEvent
	}{
		{"mouse", &backend.RawMouseEvent{X: 10, Y: 20, Button: mouse.ButtonLeft}},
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
	e.Bind(rec)
	b.Cleanup(e.Close)
	move := &backend.RawMouseEvent{X: 10, Y: 20, Action: mouse.ActionMove}

	b.Run("engine", func(b *testing.B) {
		in := &input.RawMouse{X: 10, Y: 20, Action: mouse.ActionMove}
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
