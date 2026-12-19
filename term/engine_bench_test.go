package term_test

import (
	"image/color"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/backend"
	"github.com/masterkeysrd/kite/term/backend/headless"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/tests/data"
)

type benchmarkBackend struct {
	*headless.Backend
	buf *backend.Buffer
}

var _ backend.Backend = (*benchmarkBackend)(nil)

func newBenchmarkBackend(width, height int) *benchmarkBackend {
	return &benchmarkBackend{
		Backend: headless.New(width, height),
		buf:     backend.NewBuffer(width, height),
	}
}

// BeginFrame returns a blank buffer for each benchmark iteration.
func (b *benchmarkBackend) BeginFrame() backend.Surface {
	if b.IsInline() {
		return b.Backend.BeginFrame()
	}
	b.buf.Reset()
	return b.buf
}

// BeginInlineFrame delegates inline sizing to the recording backend.
func (b *benchmarkBackend) BeginInlineFrame(size geom.CellSize) backend.Surface {
	if b.IsInline() {
		return b.Backend.BeginInlineFrame(size)
	}
	return b.BeginFrame()
}

func (*benchmarkBackend) EndFrame() error { return nil }

func BenchmarkEngine_RealisticApp(b *testing.B) {
	data.RunDashboard(b, mountBenchmarkDashboard)
}

func BenchmarkEngine_TitleEditScaling(b *testing.B) {
	data.RunTitleEditScaling(b, mountBenchmarkDashboard)
}

func mountBenchmarkDashboard(b *testing.B, d data.Dashboard) ([]dom.TextNode, func()) {
	e := term.New(newBenchmarkBackend(data.Columns, data.Lines))
	b.Cleanup(e.Stop)
	return mountDashboardRows(e, d), e.Frame
}

func mountDashboardRows(e *term.Engine, d data.Dashboard) []dom.TextNode {
	header := element.Box(d.Header).Style(style.S().
		Width(style.Pct(100)).
		Height(style.Cells(3)).
		Background(color.RGBA{R: 20, G: 20, B: 20, A: 255}).
		Border(style.SingleBorder()))

	sidebar := element.Box().Style(style.S().
		Width(style.Cells(25)).
		Height(style.Pct(100)).
		Background(color.RGBA{R: 30, G: 30, B: 30, A: 255}))
	for _, link := range d.Sidebar {
		sidebar.AddChild(element.Box(link).Style(style.S().
			Padding(0, 1).
			Border(style.SingleBorder())))
	}

	content := element.Box().Style(style.S().
		Flex(1, 1, style.Cells(0)).
		Height(style.Pct(100)).
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		Overflow(style.OverflowAuto))
	titles := make([]dom.TextNode, 0, len(d.Rows))
	for _, row := range d.Rows {
		title := element.Text(row.Title)
		titles = append(titles, title)
		titleBox := element.Box(title).Style(style.S().Width(style.Pct(50)))
		badge := element.Box(row.Badge).Style(style.S().
			Background(color.RGBA{R: 100, G: 200, B: 100, A: 255}).
			Padding(0, 1))
		content.AddChild(element.Box(titleBox, badge).Style(style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexRow).
			Padding(0, 1).
			Border(style.SingleBorder())))
	}

	main := element.Box(sidebar, content).Style(style.S().
		Width(style.Pct(100)).
		Height(style.Pct(100)).
		Display(style.DisplayFlex).
		FlexDirection(style.FlexRow))
	root := element.Box(header, main).Style(style.S().
		Width(style.Pct(100)).
		Height(style.Pct(100)).
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn))
	e.Mount(root)
	return titles
}

func TestWrappedDashboardTitleRepositionsCachedRow(t *testing.T) {
	e := term.New(newBenchmarkBackend(data.Columns, data.Lines))
	t.Cleanup(e.Stop)
	d := data.Dashboard{Rows: make([]data.Row, 32)}
	for i := range d.Rows {
		d.Rows[i] = data.Row{Title: "short title", Badge: "ACTIVE"}
	}
	titles := mountDashboardRows(e, d)
	e.Frame()
	sibling := titles[1].Parent().Parent()
	ro := e.RenderObject(sibling)
	if ro == nil || ro.Fragment() == nil {
		t.Fatal("missing second row fragment")
	}
	fragment := ro.Fragment()
	layout := dom.LayoutOf(e.Document())
	before, ok := layout.GetBoundingClientRect(sibling)
	if !ok {
		t.Fatal("missing initial row bounds")
	}
	titles[0].SetData("A longer title that wraps across the title column and moves the following row down")
	e.Frame()
	after, ok := layout.GetBoundingClientRect(sibling)
	if !ok || after.Origin.Y <= before.Origin.Y || after.Size != before.Size {
		t.Fatalf("expected unchanged row to move down: %+v -> %+v", before, after)
	}
	if ro.Fragment() != fragment {
		t.Fatal("moving the unchanged row replaced its layout fragment")
	}
	titles[1].SetData(titles[0].Data())
	e.Frame()
	resized, ok := layout.GetBoundingClientRect(sibling)
	if !ok || resized.Size.Height <= after.Size.Height || ro.Fragment() == fragment {
		t.Fatalf("resized row kept stale layout: %+v -> %+v", after, resized)
	}
}
