package gfx_test

import (
	"fmt"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/style"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/tests/data"
)

type benchmarkDriver struct {
	glyphs int
	draws  int
}

var _ gfxtest.Frames = (*benchmarkDriver)(nil)

func (d *benchmarkDriver) Record(list *backend.DisplayList) error {
	d.draws++
	d.glyphs = 0
	for it := range list.Items() {
		if it.Kind() == backend.ItemGlyphs {
			d.glyphs += len(it.Glyphs())
		}
	}
	return nil
}

const (
	cellWidth       = 8
	cellHeight      = 16
	dashboardWidth  = data.Columns * cellWidth
	dashboardHeight = data.Lines * cellHeight
)

func BenchmarkEngine_RepaintScaling(b *testing.B) {
	for _, rows := range []int{200, 2_000, 10_000} {
		b.Run(fmt.Sprintf("rows=%d", rows), func(b *testing.B) {
			driver := &benchmarkDriver{}
			eng, _ := mountDashboardWithDriver(b, data.NewDashboardRows(rows), driver)
			for range 2 {
				eng.Flush()
			}
			b.ReportAllocs()
			for b.Loop() {
				eng.Flush()
			}
			b.ReportMetric(float64(driver.glyphs), "glyphs/frame")
		})
	}
}

func mountDashboard(tb testing.TB, d data.Dashboard) (*gfxtest.Window, []dom.TextNode) {
	return mountDashboardWithDriver(tb, d, &benchmarkDriver{})
}

func mountDashboardWithDriver(
	tb testing.TB,
	d data.Dashboard,
	driver *benchmarkDriver,
) (*gfxtest.Window, []dom.TextNode) {
	eng := gfxtest.NewWindow(tb, gfxtest.WindowConfig{
		Width:  dashboardWidth,
		Height: dashboardHeight,
		Frames: driver,
	})
	tb.Cleanup(eng.Close)

	full := style.Pct(100)
	border := style.Border{Widths: style.EdgesXY(cellWidth, cellHeight), Color: style.RGB(200, 200, 200)}
	framed := style.S().Padding(0, cellWidth).Border(border)
	header := element.Box(d.Header).Style(style.S().Width(full).Height(style.Px(3 * cellHeight)).
		Background(style.RGB(20, 20, 20)).Border(border))
	sidebar := element.Box().Style(style.S().Width(style.Px(25 * cellWidth)).Height(full).
		Background(style.RGB(30, 30, 30)))
	for _, label := range d.Sidebar {
		sidebar.AddChild(element.Box(label).Style(framed))
	}

	columns := style.S().Display(style.DisplayFlex).FlexDirection(style.FlexColumn)
	content := element.Box().Style(columns.Height(full).
		Flex(1, 1, style.Px(0)).
		OverflowX(style.OverflowAuto).OverflowY(style.OverflowAuto))
	rowStyle := framed.Display(style.DisplayFlex).FlexDirection(style.FlexRow)
	titleStyle := style.S().Width(style.Pct(50))
	badgeStyle := style.S().Background(style.RGB(100, 200, 100)).Padding(0, cellWidth)
	titles := make([]dom.TextNode, len(d.Rows))
	for i, row := range d.Rows {
		titles[i] = element.NewTextNode(eng.Document(), row.Title)
		content.AddChild(element.Box(
			element.Box(titles[i]).Style(titleStyle),
			element.Box(row.Badge).Style(badgeStyle),
		).Style(rowStyle))
	}

	main := element.Box(sidebar, content).Style(style.S().Width(full).Height(full).
		Display(style.DisplayFlex).FlexDirection(style.FlexRow))
	rootStyle := columns.Width(full).Height(full).LineHeight(cellHeight)
	eng.Body().AppendChild(element.Box(header, main).Style(rootStyle))
	return eng, titles
}

func BenchmarkEngine_RealisticApp(b *testing.B) {
	data.RunDashboard(b, func(b *testing.B, d data.Dashboard) ([]dom.TextNode, func()) {
		eng, titles := mountDashboard(b, d)
		return titles, eng.Flush
	})
}

func BenchmarkEngine_TitleEditScaling(b *testing.B) {
	data.RunTitleEditScaling(b, func(b *testing.B, d data.Dashboard) ([]dom.TextNode, func()) {
		eng, titles := mountDashboard(b, d)
		return titles, eng.Flush
	})
}

func TestDashboardUnchangedAllocations(t *testing.T) {
	if internaldom.CheckPhases {
		t.Skip("phase checks allocate")
	}

	driver := new(benchmarkDriver)
	eng, _ := mountDashboardWithDriver(t, data.NewDashboard(), driver)
	for range 2 {
		eng.Flush()
	}

	const runs = 100
	allocs := testing.AllocsPerRun(runs, func() {
		before := driver.draws
		eng.Flush()
		if driver.draws != before+1 {
			t.Fatalf("draws per flush = %d, want 1", driver.draws-before)
		}
	})
	if allocs != 0 {
		t.Fatalf("allocations per unchanged flush = %v, want 0", allocs)
	}
}

func TestDashboardVisibleRows(t *testing.T) {
	eng, titles := mountDashboard(t, data.NewDashboard())
	eng.Flush()
	layout := eng.Document().Layout()
	content, ok := layout.GetBoundingClientRect(titles[0].Parent().Parent().Parent())
	if !ok {
		t.Fatal("content has no bounds")
	}
	viewport := gfx.Rect{Size: gfx.Size{Width: dashboardWidth, Height: dashboardHeight}}
	clip := viewport.Intersect(content)
	for i, title := range titles {
		r, ok := layout.GetBoundingClientRect(title.Parent().Parent())
		if !ok || r.Size.Width <= 0 || r.Size.Height <= 0 {
			t.Fatalf("row %d has no area: %+v", i, r)
		}
		if fullyVisible := clip.Intersect(r) == r; fullyVisible != (i < 12) {
			t.Fatalf("row %d fully visible = %t (row %+v, clip %+v)", i, fullyVisible, r, clip)
		}
	}
}
