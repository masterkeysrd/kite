package ui

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/chrome"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/kitex"
)

// KitexTitleBarRenderer is the Kitex twin of [chrome.TitleBarRenderer]:
// TitleBar draws the bar frame. Embed [DefaultKitexTitleBarRenderer] and
// override only what should differ. Wrap it with [KitexTitleBar] to pass it
// where a [chrome.TitleBarRenderer] is expected. The bar is its own Kitex root,
// so hooks inside renderers are safe.
type KitexTitleBarRenderer interface {
	// TitleBar draws the bar. Place the slots of p with [TitleBarSlot] and mark
	// the empty parts with [NewTitleBarCtl].
	TitleBar(p chrome.TitleBarFaceProps) kitex.Node
}

// KitexTitleBar adapts a [KitexTitleBarRenderer] to the imperative
// [chrome.TitleBarRenderer]. The adapter holds r, so it stays comparable and
// can be used in props.
func KitexTitleBar(r KitexTitleBarRenderer) chrome.TitleBarRenderer {
	return &kitexTitleBarAdapter{r: r}
}

type kitexTitleBarAdapter struct {
	r KitexTitleBarRenderer
}

var _ chrome.TitleBarRenderer = (*kitexTitleBarAdapter)(nil)

func (a *kitexTitleBarAdapter) CreateTitleBar(p chrome.TitleBarFaceProps) dom.Element {
	host := adapterHost(p.Env.Document)
	host.SetStyle(style.S().Display(style.DisplayFlex).Width(style.Pct(100)))
	host.root.Render(a.r.TitleBar(p))
	return host
}

func (a *kitexTitleBarAdapter) UpdateTitleBar(el dom.Element, p chrome.TitleBarFaceProps) {
	el.(*adapterBox).root.Render(a.r.TitleBar(p))
}

// TitleBarCtl is the Kitex handle for marking the regions of a titlebar, the
// twin of [chrome.TitleBarRegions] and [chrome.ControlsController]. Each
// method returns the props of a Box, so a renderer sets the rest of the
// props on the result.
type TitleBarCtl struct {
	regions  *chrome.TitleBarRegions
	controls chrome.ControlsController
}

// NewTitleBarCtl returns the handle for the regions of a bar frame.
func NewTitleBarCtl(p chrome.TitleBarFaceProps) TitleBarCtl {
	return TitleBarCtl{regions: p.Regions}
}

// NewControlsCtl returns the handle for the controls of a controls group.
func NewControlsCtl(c chrome.ControlsController) TitleBarCtl {
	return TitleBarCtl{controls: c}
}

// DragRegionProps marks the Box as a drag region: pressing it moves the
// window.
func (c TitleBarCtl) DragRegionProps() BoxProps {
	return BoxProps{Ref: refCallback(func(n kitex.HostNode) {
		if el, ok := n.(dom.Element); ok && c.regions != nil {
			c.regions.MarkDrag(el)
		}
	})}
}

// NoDragProps marks the Box as never starting a window drag.
func (c TitleBarCtl) NoDragProps() BoxProps {
	return BoxProps{Ref: refCallback(func(n kitex.HostNode) {
		if el, ok := n.(dom.Element); ok && c.regions != nil {
			c.regions.MarkNoDrag(el)
		}
	})}
}

// ControlProps binds the Box as the window control of kind: it acts on the
// window when clicked, never starts a drag, and takes part in OS hit testing.
func (c TitleBarCtl) ControlProps(kind chrome.ControlKind) BoxProps {
	return BoxProps{Ref: refCallback(func(n kitex.HostNode) {
		el, ok := n.(dom.Element)
		if !ok {
			return
		}
		switch {
		case c.controls != nil:
			c.controls.BindControl(el, kind)
		case c.regions != nil:
			c.regions.BindControl(el, kind)
		}
	})}
}

type titleBarSlotProps struct {
	Element dom.Element
}

// TitleBarSlot mounts an imperative slot element of a bar frame, such as
// [chrome.TitleBarFaceProps.Leading], inside a Kitex tree. A nil element
// renders nothing.
func TitleBarSlot(el dom.Element) kitex.Node {
	if el == nil {
		return nil
	}
	return titleBarSlot.Props(titleBarSlotProps{Element: el})
}

