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
	IsHovered(dom.Node) bool
	IsActive(dom.Node) bool
}

func NewStyleSpec(state InteractionState) styler.Spec[style.Style, style.Computed] {
	return styler.Spec[style.Style, style.Computed]{
		Defaults:             style.DefaultStyle(),
		Root:                 style.DefaultStyle(),
		Inherit:              inherit,
		ApplyElementDefaults: elementDefaults,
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

func elementDefaults(n dom.Node, c style.Computed, _ *style.Computed) style.Computed {
	if el := styled(n); el != nil {
		return el.DefaultStyle().Apply(c)
	}
	return c
}

func resolve(n dom.Node, c style.Computed, state InteractionState) style.Computed {
	outer := internalDOM.Outer(n)
	if el := styled(n); el != nil {
		defaultStyle := el.DefaultStyle()
		defaultFocus := defaultStyle.FocusOpt().Value()
		defaultFocusVisible := defaultStyle.FocusVisibleOpt().Value()
		if state != nil {
			if defaultFocus != nil && state.IsFocused(n) {
				c = defaultFocus.Apply(c)
			}
			if defaultFocusVisible != nil && state.IsFocusVisible(n) {
				c = defaultFocusVisible.Apply(c)
			}
		}
		s := el.RawStyle()
		c = s.Apply(c)
		hover, focus, focusVisible := s.HoverOpt().Value(), s.FocusOpt().Value(), s.FocusVisibleOpt().Value()
		active, disabled := s.ActiveOpt().Value(), s.DisabledOpt().Value()
		if dirty := internalDOM.AsDirtyElement(n); dirty != nil {
			dirty.SetConditionalStyle(defaultFocus != nil || defaultFocusVisible != nil || hover != nil || focus != nil || focusVisible != nil || active != nil || disabled != nil)
		}
		if state != nil {
			if hover != nil && state.IsHovered(n) {
				c = hover.Apply(c)
			}
			if focus != nil && state.IsFocused(n) {
				c = focus.Apply(c)
			}
			if focusVisible != nil && state.IsFocusVisible(n) {
				c = focusVisible.Apply(c)
			}
			if active != nil && state.IsActive(n) {
				c = active.Apply(c)
			}
		}
		dis, ok := n.(dom.Disableable)
		if !ok {
			dis, ok = outer.(dom.Disableable)
		}
		if disabled != nil && ok && dis.IsDisabled() {
			c = disabled.Apply(c)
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
		c = el.IntrinsicStyle().Apply(c)
	}
	hidden, ok := n.(interface{ IsHidden() bool })
	if !ok {
		hidden, ok = outer.(interface{ IsHidden() bool })
	}
	if ok && hidden.IsHidden() {
		c.Display = style.DisplayNone
	}
	return c
}
