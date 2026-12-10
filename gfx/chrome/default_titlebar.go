package chrome

import (
	"fmt"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
)

const (
	titleBarHeight   float32 = 38
	titleBarPadX     float32 = 10
	titleBarGap      float32 = 6
	titleBarFontSize float32 = 13
	keyAttr                  = "kite-key"
)

// DefaultTitleBarRenderer is Kite's built-in titlebar frame: a row with the
// leading slot at the start, the center slot or the title in the middle, the
// trailing slot at the end, and the window controls on their side. Embed it
// and override only the methods that should differ.
type DefaultTitleBarRenderer struct{}

var _ TitleBarRenderer = (*DefaultTitleBarRenderer)(nil)

// CreateTitleBar builds the bar.
func (r *DefaultTitleBarRenderer) CreateTitleBar(p TitleBarFaceProps) dom.Element {
	bar := element.NewView(p.Env.Document)
	bar.SetID("kite-titlebar")
	bar.SetStyle(DefaultTitleBarStyle(p))
	bar.AppendChild(group(p, groupStyle(titleBarGap, style.JustifyStart).Flex(1, 1, style.Px(0))))
	bar.AppendChild(group(p, groupStyle(0, style.JustifyCenter).Flex(0, 1, style.Auto)))
	bar.AppendChild(group(p, groupStyle(titleBarGap, style.JustifyEnd).Flex(1, 1, style.Px(0))))
	r.UpdateTitleBar(bar, p)
	return bar
}

// UpdateTitleBar refreshes the bar after its props changed. It only rebuilds
// the part of the bar whose contents changed, so slot elements stay mounted.
func (*DefaultTitleBarRenderer) UpdateTitleBar(el dom.Element, p TitleBarFaceProps) {
	bar, ok := el.(*element.ViewElement)
	if !ok {
		return
	}
	bar.SetStyle(DefaultTitleBarStyle(p))
	var groups []dom.Element
	for n := range bar.ChildNodes() {
		if g, ok := n.(dom.Element); ok {
			groups = append(groups, g)
		}
	}
	if len(groups) != 3 {
		return
	}
	fill(groups[0], startKey(p), func(g dom.Element) { fillStart(g, p) })
	fill(groups[1], centerKey(p), func(g dom.Element) { fillCenter(g, p) })
	fill(groups[2], endKey(p), func(g dom.Element) { fillEnd(g, p) })
}

// DefaultTitleBarStyle returns the style [DefaultTitleBarRenderer] gives the
// bar, so custom bars can start from the built-in look.
func DefaultTitleBarStyle(p TitleBarFaceProps) style.Style {
	pal := paletteOf(p.Env)
	s := style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexRow).
		AlignItems(style.AlignCenter).
		JustifyContent(style.JustifyBetween).
		Flex(0, 0, style.Auto).
		Width(style.Pct(100)).
		Height(style.Px(max(titleBarHeight, p.SafeInset.Top))).
		Padding(0, titleBarPadX).
		Background(pal.BarBg).
		Color(titleInk(p)).
		Border(style.Border{Widths: style.Edges{Bottom: 1}, Color: pal.BarBorder})
	if p.Controls != nil && p.Env.Traits.TitleBarChrome == platform.TitleBarChromeWindows {
		s = s.PaddingRight(0)
	}
	return s
}

// titleInk is the ink of the title: dimmed while the window is inactive.
func titleInk(p TitleBarFaceProps) style.Color {
	ink := paletteOf(p.Env).Text
	if !p.State.Focused {
		ink.A = uint8(uint16(ink.A) * 6 / 10)
	}
	return ink
}

func groupStyle(gap float32, justify style.Justify) style.Style {
	return style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexRow).
		AlignItems(style.AlignCenter).
		JustifyContent(justify).
		MinWidth(style.Px(0)).
		Gap(gap)
}

func group(p TitleBarFaceProps, s style.Style) dom.Element {
	g := element.NewView(p.Env.Document)
	g.SetStyle(s)
	return g
}

// fill rebuilds g with fn when key differs from the key g was last built for.
func fill(g dom.Element, key string, fn func(dom.Element)) {
	if have, _ := g.Attribute(keyAttr); have == key {
		return
	}
	for c := g.FirstChild(); c != nil; c = g.FirstChild() {
		g.RemoveChild(c)
	}
	g.SetAttribute(keyAttr, key)
	fn(g)
}

func ident(el dom.Element) string {
	if el == nil {
		return "-"
	}
	return fmt.Sprintf("%p", el)
}

func spacer(p TitleBarFaceProps) float32 {
	if p.ControlsSide != SideLeading || p.Controls != nil {
		return 0
	}
	return max(0, p.SafeInset.Left-titleBarPadX)
}

func startKey(p TitleBarFaceProps) string {
	controls := "-"
	if p.ControlsSide == SideLeading {
		controls = ident(p.Controls)
	}
	return fmt.Sprintf("%s|%s|%v", ident(p.Leading), controls, spacer(p))
}

func fillStart(g dom.Element, p TitleBarFaceProps) {
	if w := spacer(p); w > 0 {
		sp := element.NewView(p.Env.Document)
		sp.SetStyle(style.S().Width(style.Px(w)).Height(style.Px(1)).Flex(0, 0, style.Auto))
		g.AppendChild(sp)
	}
	if p.ControlsSide == SideLeading && p.Controls != nil {
		g.AppendChild(p.Controls)
	}
	if p.Leading != nil {
		g.AppendChild(p.Leading)
	}
}

func centerKey(p TitleBarFaceProps) string {
	if p.Center != nil {
		return "center:" + ident(p.Center)
	}
	return fmt.Sprintf("title:%s:%v:%v", p.Title, p.State.Focused, isDark(p.Env))
}

func fillCenter(g dom.Element, p TitleBarFaceProps) {
	if p.Center != nil {
		g.AppendChild(p.Center)
		return
	}
	if p.Title == "" {
		return
	}
	title := element.NewText(p.Env.Document)
	title.SetID("kite-titlebar-title")
	title.SetStyle(style.S().
		FontSize(titleBarFontSize).
		FontWeight(style.FontWeightSemiBold).
		Color(titleInk(p)).
		WhiteSpace(style.WhiteSpaceNoWrap))
	title.AppendChild(element.NewTextNode(p.Env.Document, p.Title))
	g.AppendChild(title)
}

func endKey(p TitleBarFaceProps) string {
	controls := "-"
	if p.ControlsSide == SideTrailing {
		controls = ident(p.Controls)
	}
	return ident(p.Trailing) + "|" + controls
}

func fillEnd(g dom.Element, p TitleBarFaceProps) {
	if p.Trailing != nil {
		g.AppendChild(p.Trailing)
	}
	if p.ControlsSide == SideTrailing && p.Controls != nil {
		g.AppendChild(p.Controls)
	}
}
