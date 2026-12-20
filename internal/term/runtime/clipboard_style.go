package runtime

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/internal/engine"
	"github.com/masterkeysrd/kite/internal/term"
	"github.com/masterkeysrd/kite/term/style"
)

// copyStyler returns the resolver a default copy uses for text/html. It
// reports only text attributes and block structure, never colors.
func (e *Terminal) copyStyler() func(dom.Node) engine.CopyStyle {
	fresh := false

	return func(n dom.Node) engine.CopyStyle {
		if !fresh {
			e.loop.AssertInTask()
			e.pipeline.EnsureFreshLayout()

			fresh = true
		}

		if n == nil || !n.IsConnected() {
			return engine.CopyStyle{}
		}

		ro := e.pipeline.RenderObject(n)
		if ro == nil {
			return engine.CopyStyle{}
		}

		computed := term.ComputedStyle(ro)
		if computed == nil {
			return engine.CopyStyle{}
		}

		return copyStyleOf(computed)
	}
}

// copySelectable returns the user-select check a default copy applies, or nil
// when the terminal has no layout yet.
func (e *Terminal) copySelectable() func(dom.Node) bool {
	if e.layout == nil {
		return nil
	}

	return e.layout.IsUserSelectable
}

// copyStyleOf maps a resolved style to the formatting a copy carries. Colors
// are left out so a theme never leaks into the destination app.
func copyStyleOf(c *style.Computed) engine.CopyStyle {
	return engine.CopyStyle{
		Bold:          c.Bold,
		Italic:        c.Italic,
		Underline:     c.Underline,
		Strikethrough: c.Strikethrough,
		Block:         isBlockDisplay(c.Display),
	}
}

// isBlockDisplay reports whether d starts a new line of content.
func isBlockDisplay(d style.Display) bool {
	switch d {
	case style.DisplayInline, style.DisplayInlineBlock, style.DisplayInlineFlex,
		style.DisplayNone:
		return false
	default:
		return true
	}
}
