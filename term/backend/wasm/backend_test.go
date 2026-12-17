package wasm

import (
	"image/color"
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/term/backend"
	"github.com/masterkeysrd/kite/term/style"
)

func TestSurface(t *testing.T) {
	s := NewSurface(geom.CellSize{Width: 4, Height: 2})
	clip := s.Clip(geom.CellRect{Origin: geom.CellPoint{X: 1}, Size: geom.CellSize{Width: 5, Height: 1}})
	nested := clip.Clip(geom.CellRect{Size: geom.CellSize{Width: 3, Height: 2}})
	if want := (geom.CellSize{Width: 2, Height: 1}); nested.Size() != want {
		t.Fatalf("intersection size = %v, want %v", nested.Size(), want)
	}

	marker := backend.Cell{Content: "x", Width: 1}
	s.Set(0, 0, marker)
	nested.Set(0, 0, backend.Cell{})
	nested.SetCell(2, 0, backend.Cell{Content: "界", Width: 2})
	if got := s.CellAt(2, 0).Width; got != 1 {
		t.Errorf("clipped wide cell has width %d, want 1", got)
	}
	if got := nested.At(0, 0); got != (backend.Cell{}) {
		t.Errorf("read outside clip returned %v", got)
	}

	nested.Clear()
	if got := s.At(0, 0); got != marker {
		t.Errorf("clip modified neighboring cell: %v", got)
	}
	if got := s.At(2, 0); got != (backend.Cell{}) {
		t.Errorf("clipped clear left %v", got)
	}

	size := geom.CellSize{Width: 1, Height: 3}
	s.Resize(size)
	if s.Size() != size {
		t.Fatalf("resized grid = %v, want %v", s.Size(), size)
	}
	if got := s.At(0, 0); got != (backend.Cell{}) {
		t.Errorf("resized grid retained %v", got)
	}
}

func TestDirtyGlyphs(t *testing.T) {
	size := geom.CellSize{Width: 4, Height: 1}
	frame, previous := NewSurface(size), NewSurface(size)
	wide := backend.Cell{Content: "界", Width: 2}
	frame.Set(1, 0, wide)
	previous.Set(1, 0, wide)

	check := func(damage []geom.CellPoint, want ...int) {
		t.Helper()
		var got []int
		frame.Diff(previous, damage, func(x, y int, c backend.Cell) {
			got = append(got, x)
		})

		if !slices.Equal(got, want) {
			t.Fatalf("dirty glyph origins = %v, want %v", got, want)
		}
	}

	check(nil)
	check([]geom.CellPoint{{X: 2}, {X: 3}}, 1, 3)
	frame.Clear()
	check(nil, 1, 2)
	previous = nil
	check(nil, 0, 1, 2, 3)
}

func TestTranslateKeyEvent(t *testing.T) {
	cases := []struct {
		name string
		mod  key.Mod
		code rune
		text string
	}{
		{"Enter", 0, key.KeyEnter, ""}, {"ArrowLeft", 0, key.KeyLeft, ""},
		{"Tab", key.ModShift, key.KeyTab, ""}, {"F12", 0, key.KeyF12, ""},
		{"c", key.ModCtrl, 'c', ""}, {"x", key.ModAlt, 'x', ""}, {"r", key.ModMeta, 'r', ""},
		{"A", key.ModShift, 'a', "A"}, {"界", 0, '界', "界"}, {" ", 0, key.KeySpace, " "},
		{"Shift", 0, 0, ""}, {"Control", 0, 0, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := TranslateKeyEvent(DOMKeyInput{Key: tc.name, Mod: tc.mod})
			if ok != (tc.code != 0) {
				t.Fatalf("translated = %v, expected code %U", ok, tc.code)
			}
			if !ok {
				return
			}

			want := key.Key{Code: tc.code, Text: tc.text, Mod: tc.mod}
			if got.Key != want {
				t.Errorf("key = %+v, want %+v", got.Key, want)
			}
		})
	}
}

