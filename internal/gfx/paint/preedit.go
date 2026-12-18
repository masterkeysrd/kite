package paint

import (
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/backend"
	port "github.com/masterkeysrd/kite/internal/gfx"
	"github.com/masterkeysrd/kite/internal/layout"
)

type preeditStroke struct {
	start, end int
	width      float32
	ink        backend.Color
}

func (p *Painter) underline(f *layout.Fragment, origin geom.Point, stroke preeditStroke) {
	offset := 0
	var walk func(*layout.Fragment, geom.Point)
	walk = func(run *layout.Fragment, at geom.Point) {
		if run == nil || offset >= stroke.end {
			return
		}
		if len(run.Children) != 0 {
			for _, child := range run.Children {
				d := point(child.Offset)
				walk(child.Fragment, geom.Point{X: at.X + d.X, Y: at.Y + d.Y})
			}

			return
		}
		if run.Node == nil && run.ParentNode != nil {
			return
		}
		var from, to layout.Unit
		for _, cluster := range run.Text {
			if offset >= stroke.end {
				break
			}
			offset += len(cluster.Bytes)
			to += max(0, cluster.Advance)
			if offset <= stroke.start {
				from = to
			}
		}
		if to > from {
			x := at.X + port.UnitToPx(from)
			y := at.Y + port.UnitToPx(run.Size.Height) - stroke.width
			p.drawQuad(backend.Rect{
				Bounds:     rect(x, y, port.UnitToPx(to-from), stroke.width),
				Background: stroke.ink,
			})
		}
	}
	walk(f, origin)
}
