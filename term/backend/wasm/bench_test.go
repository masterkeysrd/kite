package wasm

import (
	"image/color"
	"testing"
	"unicode/utf8"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/term/backend"
)

func buildDashboardSurface(size geom.CellSize, scrollOffset int) *Surface {
	s := NewSurface(size)

	bgCanvas := color.RGBA{R: 11, G: 17, B: 32, A: 255}
	bgPanel := color.RGBA{R: 17, G: 26, B: 46, A: 255}
	bgHeader := color.RGBA{R: 23, G: 35, B: 59, A: 255}
	fgText := color.RGBA{R: 226, G: 232, B: 240, A: 255}
	fgMuted := color.RGBA{R: 140, G: 160, B: 186, A: 255}
	fgAccent := color.RGBA{R: 56, G: 189, B: 248, A: 255}
	fgBorder := color.RGBA{R: 51, G: 72, B: 102, A: 255}

	lines := []string{
		"SERVICE   STATUS    LATENCY  REQ/S   UPTIME   REGION",
		"gateway   Healthy   12 ms    4,210   99.98%   us-east-1",
		"worker    Degraded  88 ms    1,105   99.41%   us-east-1",
		"cache     Healthy    4 ms    9,840   99.99%   eu-west-1",
		"scheduler Healthy   19 ms      640   99.95%   ap-south-1",
		"billing   Healthy   31 ms      420   99.97%   us-west-2",
	}

	for y := range size.Height {
		for x := range size.Width {
			s.SetCell(x, y, backend.Cell{Content: " ", Width: 1, Fg: fgText, Bg: bgCanvas})
		}
	}

	if size.Width < 6 || size.Height < 6 {
		return s
	}

	// Draw outer panel box with single borders.
	left, right := 1, size.Width-2
	top, bottom := 1, size.Height-2
	for y := top; y <= bottom; y++ {
		for x := left; x <= right; x++ {
			var ch string
			switch {
			case y == top && x == left:
				ch = "┌"
			case y == top && x == right:
				ch = "┐"
			case y == bottom && x == left:
				ch = "└"
			case y == bottom && x == right:
				ch = "┘"
			case y == top || y == bottom:
				ch = "─"
			case x == left || x == right:
				ch = "│"
			default:
				bg := bgPanel
				if y == top+1 {
					bg = bgHeader
				}
				s.SetCell(x, y, backend.Cell{Content: " ", Width: 1, Fg: fgText, Bg: bg})
				continue
			}
			s.SetCell(x, y, backend.Cell{Content: ch, Width: 1, Fg: fgBorder, Bg: bgPanel})
		}
	}

	// Fill rows with styled text content.
	for y := top + 1; y < bottom; y++ {
		line := lines[(y+scrollOffset)%len(lines)]
		bg := bgPanel
		fg := fgText
		var style backend.CellStyle
		if y == top+1 {
			bg = bgHeader
			fg = fgAccent
			style = backend.CellBold
		} else if (y+scrollOffset)%3 == 0 {
			fg = fgMuted
		}

		x := left + 2
		for _, r := range line {
			if x >= right-1 {
				break
			}
			s.SetCell(x, y, backend.Cell{
				Content: string(r),
				Width:   1,
				Fg:      fg,
				Bg:      bg,
				Style:   style,
			})
			x++
		}
	}

	return s
}

func cloneSurface(src *Surface) *Surface {
	dst := NewSurface(src.Size())
	copy(dst.grid.Cells, src.grid.Cells)
	return dst
}

