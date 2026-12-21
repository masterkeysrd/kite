package term

import (
	"github.com/masterkeysrd/kite/core/dom"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/render"
	"github.com/masterkeysrd/kite/internal/styler"
	"github.com/masterkeysrd/kite/internal/validity"
	"github.com/masterkeysrd/kite/term/style"
)

// StyleSpecOptions configures optional engine hooks for terminal style resolution.
type StyleSpecOptions struct {
	ColorScheme    func() style.ColorScheme
	ForcedPseudo   func(dom.Node) style.PseudoState
	IsFocusVisible func(dom.Node) bool
}

func StyleSpec() styler.Spec[style.Style, style.Computed] {
	return NewStyleSpec(StyleSpecOptions{})
}

func NewStyleSpec(opts StyleSpecOptions) styler.Spec[style.Style, style.Computed] {
	return styler.Spec[style.Style, style.Computed]{
		Defaults: style.DefaultStyle(),
		Root:     style.DefaultStyle(),
		Inherit:  inheritStyle,
		ApplyElementDefaults: func(n dom.Node, c style.Computed, parent *style.Computed) style.Computed {
			return applyElementDefaults(n, c, parent, opts)
		},
		ResolveNode: func(ro render.Object, n dom.Node, c style.Computed) style.Computed {
			return resolveStyle(ro, n, c, opts)
		},
		ProjectLayout:      LayoutStyle,
		ProjectInteraction: ProjectInteraction,
		AffectsLayout:      (*style.Computed).AffectsLayout,
		AffectsPaint:       (*style.Computed).AffectsPaint,
	}
}