var titleBarSlot = kitex.FC("TitleBarSlot", func(p titleBarSlotProps) kitex.Node {
	host := kitex.UseRef[*element.BoxElement](nil)
	kitex.UseLayoutEffectCleanup(func() func() {
		parent := host.Current
		if parent == nil {
			return func() {}
		}
		parent.AppendChild(p.Element)
		return func() { parent.RemoveChild(p.Element) }
	}, p.Element)
	return Box(BoxProps{
		Style: style.S().Display(style.DisplayFlex).Flex(0, 0, style.Auto),
		Ref: refCallback(func(n kitex.HostNode) {
			if v, ok := n.(*element.BoxElement); ok {
				host.Current = v
			}
		}),
	})
})

// DefaultKitexTitleBarRenderer is Kite's built-in titlebar frame as a
// [KitexTitleBarRenderer].
type DefaultKitexTitleBarRenderer struct{}

var _ KitexTitleBarRenderer = (*DefaultKitexTitleBarRenderer)(nil)

// TitleBar draws the bar: leading slot, center slot or title, trailing slot
// and the window controls on their side.
func (*DefaultKitexTitleBarRenderer) TitleBar(p chrome.TitleBarFaceProps) kitex.Node {
	start := titleBarGroup(style.JustifyStart, 6, 1)
	middle := titleBarGroup(style.JustifyCenter, 0, 0)
	end := titleBarGroup(style.JustifyEnd, 6, 1)
	leading := p.ControlsSide == chrome.SideLeading
	return Box(BoxProps{ID: "kite-titlebar", Style: chrome.DefaultTitleBarStyle(p)},
		Box(start,
			kitex.If(leading && p.Controls != nil, func() kitex.Node {
				return TitleBarSlot(p.Controls)
			}),
			kitex.If(p.Leading != nil, func() kitex.Node { return TitleBarSlot(p.Leading) }),
		),
		Box(middle,
			kitex.If(p.Center != nil, func() kitex.Node { return TitleBarSlot(p.Center) }),
			kitex.If(p.Center == nil && p.Title != "", func() kitex.Node {
				return Text(TextProps{
					ID: "kite-titlebar-title",
					Style: style.S().
						FontSize(13).
						FontWeight(style.FontWeightSemiBold).
						WhiteSpace(style.WhiteSpaceNoWrap),
				}, kitex.Text(p.Title))
			}),
		),
		Box(end,
			kitex.If(p.Trailing != nil, func() kitex.Node { return TitleBarSlot(p.Trailing) }),
			kitex.If(!leading && p.Controls != nil, func() kitex.Node {
				return TitleBarSlot(p.Controls)
			}),
		),
	)
}

// KitexWindowControlsRenderer is the Kitex twin of
// [chrome.WindowControlsRenderer]: Controls draws the group and Control draws
// one control. Embed [DefaultKitexWindowControlsRenderer] and override only the
// method that should differ. Wrap it with [KitexWindowControls] to pass it
// where a [chrome.WindowControlsRenderer] is expected.
type KitexWindowControlsRenderer interface {
	// Controls draws the group. Build the controls with [WindowControlsItems].
	Controls(p chrome.WindowControlsProps) kitex.Node
	// Control draws one control. The controller binds the Box it renders, so
	// clicks, hit testing and the drag opt-out work without more props.
	Control(p chrome.WindowControlProps) kitex.Node
}

// KitexWindowControls adapts a [KitexWindowControlsRenderer] to the imperative
// [chrome.WindowControlsRenderer]. The adapter holds r, so it stays comparable
// and can be used in props.
func KitexWindowControls(r KitexWindowControlsRenderer) chrome.WindowControlsRenderer {
	return &kitexControlsAdapter{r: r}
}

type kitexControlsAdapter struct {
	r KitexWindowControlsRenderer
}

var _ chrome.WindowControlsRenderer = (*kitexControlsAdapter)(nil)

