package paint

import (
	"image/color"
	"testing"

	"github.com/masterkeysrd/kite/core/geom"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/internal/render"
	"github.com/masterkeysrd/kite/internal/term/bitmap"
	"github.com/masterkeysrd/kite/term/style"
)

func BenchmarkPaintCanvasScreen(b *testing.B) {
	const width, height = 120, 40
	root := &layout.Fragment{Size: layout.Sz(width, height)}
	doc := internaldom.NewDocument()
	for i := range 24 {
		grid := &bitmap.Grid{
			Size:  geom.CellSize{Width: 20, Height: 10},
			Cells: make([]bitmap.Cell, 200),
		}
		for j := range grid.Cells {
			grid.Cells[j] = bitmap.Cell{
				Glyph: "⡷", Ink: color.NRGBA{R: 255, G: uint8(j), A: 255},
			}
		}
		n := internaldom.NewElement(doc, "canvas", nil)
		r := render.NewReplaced(n, &internaldom.Replaced{ElementStorage: n, Content: grid}, nil)
		r.SetComputed(&style.Computed{Opacity: 1})
		root.Children = append(root.Children, layout.FragmentLink{
			Offset:   layout.Pt(layout.Unit(i%6*20), layout.Unit(i/6*10)),
			Fragment: &layout.Fragment{Node: r, Size: layout.Sz(20, 10)},
		})
	}
	pe := &PaintEngine{}
	fb := NewFrameBuffer(0, 0, width, height)
	b.ReportAllocs()
	for b.Loop() {
		fb.resetMetadata()
		pe.Paint(nil, root, fb)
	}
}
