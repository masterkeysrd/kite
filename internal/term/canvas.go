package term

import (
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/internal/layout"
)

// CanvasBounds returns the content box, excluding scrollbars, in terminal cells.
func CanvasBounds(f *layout.Fragment, origin geom.CellPoint) geom.CellRect {
	s := f.Node.LayoutStyle()
	bw, pad := s.BorderWidth, s.Padding
	x, y := int(bw.Left+pad.Left), int(bw.Top+pad.Top)

	bars := f.ScrollbarSize()
	w := int(f.Size.Width-bw.Right-pad.Right-bars.Width) - x
	h := int(f.Size.Height-bw.Bottom-pad.Bottom-bars.Height) - y

	return geom.CellRect{
		Origin: geom.CellPoint{X: origin.X + x, Y: origin.Y + y},
		Size:   geom.CellSize{Width: max(0, w), Height: max(0, h)},
	}
}
