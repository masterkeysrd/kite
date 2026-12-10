package uv

import (
	"bytes"
	"image/color"
	"io"
	"regexp"
	"strings"
	"testing"

	"github.com/charmbracelet/colorprofile"
	"github.com/masterkeysrd/kite/term/backend"
)

var sgrSequence = regexp.MustCompile("\x1b\\[[0-9;:]*m")

const (
	sgrReset      = "\x1b[m"
	syncUpdateEnd = "\x1b[?2026l"
)

var (
	sgrFg    = color.RGBA{R: 225, G: 238, B: 245, A: 255}
	sgrTrack = color.RGBA{R: 13, G: 23, B: 33, A: 255}
	sgrFill  = color.RGBA{R: 108, G: 229, B: 184, A: 255}
)

func newSGRBackend(t testing.TB, out io.Writer, width, height int) *Backend {
	t.Helper()
	input, writer := io.Pipe()
	t.Cleanup(func() { _ = writer.Close() })
	b, err := New(
		WithInput(input),
		WithOutput(out),
		WithEnviron([]string{"TERM=xterm-256color", "COLORTERM=truecolor"}),
		WithSize(width, height),
	)
	if err != nil {
		t.Fatal(err)
	}
	b.screen.SetColorProfile(colorprofile.TrueColor)
	if err := b.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(b.Restore)
	return b
}

func flushFrame(t testing.TB, b *Backend, paint func(backend.Surface)) {
	t.Helper()
	paint(b.BeginFrame())
	if err := b.EndFrame(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	b.renderCh <- renderRequest{barrier: done}
	<-done
}

func countSGR(s string) int {
	return len(sgrSequence.FindAllString(s, -1))
}

func TestRenderFrame_SGRCountsPerFrame(t *testing.T) {
	const width, height = 20, 4
	row := func(f backend.Surface, y, from, to int, fg, bg color.Color) {
		for x := from; x < to; x++ {
			f.Set(x, y, backend.Cell{Content: "a", Width: 1, Fg: fg, Bg: bg})
		}
	}

	tests := []struct {
		name  string
		paint func(backend.Surface)
		want  int
	}{
		{
			name: "identical styled row emits one pen set and one reset",
			paint: func(f backend.Surface) {
				row(f, 0, 0, 10, sgrFg, sgrFill)
			},
			want: 2,
		},
		{
			name: "equal colours of different concrete types share the pen",
			paint: func(f backend.Surface) {
				f.Set(0, 0, backend.Cell{Content: "a", Width: 1, Fg: sgrFg, Bg: sgrFill})
				f.Set(1, 0, backend.Cell{
					Content: "a",
					Width:   1,
					Fg:      color.NRGBA{R: 225, G: 238, B: 245, A: 255},
					Bg:      color.NRGBA{R: 108, G: 229, B: 184, A: 255},
				})
				f.Set(2, 0, backend.Cell{
					Content: "a",
					Width:   1,
					Fg:      color.RGBA64{R: 225 * 257, G: 238 * 257, B: 245 * 257, A: 0xffff},
					Bg:      color.RGBA64{R: 108 * 257, G: 229 * 257, B: 184 * 257, A: 0xffff},
				})
			},
			want: 2,
		},
		{
			name: "background change mid row emits exactly one more sequence",
			paint: func(f backend.Surface) {
				row(f, 0, 0, 5, sgrFg, sgrFill)
				row(f, 0, 5, 10, sgrFg, sgrTrack)
			},
			want: 3,
		},
		{
			name: "attribute change mid row emits exactly one more sequence",
			paint: func(f backend.Surface) {
				row(f, 0, 0, 5, sgrFg, sgrFill)
				for x := 5; x < 10; x++ {
					f.Set(x, 0, backend.Cell{
						Content: "a",
						Width:   1,
						Fg:      sgrFg,
						Bg:      sgrFill,
						Style:   backend.CellBold,
					})
				}
			},
			want: 3,
		},
		{
			name: "default styled row emits no sequence",
			paint: func(f backend.Surface) {
				row(f, 0, 0, 10, nil, nil)
			},
			want: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			b := newSGRBackend(t, &out, width, height)
			flushFrame(t, b, func(backend.Surface) {})
			out.Reset()

			flushFrame(t, b, tt.paint)

			got := out.String()
			if n := countSGR(got); n != tt.want {
				t.Fatalf("SGR sequences = %d, want %d in %q", n, tt.want, got)
			}
		})
	}
}

func TestRenderFrame_ResetsPenAtFrameEnd(t *testing.T) {
	var out bytes.Buffer
	b := newSGRBackend(t, &out, 20, 4)
	flushFrame(t, b, func(backend.Surface) {})
	out.Reset()

	flushFrame(t, b, func(f backend.Surface) {
		for x := range 6 {
			f.Set(x, 1, backend.Cell{Content: "a", Width: 1, Fg: sgrFg, Bg: sgrFill})
		}
	})

	got := out.String()
	if !strings.HasSuffix(got, sgrReset+syncUpdateEnd) {
		t.Fatalf("frame must end with a pen reset before the update ends, got %q", got)
	}
}

func TestRenderFrame_ResetsPenBetweenRows(t *testing.T) {
	var out bytes.Buffer
	b := newSGRBackend(t, &out, 20, 4)
	flushFrame(t, b, func(backend.Surface) {})
	out.Reset()

	flushFrame(t, b, func(f backend.Surface) {
		for _, y := range []int{0, 1} {
			for x := range 4 {
				f.Set(x, y, backend.Cell{Content: "a", Width: 1, Fg: sgrFg, Bg: sgrFill})
			}
		}
	})

	got := out.String()
	if !strings.Contains(got, sgrReset+"\r\n") {
		t.Fatalf("pen must be reset before the line feed to the next row, got %q", got)
	}
	if n := countSGR(got); n != 4 {
		t.Fatalf("SGR sequences = %d, want 4 (set and reset per row) in %q", n, got)
	}
}

func BenchmarkRenderFrame(b *testing.B) {
	const width, height = 120, 40
	be := newSGRBackend(b, io.Discard, width, height)

	paint := func(phase int) func(backend.Surface) {
		return func(f backend.Surface) {
			for y := range height {
				for x := range width {
					bg := sgrTrack
					if x%4 == 1 || x%4 == 2 {
						if height-y <= phase+x/4 {
							bg = sgrFill
						}
					}
					f.Set(x, y, backend.Cell{Content: " ", Width: 1, Fg: sgrFg, Bg: bg})
				}
			}
		}
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		flushFrame(b, be, paint(i%height))
	}
}