// countPerCellCanvasCalls mirrors the unbatched per-cell renderer_js.go path
// so benchmarks can compare JS/Canvas call counts before and after batching.
func countPerCellCanvasCalls(frame, previous *Surface, damage []geom.CellPoint) (calls int) {
	const (
		defaultFG = "#e2e8f0"
		defaultBG = "#0b1120"
	)

	var lastFill, lastStroke, lastFont string
	frame.Diff(previous, damage, func(x, y int, c backend.Cell) {
		fg := formatColor(c.Fg, defaultFG)
		bg := formatColor(c.Bg, defaultBG)
		if c.Style&backend.CellReverse != 0 {
			fg, bg = bg, fg
		}

		if bg[0] != '#' {
			calls++ // clearRect
			if bg != defaultBG {
				if lastFill != defaultBG {
					lastFill = defaultBG
					calls++ // set fillStyle
				}
				calls++ // fillRect
			}
		}
		if lastFill != bg {
			lastFill = bg
			calls++ // set fillStyle
		}
		calls++ // fillRect

		if c.Style&backend.CellConceal != 0 {
			return
		}
		if c.Style&backend.CellFaint != 0 {
			calls += 2 // set globalAlpha + restore
		}

		glyph, n := utf8.DecodeRuneInString(c.Content)
		_, boxGlyph := boxDrawingSegments(glyph)
		switch {
		case boxGlyph && n == len(c.Content):
			if lastStroke != fg {
				lastStroke = fg
				calls++ // set strokeStyle
			}
			calls += 5 // lineWidth, beginPath, moveTo/lineTo, stroke
		case c.Content != "" && c.Content != " ":
			font := "14px monospace"
			if c.Style&backend.CellBold != 0 {
				font = "bold " + font
			}
			if c.Style&backend.CellItalic != 0 {
				font = "italic " + font
			}
			if lastFont != font {
				lastFont = font
				calls++ // set font
			}
			if lastFill != fg {
				lastFill = fg
				calls++ // set fillStyle
			}
			calls += 6 // save, beginPath, rect, clip, fillText, restore
		}

		if c.Style&backend.CellUnderline != 0 {
			if lastFill != fg {
				lastFill = fg
				calls++
			}
			calls++ // fillRect
		}
		if c.Style&backend.CellStrikethrough != 0 {
			if lastFill != fg {
				lastFill = fg
				calls++
			}
			calls++ // fillRect
		}
	})

	return calls
}

// countBatchedCanvasCalls mirrors the batched renderer_js.go commit path and
// returns both estimated JS/Canvas calls and total emitted runs.
func countBatchedCanvasCalls(batcher *rowBatcher, colorCache map[color.NRGBA]string, frame, previous *Surface, damage []geom.CellPoint) (calls, runs int) {
	const (
		defaultFG = "#e2e8f0"
		defaultBG = "#0b1120"
	)

	if colorCache == nil {
		colorCache = make(map[color.NRGBA]string, 32)
	}
	resolve := func(rc resolvedColor) string {
		switch rc.slot {
		case colorDefaultFG:
			return defaultFG
		case colorDefaultBG:
			return defaultBG
		default:
			nrgba := toNRGBA(rc.color)
			if s, ok := colorCache[nrgba]; ok {
				return s
			}
			s := formatNRGBA(nrgba)
			colorCache[nrgba] = s
			return s
		}
	}

	var lastFill, lastStroke, lastFont string
	batcher.diffRows(frame, previous, damage, func(bgRuns []bgRun, fgRuns []fgRun, textBuf []byte) {
		runs += len(bgRuns) + len(fgRuns)
		for _, run := range bgRuns {
			bg := resolve(run.bg)
			if bg[0] != '#' {
				calls++ // clearRect
				if bg != defaultBG {
					if lastFill != defaultBG {
						lastFill = defaultBG
						calls++
					}
					calls++
				}
			}
			if lastFill != bg {
				lastFill = bg
				calls++ // set fillStyle
			}
			calls++ // fillRect
		}

		for _, run := range fgRuns {
			fg := resolve(run.fg)
			if run.style&backend.CellFaint != 0 {
				calls += 2 // globalAlpha + restore
			}
			switch run.kind {
			case fgPlainText:
				font := "14px monospace"
				if run.style&backend.CellBold != 0 {
					font = "bold " + font
				}
				if run.style&backend.CellItalic != 0 {
					font = "italic " + font
				}
				if lastFont != font {
					lastFont = font
					calls++
				}
				if lastFill != fg {
					lastFill = fg
					calls++
				}
				_ = textBuf[run.textStart:run.textEnd]
				calls++ // single fillText for the entire run
			case fgGlyph:
				font := "14px monospace"
				if run.style&backend.CellBold != 0 {
					font = "bold " + font
				}
				if run.style&backend.CellItalic != 0 {
					font = "italic " + font
				}
				if lastFont != font {
					lastFont = font
					calls++
				}
				if lastFill != fg {
					lastFill = fg
					calls++
				}
				calls += 6 // save, beginPath, rect, clip, fillText, restore
			case fgBorder:
				if lastStroke != fg {
					lastStroke = fg
					calls++
				}
				calls += 5 // lineWidth, beginPath, moveTo/lineTo, stroke
			case fgDecoration:
			}

			if run.style&backend.CellUnderline != 0 {
				if lastFill != fg {
					lastFill = fg
					calls++
				}
				calls++
			}
			if run.style&backend.CellStrikethrough != 0 {
				if lastFill != fg {
					lastFill = fg
					calls++
				}
				calls++
			}
		}
	})

	return calls, runs
}

