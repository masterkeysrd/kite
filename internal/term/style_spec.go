package term

import (
	"github.com/masterkeysrd/kite/core/dom"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/render"
	"github.com/masterkeysrd/kite/internal/styler"
	"github.com/masterkeysrd/kite/term/style"
)

func StyleSpec() styler.Spec[style.Style, style.Computed] {
	return styler.Spec[style.Style, style.Computed]{
		Defaults:             style.DefaultStyle(),
		Root:                 style.Computed{Display: style.DisplayBlock},
		Inherit:              inheritStyle,
		ApplyElementDefaults: applyElementDefaults,
		ResolveNode:          resolveStyle,
		ProjectLayout:        LayoutStyle,
		AffectsLayout:        (*style.Computed).AffectsLayout,
		AffectsPaint:         (*style.Computed).AffectsPaint,
	}
}

func inheritStyle(parent *style.Computed) style.Computed {
	c := style.DefaultStyle()
	c.Cursor = parent.Cursor
	return c
}

func styledElement(n dom.Node) style.StyledElement {
	sp, ok := n.(style.StyledElement)
	if !ok {
		sp, _ = internaldom.Outer(n).(style.StyledElement)
	}
	return sp
}

func HasMediaRules(n dom.Node) bool {
	sp := styledElement(n)
	return sp != nil && sp.RawStyle().HasMediaRules()
}

func applyElementDefaults(n dom.Node, c style.Computed, parent *style.Computed) style.Computed {
	if sp := styledElement(n); sp != nil {
		c = sp.DefaultStyle().Apply(c)
	}

	// Layer 3: overlay inheritable fields from parent (mirrors Inheritable()).
	if parent != nil {
		c.Foreground = parent.Foreground
		c.Bold = parent.Bold
		c.Italic = parent.Italic
		c.Underline = parent.Underline
		c.Strikethrough = parent.Strikethrough
		c.TextWrap = parent.TextWrap
		c.TextAlign = parent.TextAlign
		c.TextOverflow = parent.TextOverflow
		c.WhiteSpace = parent.WhiteSpace
		c.WordBreak = parent.WordBreak
		c.OverflowWrap = parent.OverflowWrap
		if c.ListStyleType == style.ListStyleInherit {
			c.ListStyleType = parent.ListStyleType
		}
		// Selection colors propagate as resolved values: an ancestor's
		// PseudoSelection rule paints its descendants unless they declare
		// their own rule (ADR-036).
		c.SelectionForeground = parent.SelectionForeground
		c.SelectionBackground = parent.SelectionBackground
	}

	return c
}

func resolveStyle(_ render.Object, n dom.Node, c style.Computed) style.Computed {
	sp := styledElement(n)
	de := internaldom.AsDirtyElement(n)
	// Layer 4: element's own author-set style — Optional fields only when IsSet.
	var authorStyle style.Style
	if sp != nil {
		authorStyle = sp.RawStyle()
	}
	if de != nil {
		conditionalDefaults := sp != nil && sp.DefaultStyle().HasPseudoRules()
		de.SetConditionalStyle(conditionalDefaults || authorStyle.HasPseudoRules() || authorStyle.HasMediaRules())
	}
	if authorStyle.HasMediaRules() {
		var ctx style.MediaContext
		if doc := n.OwnerDocument(); doc != nil {
			if view := doc.DefaultView(); view != nil {
				ctx.Viewport = view.ViewportSize()
				if provider, ok := view.(interface{ ColorScheme() style.ColorScheme }); ok {
					ctx.ColorScheme = provider.ColorScheme()
				}
			}
		}
		authorStyle = authorStyle.EvaluateMediaContext(ctx)
	}
	if authorStyle.HasPseudoRules() {
		authorStyle = authorStyle.EvaluatePseudo(computePseudoState(n, de))
	}
	c = authorStyle.Apply(c)

	// Layer 5: UA-mandated intrinsic style — highest precedence; authors cannot
	// override. Only applied when the element has intrinsic properties set
	// (sparse: most elements return an empty style.S() and Apply is a no-op).
	var intrinsic style.Style
	if sp != nil {
		intrinsic = sp.IntrinsicStyle()
	}
	c = intrinsic.Apply(c)

	// Selection pseudo-state (ADR-036): PseudoSelection rules are range-scoped
	// and excluded from the EvaluatePseudo pass above. Only Foreground and
	// Background of the rule are honored, resolving into the selection color
	// pair consumed by the paint pass.
	if sp != nil {
		if rule, ok := sp.RawStyle().SelectionRuleOpt().Get(); ok {
			if fg := rule.ForegroundOpt(); fg.IsSet() {
				c.SelectionForeground = fg.Value()
			}
			if bg := rule.BackgroundOpt(); bg.IsSet() {
				c.SelectionBackground = bg.Value()
			}
		}
	}

	// Apply sensible TUI defaults for glyphs if explicitly set to true but missing glyphs.
	if c.Scrollbar.X.UnwrapOr(false) || c.Scrollbar.Y.UnwrapOr(false) {
		if !c.Scrollbar.TrackGlyph.IsSet() {
			if c.Scrollbar.Y.UnwrapOr(false) {
				c.Scrollbar.TrackGlyph = style.Some(style.DefaultScrollbarTrackVertical)
			} else {
				c.Scrollbar.TrackGlyph = style.Some(style.DefaultScrollbarTrackHorizontal)
			}
		}
		if !c.Scrollbar.ThumbGlyph.IsSet() {
			if c.Scrollbar.Y.UnwrapOr(false) {
				c.Scrollbar.ThumbGlyph = style.Some(style.DefaultScrollbarThumbVertical)
			} else {
				c.Scrollbar.ThumbGlyph = style.Some(style.DefaultScrollbarThumbHorizontal)
			}
		}
	}

	return c
}

func computePseudoState(n dom.Node, de internaldom.DirtyElement) style.PseudoState {
	var ps style.PseudoState

	if de != nil {
		if de.IsHovered() {
			ps |= style.PseudoHover
		}
		if de.IsActive() {
			ps |= style.PseudoActive
		}
	} else {
		if hp, ok := n.(interface{ IsHovered() bool }); ok && hp.IsHovered() {
			ps |= style.PseudoHover
		}
		if ap, ok := n.(interface{ IsActive() bool }); ok && ap.IsActive() {
			ps |= style.PseudoActive
		}
	}

	if doc := n.OwnerDocument(); doc != nil {
		if cf := doc.CurrentFocus(); cf != nil && !internaldom.IsUANode(n) {
			et := n.EventTarget()
			if cf == n || (et != nil && (cf == et || cf.EventTarget() == et)) || cf == internaldom.Outer(n) {
				ps |= style.PseudoFocus
			}
		}
	}

	if dis, ok := n.(dom.Disableable); ok && dis.IsDisabled() {
		ps |= style.PseudoDisabled
	} else if outer := internaldom.Outer(n); outer != nil && outer != n {
		if dis, ok := outer.(dom.Disableable); ok && dis.IsDisabled() {
			ps |= style.PseudoDisabled
		}
	}

	return ps
}

func ComputedStyle(ro render.Object) *style.Computed {
	c, _ := ro.Computed().(*style.Computed)
	return c
}

func SetComputedStyle(ro render.Object, c *style.Computed) {
	old := ComputedStyle(ro)
	ro.SetComputed(c)
	if old == nil || old.AffectsLayout(c) {
		ro.SetLayoutStyle(LayoutStyle(c))
	} else if old.AffectsPaint(c) {
		ro.MarkDirty(render.DirtyPaint)
	}
}