func (a *kitexControlsAdapter) CreateControls(p chrome.WindowControlsProps) dom.Element {
	host := adapterHost(p.Env.Document)
	host.SetStyle(style.S().Display(style.DisplayFlex).Flex(0, 0, style.Auto))
	host.root.Render(a.r.Controls(p))
	return host
}

func (a *kitexControlsAdapter) UpdateControls(el dom.Element, p chrome.WindowControlsProps) {
	el.(*adapterBox).root.Render(a.r.Controls(p))
}

func (a *kitexControlsAdapter) CreateControl(p chrome.WindowControlProps) dom.Element {
	host := adapterHost(p.Env.Document)
	host.SetStyle(style.S().Display(style.DisplayFlex).Flex(0, 0, style.Auto))
	host.root.Render(a.r.Control(p))
	return host
}

func (a *kitexControlsAdapter) UpdateControl(el dom.Element, p chrome.WindowControlProps) {
	el.(*adapterBox).root.Render(a.r.Control(p))
}

type controlsItemsProps struct {
	Controller chrome.ControlsController
	Kinds      []chrome.ControlKind
}

// WindowControlsItems renders the controls of a group inside a Kitex group.
// Each control is built by the controller of p, so it uses the renderer the
// app passed and is bound to the window actions.
func WindowControlsItems(p chrome.WindowControlsProps) kitex.Node {
	return controlsItems.Props(controlsItemsProps{
		Controller: p.Controller,
		Kinds:      p.Controller.Kinds(),
	})
}

var controlsItems = kitex.FC("WindowControlsItems", func(p controlsItemsProps) kitex.Node {
	return kitex.Map(p.Kinds, func(kind chrome.ControlKind, _ int) kitex.Node {
		return controlsEntry.Props(controlsEntryProps{Controller: p.Controller, Kind: kind})
	})
})

type controlsEntryProps struct {
	Controller chrome.ControlsController
	Kind       chrome.ControlKind
}

var controlsEntry = kitex.FC("WindowControlsEntry", func(p controlsEntryProps) kitex.Node {
	host := kitex.UseRef[*element.BoxElement](nil)
	kitex.UseLayoutEffectCleanup(func() func() {
		parent := host.Current
		if parent == nil {
			return func() {}
		}
		control := p.Controller.CreateControl(p.Kind)
		if control == nil {
			return func() {}
		}
		parent.AppendChild(control)
		return func() { parent.RemoveChild(control) }
	}, p.Controller, p.Kind)
	return Box(BoxProps{
		Style: style.S().Display(style.DisplayFlex).Flex(0, 0, style.Auto),
		Ref: refCallback(func(n kitex.HostNode) {
			if v, ok := n.(*element.BoxElement); ok {
				host.Current = v
			}
		}),
	})
})

// DefaultKitexWindowControlsRenderer is Kite's built-in window controls look
// as a [KitexWindowControlsRenderer].
type DefaultKitexWindowControlsRenderer struct{}

var _ KitexWindowControlsRenderer = (*DefaultKitexWindowControlsRenderer)(nil)

// Controls draws the group: a row holding one control per kind.
func (*DefaultKitexWindowControlsRenderer) Controls(p chrome.WindowControlsProps) kitex.Node {
	return Box(BoxProps{
		ID:    "kite-titlebar-controls",
		Role:  "group",
		Style: chrome.DefaultWindowControlsStyle(p),
	},
		WindowControlsItems(p),
	)
}

// Control draws one control as a button with the built-in look.
func (*DefaultKitexWindowControlsRenderer) Control(p chrome.WindowControlProps) kitex.Node {
	return chromeControlButton(p)
}

func chromeControlButton(p chrome.WindowControlProps) kitex.Node {
	glyph, size := chrome.DefaultWindowControlGlyph(p)
	return Button(ButtonProps{
		ID:    "kite-titlebar-" + p.Kind.String(),
		Style: chrome.DefaultWindowControlStyle(p),
	},
		kitex.If(glyph != nil, func() kitex.Node {
			return Image(ImageProps{
				Source: glyph,
				Style:  style.S().Width(style.Px(size)).Height(style.Px(size)),
			})
		}),
	)
}

// ControlsVisibility says whether a titlebar shows the window controls Kite
// draws.
type ControlsVisibility = chrome.ControlsVisibility