func BenchmarkSurfaceDiff_Clean_80x24(b *testing.B) {
	frame := buildDashboardSurface(geom.CellSize{Width: 80, Height: 24}, 0)
	prev := cloneSurface(frame)

	b.ReportAllocs()

	for b.Loop() {
		visited := 0
		frame.Diff(prev, nil, func(int, int, backend.Cell) {
			visited++
		})
		if visited != 0 {
			b.Fatalf("expected 0 dirty cells, got %d", visited)
		}
	}
}

func BenchmarkSurfaceDiff_Clean_200x60(b *testing.B) {
	frame := buildDashboardSurface(geom.CellSize{Width: 200, Height: 60}, 0)
	prev := cloneSurface(frame)

	b.ReportAllocs()

	for b.Loop() {
		visited := 0
		frame.Diff(prev, nil, func(int, int, backend.Cell) {
			visited++
		})
		if visited != 0 {
			b.Fatalf("expected 0 dirty cells, got %d", visited)
		}
	}
}

func BenchmarkSurfaceDiff_TypingAndCursor_80x24(b *testing.B) {
	frame := buildDashboardSurface(geom.CellSize{Width: 80, Height: 24}, 0)
	prev := cloneSurface(frame)
	frame.SetCell(12, 5, backend.Cell{
		Content: "x",
		Width:   1,
		Fg:      color.RGBA{R: 255, G: 255, B: 255, A: 255},
		Bg:      color.RGBA{R: 17, G: 26, B: 46, A: 255},
	})
	damage := []geom.CellPoint{{X: 11, Y: 5}, {X: 12, Y: 5}}

	b.ReportAllocs()

	for b.Loop() {
		visited := 0
		frame.Diff(prev, damage, func(int, int, backend.Cell) {
			visited++
		})
		if visited == 0 {
			b.Fatal("expected incremental dirty cells")
		}
	}
}

func BenchmarkSurfaceDiff_FullScroll_80x24(b *testing.B) {
	frame := buildDashboardSurface(geom.CellSize{Width: 80, Height: 24}, 1)
	prev := buildDashboardSurface(geom.CellSize{Width: 80, Height: 24}, 0)

	b.ReportAllocs()

	for b.Loop() {
		visited := 0
		frame.Diff(prev, nil, func(int, int, backend.Cell) {
			visited++
		})
		if visited == 0 {
			b.Fatal("expected dirty cells on scroll")
		}
	}
}

func BenchmarkSurfaceDiff_FullScroll_200x60(b *testing.B) {
	frame := buildDashboardSurface(geom.CellSize{Width: 200, Height: 60}, 1)
	prev := buildDashboardSurface(geom.CellSize{Width: 200, Height: 60}, 0)

	b.ReportAllocs()

	for b.Loop() {
		visited := 0
		frame.Diff(prev, nil, func(int, int, backend.Cell) {
			visited++
		})
		if visited == 0 {
			b.Fatal("expected dirty cells on scroll")
		}
	}
}

func BenchmarkRenderFrame_PerCell_80x24(b *testing.B) {
	frame := buildDashboardSurface(geom.CellSize{Width: 80, Height: 24}, 0)

	b.ReportAllocs()
	b.ResetTimer()
	var totalCalls int
	for range b.N {
		totalCalls += countPerCellCanvasCalls(frame, nil, nil)
	}
	b.ReportMetric(float64(totalCalls)/float64(b.N), "calls/op")
}

func BenchmarkRenderFrame_PerCell_200x60(b *testing.B) {
	frame := buildDashboardSurface(geom.CellSize{Width: 200, Height: 60}, 1)
	prev := buildDashboardSurface(geom.CellSize{Width: 200, Height: 60}, 0)

	b.ReportAllocs()
	b.ResetTimer()
	var totalCalls int
	for range b.N {
		totalCalls += countPerCellCanvasCalls(frame, prev, nil)
	}
	b.ReportMetric(float64(totalCalls)/float64(b.N), "calls/op")
}

