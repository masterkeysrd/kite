package gfx

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/gfx/style"
	internalDOM "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/render"
	"github.com/masterkeysrd/kite/internal/styler"
)

type InteractionState interface {
	IsFocused(dom.Node) bool
	IsFocusVisible(dom.Node) bool
	IsFocusWithin(dom.Node) bool
	IsHovered(dom.Node) bool
	IsActive(dom.Node) bool
}

// ForcedPseudoProvider is an optional interface implemented by an
// InteractionState to supply DevTools-forced pseudo-state flags for a node.
type ForcedPseudoProvider interface {
	ForcedPseudo(dom.Node) style.PseudoState
}

// MediaContextProvider is an optional interface implemented by an
// InteractionState to supply the host viewport and color scheme for @media
// rule evaluation.
type MediaContextProvider interface {
	MediaContext() style.MediaContext
}

func NewStyleSpec(state InteractionState) styler.Spec[style.Style, style.Computed] {
	return styler.Spec[style.Style, style.Computed]{
		Defaults: style.DefaultStyle(),
		Root:     style.DefaultStyle(),
		Inherit:  inherit,
		ResolveNode: func(_ render.Object, n dom.Node, c style.Computed) style.Computed {
			return resolve(n, c, state)
		},
		ProjectLayout: LayoutStyle,
		AffectsLayout: AffectsLayout,
		AffectsPaint:  AffectsPaint,
	}
}

func AffectsLayout(old, next *style.Computed) bool { return old.AffectsLayout(next) }
func AffectsPaint(old, next *style.Computed) bool  { return old.AffectsPaint(next) }
func inherit(p *style.Computed) style.Computed {
	c := style.DefaultStyle()
	if p != nil {
		c.Color = p.Color
		c.FontFamily = p.FontFamily
		c.FontSize = p.FontSize
		c.FontWeight = p.FontWeight
		c.FontStyle = p.FontStyle
		c.LineHeight = p.LineHeight
		c.TextAlign = p.TextAlign
		c.TextWrap = p.TextWrap
		c.WhiteSpace = p.WhiteSpace
		c.WordBreak = p.WordBreak
		c.OverflowWrap = p.OverflowWrap
		c.ListStyleType = p.ListStyleType
		c.Cursor = p.Cursor
		c.SelectionBackground = p.SelectionBackground
		c.Scrollbar = p.Scrollbar
		c.BorderCollapse = p.BorderCollapse
	}
	return c
}

func styled(n dom.Node) style.StyledElement {
	if el, ok := n.(style.StyledElement); ok {
		return el
	}
	el, _ := internalDOM.Outer(n).(style.StyledElement)
	return el
}

// HasMediaRules reports whether n carries conditional @media rules on either
// its author style or its element default style.
func HasMediaRules(n dom.Node) bool {
	el := styled(n)
	return el != nil && (el.RawStyle().HasMediaRules() || el.DefaultStyle().HasMediaRules())
}

func mediaContext(n dom.Node, state InteractionState) style.MediaContext {
	if mp, ok := state.(MediaContextProvider); ok {
		return mp.MediaContext()
	}
	var ctx style.MediaContext
	if n == nil {
		return ctx
	}
	doc := n.OwnerDocument()
	if doc == nil {
		return ctx
	}
	if layout := dom.LayoutOf(doc); layout != nil {
		ctx.Viewport = layout.ViewportSize()
		if provider, ok := layout.(interface{ ColorScheme() style.ColorScheme }); ok {
			ctx.ColorScheme = provider.ColorScheme()
		}
	}
	if ctx.ColorScheme == style.ColorSchemeUnknown {
		if provider, ok := dom.HostAs[interface{ ColorScheme() style.ColorScheme }](doc); ok {
			ctx.ColorScheme = provider.ColorScheme()
		}
	}
	return ctx
}

func hasPseudoRules(s style.Style) bool {
	return s.HoverOpt().Value() != nil ||
		s.FocusWithinOpt().Value() != nil ||
		s.FocusOpt().Value() != nil ||
		s.FocusVisibleOpt().Value() != nil ||
		s.ActiveOpt().Value() != nil ||
		s.CheckedOpt().Value() != nil ||
		s.IndeterminateOpt().Value() != nil ||
		s.DisabledOpt().Value() != nil
}