func inheritStyle(parent *style.Computed) style.Computed {
	c := style.DefaultStyle()
	if parent != nil {
		c.Cursor = parent.Cursor
		c.BorderCollapse = parent.BorderCollapse
		c.Visibility = parent.Visibility
		c.PointerEvents = parent.PointerEvents
	}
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

func applyElementDefaults(n dom.Node, c style.Computed, parent *style.Computed, opts StyleSpecOptions) style.Computed {
	if sp := styledElement(n); sp != nil {
		defaultStyle := sp.DefaultStyle()
		if defaultStyle.HasPseudoRules() {
			defaultStyle = defaultStyle.EvaluatePseudo(computePseudoState(n, internaldom.AsDirtyElement(n), opts))
		}
		c = defaultStyle.Apply(c)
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
		c.BorderCollapse = parent.BorderCollapse
		if c.ListStyleType == style.ListStyleInherit {
			c.ListStyleType = parent.ListStyleType
		}
		// Selection colors propagate as resolved values: an ancestor's
		// PseudoSelection rule paints its descendants unless they declare
		// their own rule (ADR-036).
		c.SelectionForeground = parent.SelectionForeground
		c.SelectionBackground = parent.SelectionBackground
		// Scrollbar visual appearance (colors and custom glyphs) inherits from
		// ancestors while X/Y visibility stays opt-in and non-inherited.
		c.Scrollbar = inheritScrollbarVisuals(c.Scrollbar, parent.Scrollbar)
	}

	return c
}

func inheritScrollbarVisuals(child, parent style.Scrollbar) style.Scrollbar {
	if parent.TrackColor.IsSet() && !child.TrackColor.IsSet() {
		child.TrackColor = parent.TrackColor
	}
	if parent.ThumbColor.IsSet() && !child.ThumbColor.IsSet() {
		child.ThumbColor = parent.ThumbColor
	}
	if parent.ThumbHoverColor.IsSet() && !child.ThumbHoverColor.IsSet() {
		child.ThumbHoverColor = parent.ThumbHoverColor
	}
	if parent.ThumbActiveColor.IsSet() && !child.ThumbActiveColor.IsSet() {
		child.ThumbActiveColor = parent.ThumbActiveColor
	}
	if parent.TrackGlyph.IsSet() && !child.TrackGlyph.IsSet() {
		child.TrackGlyph = parent.TrackGlyph
	}
	if parent.ThumbGlyph.IsSet() && !child.ThumbGlyph.IsSet() {
		child.ThumbGlyph = parent.ThumbGlyph
	}
	return child
}

func resolveStyle(_ render.Object, n dom.Node, c style.Computed, opts StyleSpecOptions) style.Computed {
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
		authorStyle = authorStyle.EvaluateMediaContext(mediaContext(n, opts))
	}
	if authorStyle.HasPseudoRules() {
		authorStyle = authorStyle.EvaluatePseudo(computePseudoState(n, de, opts))
		if authorStyle.HasMediaRules() {
			authorStyle = authorStyle.EvaluateMediaContext(mediaContext(n, opts))
		}
	}
	c = authorStyle.Apply(c)

	// Layer 5: UA-mandated intrinsic style — highest precedence; authors cannot
	// override. Only applied when the element has intrinsic properties set
	// (sparse: most elements return an empty style.S() and Apply is a no-op).
	var intrinsic style.Style
	if sp != nil && !internaldom.IsCustom(n) {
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

	if internaldom.IsClosedPopover(n) || internaldom.IsClosedDialog(n) {
		c.Display = style.DisplayNone
	}

	return c
}

func mediaContext(n dom.Node, opts StyleSpecOptions) style.MediaContext {
	var ctx style.MediaContext
	if host := hostOf(n); host != nil {
		ctx.Viewport = host.ViewportSize()
	}
	if opts.ColorScheme != nil {
		ctx.ColorScheme = opts.ColorScheme()
	}

	return ctx
}

// hostOf returns the host presenting n's document, or nil when n has none.
func hostOf(n dom.Node) dom.Host {
	if n == nil {
		return nil
	}

	doc, ok := n.(dom.Document)
	if !ok {
		doc = n.OwnerDocument()
	}
	if doc == nil {
		return nil
	}

	return doc.Host()
}

// ResolvePseudoState computes the complete active PseudoState bitmask for n,
// including live interaction, focus, semantic element state, and forced states.
func ResolvePseudoState(n dom.Node, opts StyleSpecOptions) style.PseudoState {
	if n == nil || n.Kind() != dom.KindElement {
		return style.PseudoNone
	}
	return computePseudoState(n, internaldom.AsDirtyElement(n), opts)
}

func computePseudoState(n dom.Node, de internaldom.DirtyElement, opts StyleSpecOptions) style.PseudoState {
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

	var outer dom.Node
	if !internaldom.IsUANode(n) {
		if o := internaldom.Outer(n); o != nil && o != n {
			outer = o
		}
	}

	if doc := n.OwnerDocument(); doc != nil {
		resolveFocus := func() {
			cf := doc.ActiveElement()
			if !doc.IsElementFocused(cf) || internaldom.IsUANode(n) {
				return
			}
			isFocused := internaldom.Outer(cf) == internaldom.Outer(n)
			if isFocused {
				ps |= style.PseudoFocus
				ps |= style.PseudoFocusWithin
				if opts.IsFocusVisible == nil || opts.IsFocusVisible(n) {
					ps |= style.PseudoFocusVisible
				}
			} else if n.Contains(cf) || (outer != nil && outer.Contains(cf)) {
				ps |= style.PseudoFocusWithin
			}
		}

		resolveFocus()
	}

	if isDisabledNode(n) || (outer != nil && isDisabledNode(outer)) {
		ps |= style.PseudoDisabled
	}
	if isCheckedNode(n) || (outer != nil && isCheckedNode(outer)) {
		ps |= style.PseudoChecked
	}
	if isIndeterminateNode(n) || (outer != nil && isIndeterminateNode(outer)) {
		ps |= style.PseudoIndeterminate
	}
	if internaldom.IsPopoverNodeOpen(n) {
		ps |= style.PseudoPopoverOpen | style.PseudoOpen
	}
	if internaldom.IsOpenDialog(n) {
		ps |= style.PseudoOpen
	}
	if internaldom.IsModalDialog(n) {
		ps |= style.PseudoModal
	}
	ps |= validityPseudo(n, outer)

	if opts.ForcedPseudo != nil {
		ps |= opts.ForcedPseudo(n)
	}

	return ps
}

// validityPseudo derives :valid, :invalid and :user-invalid for n, or for the
// control that hosts it.
func validityPseudo(n, outer dom.Node) style.PseudoState {
	valid, invalid, userInvalid := validity.Flags(n)
	if outer != nil && !valid && !invalid {
		valid, invalid, userInvalid = validity.Flags(outer)
	}

	var ps style.PseudoState
	if valid {
		ps |= style.PseudoValid
	}
	if invalid {
		ps |= style.PseudoInvalid
	}
	if userInvalid {
		ps |= style.PseudoUserInvalid
	}

	return ps
}

func isDisabledNode(n dom.Node) bool {
	d, ok := n.(dom.Disableable)
	return ok && d.IsDisabled()
}

func isCheckedNode(n dom.Node) bool {
	if c, ok := n.(interface{ Checked() bool }); ok && c.Checked() {
		return true
	}
	if c, ok := n.(interface{ IsChecked() bool }); ok && c.IsChecked() {
		return true
	}
	return false
}

func isIndeterminateNode(n dom.Node) bool {
	ind, ok := n.(interface{ Indeterminate() bool })
	return ok && ind.Indeterminate()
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
