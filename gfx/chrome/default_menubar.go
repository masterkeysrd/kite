package chrome

import (
	"strconv"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
)

// DefaultMenuBarRenderer is Kite's built-in menu bar look, styled from the
// theme and the platform Traits. Embed it and override only some methods:
// its CreateBar and UpdateBar build entries through
// [MenuBarProps.Controller], so overriding only CreateBarItem restyles the
// entries of the default bar.
type DefaultMenuBarRenderer struct{}

var _ MenuBarRenderer = (*DefaultMenuBarRenderer)(nil)

// CreateBar builds the strip: a row holding one entry per item.
func (*DefaultMenuBarRenderer) CreateBar(p MenuBarProps) dom.Element {
	bar := element.NewView(p.Env.Document)
	bar.SetRole("menubar")
	bar.SetID("kite-menubar")
	bar.SetStyle(DefaultMenuBarStyle(p))
	fillBar(bar, p)
	return bar
}

// UpdateBar rebuilds the entries of a strip built by
// [DefaultMenuBarRenderer.CreateBar].
func (*DefaultMenuBarRenderer) UpdateBar(el dom.Element, p MenuBarProps) {
	bar, ok := el.(*element.ViewElement)
	if !ok {
		return
	}
	bar.SetStyle(DefaultMenuBarStyle(p))
	for c := bar.FirstChild(); c != nil; c = bar.FirstChild() {
		bar.RemoveChild(c)
	}
	fillBar(bar, p)
}

func fillBar(bar *element.ViewElement, p MenuBarProps) {
	for i := range p.Items {
		if entry := p.Controller.CreateBarItem(i); entry != nil {
			bar.AppendChild(entry)
		}
	}
}

// CreateBarItem builds one entry, or a separator for separator items.
func (*DefaultMenuBarRenderer) CreateBarItem(p MenuBarItemProps) dom.Element {
	doc := p.Env.Document
	if p.Item.Kind == menu.KindSeparator {
		pal := paletteOf(p.Env)
		sep := element.NewView(doc)
		sep.SetStyle(style.S().
			Width(style.Px(1)).
			Height(style.Px(pal.FontSize)).
			Margin(0, pal.ItemGap).
			Background(pal.DividerBg))
		return sep
	}
	entry := element.NewButton(doc)
	entry.SetDisabled(p.State.Has(MenuBarItemDisabled))
	if p.Item.ID != "" {
		entry.SetID("kite-menubar-item-" + p.Item.ID)
	} else {
		entry.SetID("kite-menubar-entry-" + strconv.Itoa(p.Index))
	}
	entry.SetStyle(defaultBarItemStyle(p))
	appendBarLabel(doc, entry, p)
	return entry
}

// UpdateBarItem restyles an entry after its state changed.
func (*DefaultMenuBarRenderer) UpdateBarItem(el dom.Element, p MenuBarItemProps) {
	entry, ok := el.(*element.ButtonElement)
	if !ok {
		return
	}
	entry.SetDisabled(p.State.Has(MenuBarItemDisabled))
	entry.SetStyle(defaultBarItemStyle(p))
	if have, _ := entry.Attribute("kite-label"); barLabelKey(p) == have {
		return
	}
	for c := entry.FirstChild(); c != nil; c = entry.FirstChild() {
		entry.RemoveChild(c)
	}
	appendBarLabel(p.Env.Document, entry, p)
}

func barLabelKey(p MenuBarItemProps) string {
	if p.ShowAccessKey && p.AccessKeyIndex >= 0 {
		return "key:" + p.Label
	}
	return "plain:" + p.Label
}

// DefaultMenuBarStyle returns the style [DefaultMenuBarRenderer] gives the
// strip, so custom bars can start from the built-in look.
func DefaultMenuBarStyle(p MenuBarProps) style.Style {
	pal := paletteOf(p.Env)
	return style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexRow).
		AlignItems(style.AlignCenter).
		Gap(pal.ItemGap).
		Width(style.Pct(100)).
		Padding(pal.ItemGap+2, pal.RowPadRight).
		Background(pal.BarBg).
		Color(pal.Text).
		Border(style.Border{
			Widths: style.Edges{Bottom: 1},
			Color:  pal.BarBorder,
		})
}

// DefaultMenuBarItemStyle returns the style [DefaultMenuBarRenderer] gives an
// entry in its current state, so custom entries can start from the built-in
// look.
func DefaultMenuBarItemStyle(p MenuBarItemProps) style.Style {
	return defaultBarItemStyle(p)
}

func defaultBarItemStyle(p MenuBarItemProps) style.Style {
	pal := paletteOf(p.Env)
	hover := pal.HoverStyle
	s := style.S().
		Padding(pal.RowPadV+1, pal.RowPadRight).
		Color(pal.Text).
		FontSize(pal.FontSize).
		Border(style.BorderRounded(1, style.Transparent, pal.RowRadius)).
		Cursor(style.CursorPointer).
		Hover(&hover)
	switch {
	case p.State.Has(MenuBarItemDisabled):
		return s.Color(pal.DisabledInk).Cursor(style.CursorDefault)
	case p.State.Has(MenuBarItemOpen), p.State.Has(MenuBarItemFocused):
		return s.Merge(pal.FocusStyle)
	}
	return s
}

func appendBarLabel(doc dom.Document, entry *element.ButtonElement, p MenuBarItemProps) {
	entry.SetAttribute("kite-label", barLabelKey(p))
	runes := []rune(p.Label)
	if !p.ShowAccessKey || p.AccessKeyIndex < 0 || p.AccessKeyIndex >= len(runes) {
		entry.AppendChild(element.NewTextNode(doc, p.Label))
		return
	}
	at := p.AccessKeyIndex
	entry.AppendChild(element.NewTextNode(doc, string(runes[:at])))
	key := element.NewText(doc, string(runes[at]))
	key.SetStyle(style.S().Border(style.Border{
		Widths: style.Edges{Bottom: 1},
		Color:  paletteOf(p.Env).Text,
	}))
	entry.AppendChild(key)
	entry.AppendChild(element.NewTextNode(doc, string(runes[at+1:])))
}
