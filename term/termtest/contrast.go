package termtest

import (
	stdcolor "image/color"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/masterkeysrd/kite/core/color"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/term/style"
)

// Contrast reads the WCAG 2 contrast of the first nonblank text cell in
// el's content box after Flush. Missing cells, terminal defaults and ANSI
// palette colours have no known contrast.
func (e *Environment) Contrast(el dom.Element) (float64, bool) {
	frame := e.Backend.LastFrame().Surface
	if frame == nil || el == nil || el.OwnerDocument() != e.Document() {
		return 0, false
	}

	box, ok := dom.LayoutOf(e.Document()).GetContentRect(el)
	if !ok {
		return 0, false
	}

	left := max(0, int(box.Origin.X))
	top := max(0, int(box.Origin.Y))
	right := min(frame.Width, int(box.Origin.X+box.Size.Width))
	bottom := min(frame.Height, int(box.Origin.Y+box.Size.Height))

	for y := top; y < bottom; y++ {
		for x := left; x < right; x++ {
			cell := frame.CellAt(x, y)
			if strings.TrimSpace(cell.Content) == "" {
				continue
			}

			if !trueColor(cell.Fg) || !trueColor(cell.Bg) {
				return 0, false
			}

			return color.Ratio(cell.Fg, cell.Bg), true
		}
	}

	return 0, false
}

func trueColor(c stdcolor.Color) bool {
	switch c.(type) {
	case nil, ansi.BasicColor, ansi.IndexedColor, *ansi.BasicColor, *ansi.IndexedColor:
		return false
	}

	return !style.IsTerminalDefault(c)
}