func TestPixelToCell(t *testing.T) {
	m := CellMetrics{PaddingX: 2, PaddingY: 3, CellWidth: 7.5, CellHeight: 12, Cols: 2, Rows: 2}
	for _, tc := range []struct {
		x, y     float64
		col, row int
		inside   bool
	}{
		{1.99, 3, 0, 0, false}, {2, 3, 0, 0, true}, {9.5, 15, 1, 1, true},
		{17, 15, 1, 1, false}, {2, 27, 0, 1, false},
	} {
		col, row, inside := m.PixelToCell(tc.x, tc.y)
		if got, want := (geom.CellPoint{X: col, Y: row}), (geom.CellPoint{X: tc.col, Y: tc.row}); got != want {
			t.Errorf("point (%g,%g) hit %v, want %v", tc.x, tc.y, got, want)
		}
		if inside != tc.inside {
			t.Errorf("point (%g,%g) inside = %v, want %v", tc.x, tc.y, inside, tc.inside)
		}
	}
}

func TestMouseModes(t *testing.T) {
	m := CellMetrics{CellWidth: 8, CellHeight: 16, Cols: 2, Rows: 1}
	for _, mode := range []backend.MouseSupport{backend.MouseSupportNone, backend.MouseSupportClick, backend.MouseSupportDrag, backend.MouseSupportTrack} {
		for _, tc := range []struct {
			name            string
			button, buttons int
			minimum         backend.MouseSupport
			want            event.MouseButton
			action          event.MouseAction
		}{
			{"mousedown", 0, 1, backend.MouseSupportClick, event.ButtonLeft, event.MouseDown},
			{"mousedown", 1, 4, backend.MouseSupportClick, event.ButtonMiddle, event.MouseDown},
			{"mouseup", 2, 0, backend.MouseSupportClick, event.ButtonRight, event.MouseUp},
			{"mousemove", 0, 2, backend.MouseSupportDrag, event.ButtonRight, event.MouseMove},
			{"mousemove", 0, 0, backend.MouseSupportTrack, event.ButtonNone, event.MouseMove},
		} {
			in := DOMMouseInput{Type: tc.name, X: 8, Button: tc.button, Buttons: tc.buttons, Mod: key.ModShift}
			got, ok := TranslateMouseEvent(in, m, mode)
			if ok != (mode >= tc.minimum) {
				t.Fatalf("%+v in mode %d: accepted = %v", in, mode, ok)
			}
			if !ok {
				continue
			}

			want := backend.RawMouseEvent{
				X: 1, Button: tc.want, Action: tc.action, Mod: key.ModShift,
			}
			if *got != want {
				t.Errorf("mouse event = %+v, want %+v", got, want)
			}
		}

		wheel, ok := TranslateWheelEvent(DOMWheelInput{X: 8, DeltaX: 0.1, DeltaY: -120}, m, mode)
		if ok != (mode != backend.MouseSupportNone) {
			t.Fatalf("wheel in mode %d: accepted = %v", mode, ok)
		}
		if ok {
			want := backend.RawMouseEvent{X: 1, Action: event.MouseWheel, DeltaX: 1, DeltaY: -1}
			if *wheel != want {
				t.Errorf("wheel event = %+v, want %+v", wheel, want)
			}
		}
	}
}

func TestMouseUpOutsideGridStillEmitsRelease(t *testing.T) {
	m := CellMetrics{PaddingX: 10, PaddingY: 10, CellWidth: 8, CellHeight: 16, Cols: 2, Rows: 1}
	got, ok := TranslateMouseEvent(DOMMouseInput{
		Type:   "mouseup",
		X:      2,
		Y:      2,
		Button: 0,
	}, m, backend.MouseSupportTrack)
	if !ok {
		t.Fatal("expected mouseup outside cell grid to still emit a release event")
	}
	want := backend.RawMouseEvent{X: -1, Y: -1, Button: event.ButtonLeft, Action: event.MouseUp}
	if *got != want {
		t.Fatalf("mouseup event = %+v, want %+v", *got, want)
	}
}