// The [ControlsVisibility] values.
const (
	// ControlsAuto shows the controls whenever Kite draws them.
	ControlsAuto = chrome.ControlsAuto
	// ControlsHidden hides the controls Kite draws.
	ControlsHidden = chrome.ControlsHidden
)

// TitleBarProps configures the [TitleBar] slot.
type TitleBarProps struct {
	// Title is the window title the bar shows where Center is nil.
	Title string
	// Leading, Center and Trailing are the content slots.
	Leading, Center, Trailing kitex.Node
	// Renderer draws the bar frame. Nil uses the built-in look. Wrap a
	// [KitexTitleBarRenderer] with [KitexTitleBar].
	Renderer chrome.TitleBarRenderer
	// Controls draws the window controls Kite owns. Nil uses the built-in
	// look. Wrap a [KitexWindowControlsRenderer] with [KitexWindowControls].
	Controls chrome.WindowControlsRenderer
	// ControlsVisibility hides the controls Kite draws.
	ControlsVisibility ControlsVisibility
}

// titleBarMount is the imperative bar behind one mounted [TitleBar] and the
// hosts of its Kitex slots.
type titleBarMount struct {
	bar                       *chrome.TitleBar
	leading, center, trailing *adapterBox
}

func (m *titleBarMount) slot(
	host **adapterBox,
	doc dom.Document,
	n kitex.Node,
) dom.Element {
	if n == nil {
		if *host != nil {
			(*host).root.Unmount()
			*host = nil
		}
		return nil
	}
	if *host == nil {
		*host = adapterHost(doc)
	}
	(*host).root.Render(n)
	return *host
}

func (m *titleBarMount) options(doc dom.Document, p TitleBarProps) chrome.TitleBarOptions {
	return chrome.TitleBarOptions{
		Title:              p.Title,
		Leading:            m.slot(&m.leading, doc, p.Leading),
		Center:             m.slot(&m.center, doc, p.Center),
		Trailing:           m.slot(&m.trailing, doc, p.Trailing),
		Renderer:           p.Renderer,
		Controls:           p.Controls,
		ControlsVisibility: p.ControlsVisibility,
	}
}

// TitleBar is the titlebar slot of a window whose [TitleBarConfig] gives the
// titlebar area to Kite. It wraps [chrome.TitleBar]: it renders nothing while
// the window keeps the OS titlebar, so apps can always mount it, and an
// [AppMenu] inside it becomes a button. The bar owns dragging, double and
// right presses, the window controls and, for [TitleBarAreaNone], edge
// resizing.
var TitleBar = kitex.FC("TitleBar", func(p TitleBarProps) kitex.Node {
	win := gfx.WindowOf(UseDocument()())
	root := kitex.UseRef[*element.BoxElement](nil)
	mount := kitex.UseRef[*titleBarMount](nil)
	kitex.UseLayoutEffectCleanup(func() func() {
		parent := root.Current
		if parent == nil || win == nil {
			return func() {}
		}
		m := &titleBarMount{}
		doc := win.Document()
		m.bar = chrome.NewTitleBar(win, m.options(doc, p))
		parent.AppendChild(m.bar.Element())
		mount.Current = m
		return func() {
			m.bar.Detach()
			parent.RemoveChild(m.bar.Element())
			mount.Current = nil
		}
	}, win)
	kitex.UseLayoutEffectEveryRender(func() {
		if m := mount.Current; m != nil {
			m.bar.SetOptions(m.options(win.Document(), p))
		}
	})
	return Box(BoxProps{
		Style: style.S().Display(style.DisplayFlex).Width(style.Pct(100)).Flex(0, 0, style.Auto),
		Ref: refCallback(func(n kitex.HostNode) {
			if v, ok := n.(*element.BoxElement); ok {
				root.Current = v
			}
		}),
	})
})

func titleBarGroup(justify style.Justify, gap float32, grow float32) BoxProps {
	return BoxProps{Style: style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexRow).
		AlignItems(style.AlignCenter).
		JustifyContent(justify).
		Flex(grow, 1, style.Auto).
		MinWidth(style.Px(0)).
		Gap(gap)}
}