// ResolvePseudoState computes the complete active PseudoState bitmask for n
// from live interaction state, semantic element state, and any DevTools-forced
// pseudo-states.
func ResolvePseudoState(n dom.Node, state InteractionState) style.PseudoState {
	if n == nil || n.Kind() != dom.KindElement {
		return style.PseudoNone
	}
	var ps style.PseudoState

	applyInteractionState := func() {
		if state.IsHovered(n) {
			ps |= style.PseudoHover
		}
		if state.IsFocusWithin(n) {
			ps |= style.PseudoFocusWithin
		}
		if state.IsFocused(n) {
			ps |= style.PseudoFocus
		}
		if state.IsFocusVisible(n) {
			ps |= style.PseudoFocusVisible
		}
		if state.IsActive(n) {
			ps |= style.PseudoActive
		}
		if fp, ok := state.(ForcedPseudoProvider); ok {
			ps |= fp.ForcedPseudo(n)
		}
	}

	if state != nil {
		applyInteractionState()
	}

	var outer dom.Node
	if !internalDOM.IsUANode(n) {
		if o := internalDOM.Outer(n); o != nil && o != n {
			outer = o
		}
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

type mediaScope struct {
	node  dom.Node
	state InteractionState
}

func applyPseudo(
	s style.Style,
	c style.Computed,
	ps style.PseudoState,
	scope mediaScope,
) style.Computed {
	if ps == style.PseudoNone {
		return c
	}
	if ps&style.PseudoHover != 0 {
		if rule := scope.resolve(s.HoverOpt().Value()); rule != nil {
			c = rule.Apply(c)
		}
	}
	if ps&style.PseudoFocusWithin != 0 {
		if rule := scope.resolve(s.FocusWithinOpt().Value()); rule != nil {
			c = rule.Apply(c)
		}
	}
	if ps&style.PseudoFocus != 0 {
		if rule := scope.resolve(s.FocusOpt().Value()); rule != nil {
			c = rule.Apply(c)
		}
	}
	if ps&style.PseudoFocusVisible != 0 {
		if rule := scope.resolve(s.FocusVisibleOpt().Value()); rule != nil {
			c = rule.Apply(c)
		}
	}
	if ps&style.PseudoActive != 0 {
		if rule := scope.resolve(s.ActiveOpt().Value()); rule != nil {
			c = rule.Apply(c)
		}
	}
	if ps&style.PseudoChecked != 0 {
		if rule := scope.resolve(s.CheckedOpt().Value()); rule != nil {
			c = rule.Apply(c)
		}
	}
	if ps&style.PseudoIndeterminate != 0 {
		if rule := scope.resolve(s.IndeterminateOpt().Value()); rule != nil {
			c = rule.Apply(c)
		}
	}
	if ps&style.PseudoDisabled != 0 {
		if rule := scope.resolve(s.DisabledOpt().Value()); rule != nil {
			c = rule.Apply(c)
		}
	}
	return c
}

func (m mediaScope) resolve(rule *style.Style) *style.Style {
	if rule == nil || !rule.HasMediaRules() {
		return rule
	}
	evaluated := rule.EvaluateMediaContext(mediaContext(m.node, m.state))
	return &evaluated
}

func resolve(n dom.Node, c style.Computed, state InteractionState) style.Computed {
	outer := internalDOM.Outer(n)

	applyElementStyle := func() {
		el := styled(n)
		if el == nil {
			return
		}
		defaultStyle := el.DefaultStyle()
		s := el.RawStyle()
		defaultHasMedia := defaultStyle.HasMediaRules()
		rawHasMedia := s.HasMediaRules()
		if defaultHasMedia || rawHasMedia {
			mctx := mediaContext(n, state)
			if defaultHasMedia {
				defaultStyle = defaultStyle.EvaluateMediaContext(mctx)
			}
			if rawHasMedia {
				s = s.EvaluateMediaContext(mctx)
			}
		}
		defaultHasPseudo := hasPseudoRules(defaultStyle)
		rawHasPseudo := hasPseudoRules(s)
		conditional := defaultHasPseudo || rawHasPseudo || defaultHasMedia || rawHasMedia
		if dirty := internalDOM.AsDirtyElement(n); dirty != nil {
			dirty.SetConditionalStyle(conditional)
		}
		var ps style.PseudoState
		if defaultHasPseudo || rawHasPseudo {
			ps = ResolvePseudoState(n, state)
		}
		scope := mediaScope{node: n, state: state}
		c = defaultStyle.Apply(c)
		if defaultHasPseudo {
			c = applyPseudo(defaultStyle, c, ps, scope)
		}
		c = s.Apply(c)
		if rawHasPseudo {
			c = applyPseudo(s, c, ps, scope)
		}
		// Selection rules are range-scoped (ADR-036): they are not part of
		// the interaction-state applies above. Only Background is honored —
		// GFX highlights are painted as translucent quads and keep the
		// element's own text color.
		if rule := s.SelectionOpt().Value(); rule != nil {
			if bg := rule.BackgroundOpt(); bg.IsSet() {
				c.SelectionBackground = bg.Value()
			}
		}
		if !internalDOM.IsCustom(n) {
			c = el.IntrinsicStyle().Apply(c)
		}
	}

	applyElementStyle()
	hidden, ok := n.(interface{ IsHidden() bool })
	if !ok {
		hidden, ok = outer.(interface{ IsHidden() bool })
	}
	if ok && hidden.IsHidden() {
		c.Display = style.DisplayNone
	}
	return c
}
