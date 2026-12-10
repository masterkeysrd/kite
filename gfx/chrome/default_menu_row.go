package chrome

import (
	"strconv"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/gfx/shell"
)

const (
	rowGap         float32 = 20
	rightSlotGap   float32 = 10
	chevronBoxSize float32 = 11
	chevronSlotW   float32 = 14
	// shortcutSize must match what the shortcut column is measured at.
	shortcutSize = shell.ShortcutFontSize
)

func defaultRow(p MenuItemProps) dom.Element {
	doc := p.Env.Document
	pal := paletteOf(p.Env)
	it := p.Item
	if it.Kind == menu.KindSeparator {
		sep := element.NewView(doc)
		sep.SetRole("separator")
		sep.SetStyle(style.S().
			Height(style.Px(1)).
			Margin(pal.SepMarginV, pal.SepMarginH).
			Background(pal.DividerBg))
		return sep
	}
	row := element.NewButton(doc)
	row.SetDisabled(it.Disabled)
	if it.IsCheckable() {
		row.SetAttribute("aria-checked", strconv.FormatBool(it.Checked))
	}
	if it.ID != "" {
		row.SetID("kite-menu-item-" + it.ID)
	}
	row.SetStyle(defaultRowStyle(p, pal))
	row.AppendChild(rowLeft(doc, p, pal))
	appendRowRight(doc, row, p, pal)
	return row
}

func defaultRowStyle(p MenuItemProps, pal shell.Palette) style.Style {
	padLeft := pal.RowPadRight
	if p.Columns.Checks {
		padLeft = pal.RowPadLeft
	}
	s := style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexRow).
		AlignItems(style.AlignCenter).
		JustifyContent(style.JustifyBetween).
		Gap(rowGap).
		Width(style.Pct(100)).
		Padding(pal.RowPadV, pal.RowPadRight, pal.RowPadV, padLeft).
		FontSize(pal.FontSize).
		Color(pal.Text).
		Border(style.BorderRounded(1, style.Transparent, pal.RowRadius)).
		Cursor(style.CursorPointer)
	switch {
	case p.State.Has(MenuItemDisabled):
		return s.Color(pal.DisabledInk).Cursor(style.CursorDefault)
	case p.State.Has(MenuItemOpen):
		return s.Merge(pal.FocusStyle)
	case p.State.Has(MenuItemHighlighted):
		return s.Merge(pal.HoverStyle)
	}
	return s
}

func rowLeft(doc dom.Document, p MenuItemProps, pal shell.Palette) dom.Element {
	it := p.Item
	left := element.NewView(doc)
	left.SetStyle(style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexRow).
		AlignItems(style.AlignCenter).
		Flex(1, 0, style.Auto).
		Gap(pal.LeftGap))
	if p.Columns.Checks {
		left.AppendChild(checkSlot(doc, p, pal))
	}
	if p.Columns.Icons {
		left.AppendChild(iconSlot(doc, p, pal))
	}
	label := element.NewText(doc, it.Label)
	label.SetStyle(style.S().WhiteSpace(style.WhiteSpaceNoWrap))
	left.AppendChild(label)
	return left
}

func checkSlot(doc dom.Document, p MenuItemProps, pal shell.Palette) dom.Element {
	it := p.Item
	slot := element.NewView(doc)
	slot.SetStyle(shell.CheckSlotStyle(it.IsCheckable(), it.Checked, it.Disabled, pal))
	if it.Checked {
		img := element.NewImage(doc, shell.CheckIcon(it.Disabled, pal))
		img.SetStyle(style.S().Width(style.Px(chevronBoxSize)).Height(style.Px(chevronBoxSize)))
		slot.AppendChild(img)
	}
	return slot
}

func iconSlot(doc dom.Document, p MenuItemProps, pal shell.Palette) dom.Element {
	size := style.S().Width(style.Px(pal.IconSize)).Height(style.Px(pal.IconSize))
	if img := shell.MenuIconImage(p.Item.Icon, p.Item.Disabled, pal); img != nil {
		icon := element.NewImage(doc, img)
		icon.SetStyle(size)
		return icon
	}
	spacer := element.NewView(doc)
	spacer.SetStyle(size)
	return spacer
}

func shortcutText(doc dom.Document, p MenuItemProps, pal shell.Palette) dom.Element {
	if p.Shortcut == "" || p.Item.Kind == menu.KindSubmenu {
		return nil
	}
	sc := element.NewText(doc, p.Shortcut)
	sc.SetStyle(style.S().Color(pal.ShortcutInk).FontSize(shortcutSize))
	return sc
}

func chevron(doc dom.Document, p MenuItemProps, pal shell.Palette) dom.Element {
	arrow := element.NewImage(doc, shell.ChevronIcon(p.Item.Disabled, pal))
	arrow.SetStyle(style.S().Width(style.Px(chevronBoxSize)).Height(style.Px(chevronBoxSize)))
	return arrow
}

func appendRowRight(
	doc dom.Document,
	row *element.ButtonElement,
	p MenuItemProps,
	pal shell.Palette,
) {
	cols := p.Columns
	if pal.SeparateChevronCol && (cols.ShortcutWidth > 0 || cols.Submenus) {
		row.AppendChild(rowRightSplit(doc, p, pal))
		return
	}
	if cols.RightWidth <= 0 {
		return
	}
	right := element.NewView(doc)
	rs := style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexRow).
		AlignItems(style.AlignCenter).
		MinWidth(style.Px(cols.RightWidth)).
		WhiteSpace(style.WhiteSpaceNoWrap)
	switch {
	case p.Item.Kind == menu.KindSubmenu:
		rs = rs.JustifyContent(style.JustifyEnd)
		right.AppendChild(chevron(doc, p, pal))
	case p.Item.Shortcut != "":
		rs = rs.JustifyContent(style.JustifyStart)
		if sc := shortcutText(doc, p, pal); sc != nil {
			right.AppendChild(sc)
		}
	}
	right.SetStyle(rs)
	row.AppendChild(right)
}

func rowRightSplit(doc dom.Document, p MenuItemProps, pal shell.Palette) dom.Element {
	cols := p.Columns
	right := element.NewView(doc)
	right.SetStyle(style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexRow).
		AlignItems(style.AlignCenter).
		Gap(rightSlotGap))
	if cols.ShortcutWidth > 0 {
		slot := element.NewView(doc)
		slot.SetStyle(style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexRow).
			AlignItems(style.AlignCenter).
			JustifyContent(style.JustifyEnd).
			MinWidth(style.Px(cols.ShortcutWidth)).
			WhiteSpace(style.WhiteSpaceNoWrap))
		if sc := shortcutText(doc, p, pal); sc != nil {
			slot.AppendChild(sc)
		}
		right.AppendChild(slot)
	}
	if cols.Submenus {
		slot := element.NewView(doc)
		slot.SetStyle(style.S().
			Display(style.DisplayFlex).
			AlignItems(style.AlignCenter).
			JustifyContent(style.JustifyEnd).
			Width(style.Px(chevronSlotW)))
		if p.Item.Kind == menu.KindSubmenu {
			slot.AppendChild(chevron(doc, p, pal))
		}
		right.AppendChild(slot)
	}
	return right
}
