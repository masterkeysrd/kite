package gfx_test

import (
	"fmt"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/offscreen"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/tests/data"
)

type benchmarkDriver struct {
	glyphs int
	list   *backend.DisplayList
}

var _ offscreen.Frames = (*benchmarkDriver)(nil)

func (*benchmarkDriver) UploadTextures([]backend.TextureUpload) error { return nil }

func (d *benchmarkDriver) BeginFrame() backend.Surface {
	if d.list == nil {
		d.list = backend.NewDisplayList()
	}
	d.list.Reset()
	return d.list
}

func (d *benchmarkDriver) EndFrame() error {
	d.glyphs = 0
	for it := range d.list.Items() {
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

func mountDashboard(tb testing.TB, d data.Dashboard) (*gfx.Engine, []dom.TextNode) {
	return mountDashboardWithDriver(tb, d, &benchmarkDriver{})
}

func mountDashboardWithDriver(tb testing.TB, d data.Dashboard, driver *benchmarkDriver) (*gfx.Engine, []dom.TextNode) {
	eng := offscreen.New(offscreen.Config{
		Width:  dashboardWidth,
		Height: dashboardHeight,
		Frames: driver,
	})
	tb.Cleanup(eng.Close)

	full := style.Pct(100)
	border := style.Border{Widths: style.EdgesXY(cellWidth, cellHeight), Color: style.RGB(200, 200, 200)}
	framed := style.S().Padding(0, cellWidth).Border(border)
	header := element.View(d.Header).Style(style.S().Width(full).Height(style.Px(3 * cellHeight)).
		Background(style.RGB(20, 20, 20)).Border(border))
	sidebar := element.View().Style(style.S().Width(style.Px(25 * cellWidth)).Height(full).
		Background(style.RGB(30, 30, 30)))
	for _, label := range d.Sidebar {
		sidebar.AddChild(element.View(label).Style(framed))
	}

	columns := style.S().Display(style.DisplayFlex).FlexDirection(style.FlexColumn)
	content := element.View().Style(columns.Height(full).
		Flex(1, 1, style.Px(0)).
		OverflowX(style.OverflowAuto).OverflowY(style.OverflowAuto))
	rowStyle := framed.Display(style.DisplayFlex).FlexDirection(style.FlexRow)
	titleStyle := style.S().Width(style.Pct(50))
	badgeStyle := style.S().Background(style.RGB(100, 200, 100)).Padding(0, cellWidth)
	titles := make([]dom.TextNode, len(d.Rows))
	for i, row := range d.Rows {
		titles[i] = element.NewTextNode(eng.Document(), row.Title)
		content.AddChild(element.View(
			element.View(titles[i]).Style(titleStyle),
			element.View(row.Badge).Style(badgeStyle),
		).Style(rowStyle))
	}

	main := element.View(sidebar, content).Style(style.S().Width(full).Height(full).
		Display(style.DisplayFlex).FlexDirection(style.FlexRow))
	eng.Mount(element.View(header, main).Style(columns.Width(full).Height(full).LineHeight(cellHeight)))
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

func TestDashboardVisibleRows(t *testing.T) {
	eng, titles := mountDashboard(t, data.NewDashboard())
	eng.Flush()
	view := eng.Document().DefaultView()
	content, ok := view.GetBoundingClientRect(titles[0].Parent().Parent().Parent())
	if !ok {
		t.Fatal("content has no bounds")
	}
	viewport := gfx.Rect{Size: gfx.Size{Width: dashboardWidth, Height: dashboardHeight}}
	clip := viewport.Intersect(content)
	for i, title := range titles {
		r, ok := view.GetBoundingClientRect(title.Parent().Parent())
		if !ok || r.Size.Width <= 0 || r.Size.Height <= 0 {
			t.Fatalf("row %d has no area: %+v", i, r)
		}
		if fullyVisible := clip.Intersect(r) == r; fullyVisible != (i < 12) {
			t.Fatalf("row %d fully visible = %t (row %+v, clip %+v)", i, fullyVisible, r, clip)
		}
	}
}
