package chrome

import (
	"strconv"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/gfx/shell"
)

// DefaultMenuRenderer is Kite's built-in menu look. Its geometry and inks come
// from the theme and the platform Traits, so one renderer follows the
// conventions of every platform.
//
// Embed it in your own renderer and override only some methods. Its methods
// never call each other directly: faces build rows through
// [MenuFaceProps.Controller], which dispatches to the outermost renderer, so
// overriding only CreateItem changes the rows of the default face.
type DefaultMenuRenderer struct{}

var _ MenuRenderer = (*DefaultMenuRenderer)(nil)

// CreateFace builds a level: a column holding one row per item.
func (*DefaultMenuRenderer) CreateFace(p MenuFaceProps) dom.Element {
	face := element.NewView(p.Env.Document)
	face.SetRole("menu")
	face.SetID(defaultFaceID(p.Level))
	face.SetStyle(defaultFaceStyle(p))
	for i := range p.Items {
		if row := p.Controller.CreateItem(i); row != nil {
			face.AppendChild(row)
		}
	}
	return face
}

// UpdateFace restyles a level built by [DefaultMenuRenderer.CreateFace].
func (*DefaultMenuRenderer) UpdateFace(el dom.Element, p MenuFaceProps) {
	if face, ok := el.(*element.ViewElement); ok {
		face.SetStyle(defaultFaceStyle(p))
	}
}

// CreateItem builds a row, or a separator for separator items.
func (*DefaultMenuRenderer) CreateItem(p MenuItemProps) dom.Element {
	return defaultRow(p)
}

// UpdateItem restyles a row after its state changed.
func (*DefaultMenuRenderer) UpdateItem(el dom.Element, p MenuItemProps) {
	if row, ok := el.(*element.ButtonElement); ok {
		row.SetStyle(defaultRowStyle(p, paletteOf(p.Env)))
	}
}

// DefaultMenuFaceStyle returns the style [DefaultMenuRenderer] gives a level,
// so custom faces can start from the built-in look.
func DefaultMenuFaceStyle(p MenuFaceProps) style.Style { return defaultFaceStyle(p) }

// DefaultMenuItemStyle returns the style [DefaultMenuRenderer] gives a row in
// its current state, so custom rows can start from the built-in look.
func DefaultMenuItemStyle(p MenuItemProps) style.Style {
	return defaultRowStyle(p, paletteOf(p.Env))
}

// DefaultMenuSeparatorStyle returns the style [DefaultMenuRenderer] gives a
// separator row.
func DefaultMenuSeparatorStyle(p MenuItemProps) style.Style {
	pal := paletteOf(p.Env)
	return style.S().
		Height(style.Px(1)).
		Margin(pal.SepMarginV, pal.SepMarginH).
		Background(pal.DividerBg)
}

func defaultFaceID(level int) string {
	if level == 0 {
		return "kite-menu"
	}
	return "kite-menu-" + strconv.Itoa(level)
}

func paletteOf(env MenuEnv) shell.Palette {
	return shell.PaletteFor(env.Traits, env.Theme, env.BackdropActive)
}

func defaultFaceStyle(p MenuFaceProps) style.Style {
	pal := paletteOf(p.Env)
	s := style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		Gap(pal.ItemGap).
		MinWidth(style.Px(pal.MinWidth)).
		Padding(pal.PopupPad).
		Background(pal.PopupBg).
		Color(pal.Text).
		Border(pal.PopupBorder)
	if p.Shadow {
		s = s.BoxShadow(pal.Shadow)
	}
	if p.MaxHeight > 0 {
		s = s.MaxHeight(style.Px(p.MaxHeight)).OverflowY(style.OverflowAuto)
	}
	return s
}