func BenchmarkRowRuns_StyledDashboard_80x24(b *testing.B) {
	frame := buildDashboardSurface(geom.CellSize{Width: 80, Height: 24}, 0)
	var batcher rowBatcher

	b.ReportAllocs()
	b.ResetTimer()
	var totalRuns int
	for range b.N {
		batcher.diffRows(frame, nil, nil, func(bgRuns []bgRun, fgRuns []fgRun, _ []byte) {
			totalRuns += len(bgRuns) + len(fgRuns)
		})
	}
	b.ReportMetric(float64(totalRuns)/float64(b.N), "runs/frame")
}

func BenchmarkRowRuns_FullScroll_200x60(b *testing.B) {
	frame := buildDashboardSurface(geom.CellSize{Width: 200, Height: 60}, 1)
	prev := buildDashboardSurface(geom.CellSize{Width: 200, Height: 60}, 0)
	var batcher rowBatcher

	b.ReportAllocs()
	b.ResetTimer()
	var totalRuns int
	for range b.N {
		batcher.diffRows(frame, prev, nil, func(bgRuns []bgRun, fgRuns []fgRun, _ []byte) {
			totalRuns += len(bgRuns) + len(fgRuns)
		})
	}
	b.ReportMetric(float64(totalRuns)/float64(b.N), "runs/frame")
}

func BenchmarkRenderFrame_Batched_80x24(b *testing.B) {
	frame := buildDashboardSurface(geom.CellSize{Width: 80, Height: 24}, 0)
	var batcher rowBatcher
	colorCache := make(map[color.NRGBA]string, 32)

	b.ReportAllocs()
	b.ResetTimer()
	var totalCalls, totalRuns int
	for range b.N {
		calls, runs := countBatchedCanvasCalls(&batcher, colorCache, frame, nil, nil)
		totalCalls += calls
		totalRuns += runs
	}
	b.ReportMetric(float64(totalCalls)/float64(b.N), "calls/op")
	b.ReportMetric(float64(totalRuns)/float64(b.N), "runs/frame")
}

func BenchmarkRenderFrame_Batched_200x60(b *testing.B) {
	frame := buildDashboardSurface(geom.CellSize{Width: 200, Height: 60}, 1)
	prev := buildDashboardSurface(geom.CellSize{Width: 200, Height: 60}, 0)
	var batcher rowBatcher
	colorCache := make(map[color.NRGBA]string, 32)

	b.ReportAllocs()
	b.ResetTimer()
	var totalCalls, totalRuns int
	for range b.N {
		calls, runs := countBatchedCanvasCalls(&batcher, colorCache, frame, prev, nil)
		totalCalls += calls
		totalRuns += runs
	}
	b.ReportMetric(float64(totalCalls)/float64(b.N), "calls/op")
	b.ReportMetric(float64(totalRuns)/float64(b.N), "runs/frame")
}

func BenchmarkTranslateKeyEvent(b *testing.B) {
	inputs := []DOMKeyInput{
		{Key: "a", Code: "KeyA"},
		{Key: "ArrowDown", Code: "ArrowDown"},
		{Key: "Enter", Code: "Enter", Mod: key.ModShift},
		{Key: "c", Code: "KeyC", Mod: key.ModCtrl},
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		_, _ = TranslateKeyEvent(inputs[i%len(inputs)])
	}
}

func BenchmarkTranslateMouseEvent_Track(b *testing.B) {
	m := CellMetrics{PaddingX: 14, PaddingY: 14, CellWidth: 8.4, CellHeight: 19, Cols: 80, Rows: 24}
	in := DOMMouseInput{Type: "mousemove", X: 240, Y: 180, Buttons: 1}

	b.ReportAllocs()

	for b.Loop() {
		_, _ = TranslateMouseEvent(in, m, backend.MouseSupportTrack)
	}
}

func BenchmarkFormatColor(b *testing.B) {
	colors := []color.Color{
		color.RGBA{R: 56, G: 189, B: 248, A: 255},
		color.RGBA{R: 17, G: 26, B: 46, A: 255},
		color.NRGBA{R: 255, G: 128, B: 0, A: 128},
		nil,
	}

	b.ReportAllocs()
	b.ResetTimer()
	var sink string
	for i := range b.N {
		sink = formatColor(colors[i%len(colors)], "#0b1120")
	}
	_ = sink
}

func BenchmarkBoxDrawingLookup(b *testing.B) {
	runes := []rune{'a', ' ', '─', '│', '┌', '┼', '╭', 'Z'}

	b.ReportAllocs()
	b.ResetTimer()
	var sink bool
	for i := range b.N {
		_, sink = boxDrawingSegments(runes[i%len(runes)])
	}
	_ = sink
}