func TestBoxDrawingSegments(t *testing.T) {
	for _, tc := range []struct {
		glyph rune
		want  border
	}{
		{'─', border{east | west, single}}, {'╔', border{south | east, double}},
		{'╯', border{west | north, rounded}}, {'┼', border{north | south | east | west, single}},
		{'┏', border{east | south, heavy}},
	} {
		got, ok := boxDrawingSegments(tc.glyph)
		if !ok {
			t.Fatalf("missing box glyph %q", tc.glyph)
		}
		if got != tc.want {
			t.Errorf("border %q = %+v, want %+v", tc.glyph, got, tc.want)
		}
	}
}

func TestFormatColor(t *testing.T) {
	for _, tc := range []struct {
		input color.Color
		want  string
	}{
		{nil, "fallback"},
		{style.TerminalDefault, "fallback"},
		{color.RGBA{R: 12, G: 34, B: 56, A: 255}, "#0c2238"},
		{color.RGBA{R: 128, A: 128}, "rgba(255,0,0,0.5019607843137255)"},
		// Non-canonical caller-supplied color.RGBA with R > A must clamp cleanly without uint8 overflow.
		{color.RGBA{R: 255, A: 128}, "rgba(255,0,0,0.5019607843137255)"},
		{color.NRGBA{G: 128, A: 128}, "rgba(0,128,0,0.5019607843137255)"},
		{style.RGBA(255, 0, 0, 128), "rgba(255,0,0,0.5019607843137255)"},
	} {
		got := formatColor(tc.input, "fallback")
		if got != tc.want {
			t.Errorf("formatColor(%v) = %q, want %q", tc.input, got, tc.want)
		}
	}

	if sameColor(style.TerminalDefault, color.Transparent) {
		t.Error("sameColor(TerminalDefault, Transparent) = true, want false")
	}
	if !sameColor(style.RGBA(255, 0, 0, 128), color.RGBA{R: 255, A: 128}) {
		t.Error("sameColor(style.RGBA(255,0,0,128), clamped color.RGBA{255,0,0,128}) = false, want true")
	}
	if got := resolveCellColor(style.TerminalDefault, colorDefaultFG); got.slot != colorDefaultFG {
		t.Errorf("resolveCellColor(TerminalDefault) slot = %v, want colorDefaultFG", got.slot)
	}
}

