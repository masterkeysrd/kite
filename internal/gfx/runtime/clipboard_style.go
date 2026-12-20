package runtime

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/engine"
)

// copyStyler returns the resolver a default copy uses for text/html. It
// reports only weight, italic and block structure, so theme colors and fonts
// never reach the clipboard.
func (e *Window) copyStyler() func(dom.Node) engine.CopyStyle {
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

		computed := pipelineStyle(e.pipeline, n)
		if computed == nil {
			return engine.CopyStyle{}
		}

		return copyStyleOf(computed)
	}
}

// copySelectable returns the user-select check a default copy applies, or nil
// when the window has no layout yet.
func (e *Window) copySelectable() func(dom.Node) bool {
	if e.layout == nil {
		return nil
	}

	return e.layout.IsUserSelectable
}

// copyStyleOf maps a resolved style to the formatting a copy carries. Colors
// and fonts are left out on purpose, and the GFX style has no text
// decoration, so underline and strikethrough are never reported.
func copyStyleOf(c *style.Computed) engine.CopyStyle {
	out := engine.CopyStyle{
		Italic: c.FontStyle == style.FontStyleItalic,
		Block:  isBlockDisplay(c.Display),
	}

	if c.FontWeight != 0 && c.FontWeight != style.FontWeightNormal {
		out.FontWeight = int(c.FontWeight)
		out.Bold = c.FontWeight >= style.FontWeightBold
	}

	return out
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
