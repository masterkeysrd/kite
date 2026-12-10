package chrome

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/gfx/shell"
)

const (
	buttonIconOnlyWidth float32 = 28
	buttonHeight        float32 = 26
	buttonGlyphSize     float32 = 16
	buttonRadius        float32 = 6
)

// DefaultMenuButtonRenderer is Kite's built-in menu button look: a compact
// toolbar button showing the props' icon, or a hamburger glyph when there is
// none. Embed it and override only the methods that should differ.
type DefaultMenuButtonRenderer struct{}

var _ MenuButtonRenderer = (*DefaultMenuButtonRenderer)(nil)

// CreateButton builds the button.
func (*DefaultMenuButtonRenderer) CreateButton(p MenuButtonProps) dom.Element {
	btn := element.NewButton(p.Env.Document)
	btn.SetID("kite-menubutton")
	btn.SetStyle(DefaultMenuButtonStyle(p))
	fillButton(btn, p)
	return btn
}

// UpdateButton restyles the button after its state changed.
func (*DefaultMenuButtonRenderer) UpdateButton(el dom.Element, p MenuButtonProps) {
	btn, ok := el.(*element.ButtonElement)
	if !ok {
		return
	}
	btn.SetStyle(DefaultMenuButtonStyle(p))
	if have, _ := btn.Attribute("kite-content"); contentKey(p) == have {
		return
	}
	for c := btn.FirstChild(); c != nil; c = btn.FirstChild() {
		btn.RemoveChild(c)
	}
	fillButton(btn, p)
}

func contentKey(p MenuButtonProps) string {
	if p.Icon != nil {
		return "icon:" + p.Label
	}
	return "glyph:" + p.Label
}

// DefaultMenuButtonStyle returns the style [DefaultMenuButtonRenderer] gives
// the button, so custom buttons can start from the built-in look.
func DefaultMenuButtonStyle(p MenuButtonProps) style.Style {
	pal := paletteOf(p.Env)
	hover := pal.HoverStyle
	s := style.S().
		Flex(0, 0, style.Auto).
		Display(style.DisplayFlex).
		AlignItems(style.AlignCenter).
		JustifyContent(style.JustifyCenter).
		Gap(pal.LeftGap).
		Height(style.Px(buttonHeight)).
		Color(pal.Text).
		FontSize(pal.FontSize).
		Border(style.BorderRounded(0, style.Transparent, buttonRadius)).
		Cursor(style.CursorPointer).
		Hover(&hover)
	if p.Open {
		s = s.Merge(pal.FocusStyle)
	}
	if p.Label == "" {
		return s.Width(style.Px(buttonIconOnlyWidth)).Padding(0, 0)
	}
	return s.Padding(0, pal.RowPadRight)
}

func fillButton(btn *element.ButtonElement, p MenuButtonProps) {
	btn.SetAttribute("kite-content", contentKey(p))
	doc := p.Env.Document
	pal := paletteOf(p.Env)
	if p.Icon != nil || p.Label == "" {
		glyph := p.Icon
		size := pal.IconSize
		if glyph == nil {
			ink := pal.Text
			if p.Env.Traits.TranslucentToolbarInk {
				ink.A = 210
			}
			glyph = shell.TintHamburger(ink)
			size = buttonGlyphSize
		}
		img := element.NewImage(doc, glyph)
		img.SetStyle(style.S().Width(style.Px(size)).Height(style.Px(size)))
		btn.AppendChild(img)
	}
	if p.Label != "" {
		btn.AppendChild(element.NewTextNode(doc, p.Label))
	}
}