func TestRowBatcher_VisualEquivalenceAndCallReduction(t *testing.T) {
	frame := buildDashboardSurface(geom.CellSize{Width: 80, Height: 24}, 0)
	// Add edge cases: wide glyph, non-ASCII symbol, reverse-video, underline, concealed, translucent bg.
	frame.SetCell(4, 4, backend.Cell{Content: "★", Width: 1, Fg: color.RGBA{R: 251, G: 191, B: 36, A: 255}, Bg: color.RGBA{R: 17, G: 26, B: 46, A: 255}})
	frame.SetCell(6, 4, backend.Cell{Content: "漢", Width: 2, Fg: color.RGBA{R: 255, G: 255, B: 255, A: 255}, Bg: color.RGBA{R: 17, G: 26, B: 46, A: 255}})
	frame.SetCell(10, 4, backend.Cell{Content: "R", Width: 1, Fg: color.RGBA{R: 226, G: 232, B: 240, A: 255}, Bg: color.RGBA{R: 17, G: 26, B: 46, A: 255}, Style: backend.CellReverse})
	frame.SetCell(11, 4, backend.Cell{Content: "E", Width: 1, Fg: color.RGBA{R: 226, G: 232, B: 240, A: 255}, Bg: color.RGBA{R: 17, G: 26, B: 46, A: 255}, Style: backend.CellReverse})
	frame.SetCell(13, 4, backend.Cell{Content: " ", Width: 1, Fg: color.RGBA{R: 56, G: 189, B: 248, A: 255}, Bg: color.RGBA{R: 17, G: 26, B: 46, A: 255}, Style: backend.CellUnderline})
	frame.SetCell(14, 4, backend.Cell{Content: " ", Width: 1, Fg: color.RGBA{R: 56, G: 189, B: 248, A: 255}, Bg: color.RGBA{R: 17, G: 26, B: 46, A: 255}, Style: backend.CellUnderline})
	frame.SetCell(16, 4, backend.Cell{Content: "X", Width: 1, Fg: color.RGBA{R: 255, G: 0, B: 0, A: 255}, Bg: color.RGBA{R: 17, G: 26, B: 46, A: 255}, Style: backend.CellConceal})

	type paintedCell struct {
		bg    string
		fg    string
		text  string
		style backend.CellStyle
		bord  border
		isB   bool
	}

	const (
		defFG = "#e2e8f0"
		defBG = "#0b1120"
	)

	size := frame.Size()
	ref := make([]paintedCell, size.Width*size.Height)
	frame.Diff(nil, nil, func(x, y int, c backend.Cell) {
		fg := formatColor(c.Fg, defFG)
		bg := formatColor(c.Bg, defBG)
		if c.Style&backend.CellReverse != 0 {
			fg, bg = bg, fg
		}
		span := max(1, c.Width)
		for dx := range span {
			ref[y*size.Width+x+dx].bg = bg
		}
		if c.Style&backend.CellConceal != 0 {
			return
		}
		st := c.Style & fgStyleMask
		if c.Content != "" && c.Content != " " {
			r := []rune(c.Content)
			if len(r) == 1 {
				if shape, ok := boxDrawingSegments(r[0]); ok {
					ref[y*size.Width+x].bord = shape
					ref[y*size.Width+x].isB = true
					ref[y*size.Width+x].fg = fg
					ref[y*size.Width+x].style = st
					return
				}
			}
			ref[y*size.Width+x].text = c.Content
			ref[y*size.Width+x].fg = fg
			ref[y*size.Width+x].style = st
		} else if st&fgDecoMask != 0 {
			for dx := range span {
				ref[y*size.Width+x+dx].fg = fg
				ref[y*size.Width+x+dx].style = st
			}
		}
	})

	resolve := func(rc resolvedColor) string {
		switch rc.slot {
		case colorDefaultFG:
			return defFG
		case colorDefaultBG:
			return defBG
		default:
			return formatColor(rc.color, defBG)
		}
	}

	got := make([]paintedCell, size.Width*size.Height)
	var batcher rowBatcher
	batcher.diffRows(frame, nil, nil, func(bgRuns []bgRun, fgRuns []fgRun, textBuf []byte) {
		for _, run := range bgRuns {
			bg := resolve(run.bg)
			for dx := range run.span {
				got[run.y*size.Width+run.x+dx].bg = bg
			}
		}
		for _, run := range fgRuns {
			fg := resolve(run.fg)
			switch run.kind {
			case fgPlainText:
				s := string(textBuf[run.textStart:run.textEnd])
				if len(s) != run.span {
					t.Fatalf("plain text run span %d != len(%q)", run.span, s)
				}
				for dx := range run.span {
					if s[dx] == ' ' && run.style&fgDecoMask == 0 {
						continue
					}
					idx := run.y*size.Width + run.x + dx
					got[idx].text = s[dx : dx+1]
					got[idx].fg = fg
					got[idx].style = run.style
				}
			case fgGlyph:
				idx := run.y*size.Width + run.x
				got[idx].text = run.rawText
				got[idx].fg = fg
				got[idx].style = run.style
			case fgBorder:
				idx := run.y*size.Width + run.x
				got[idx].bord = run.glyph
				got[idx].isB = true
				got[idx].fg = fg
				got[idx].style = run.style
			case fgDecoration:
				for dx := range run.span {
					idx := run.y*size.Width + run.x + dx
					got[idx].fg = fg
					got[idx].style = run.style
				}
			}
		}
	})

	for y := range size.Height {
		for x := range size.Width {
			idx := y*size.Width + x
			if got[idx] != ref[idx] {
				t.Fatalf("cell (%d,%d) mismatch:\n got: %+v\nwant: %+v", x, y, got[idx], ref[idx])
			}
		}
	}

	perCellCalls := countPerCellCanvasCalls(frame, nil, nil)
	batchedCalls, _ := countBatchedCanvasCalls(&batcher, nil, frame, nil, nil)
	if batchedCalls >= perCellCalls/5 {
		t.Fatalf("expected batched calls (%d) to be at least 5x fewer than per-cell calls (%d)", batchedCalls, perCellCalls)
	}
}
