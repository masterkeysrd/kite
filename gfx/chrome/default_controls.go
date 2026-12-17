package chrome

import (
	"image"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/gfx/shell"
)

// controlLook is the geometry and fills of one caption button look. The look
// is chosen by the TitleBarChrome trait, never by the OS name.
type controlLook struct {
	width, height float32
	radius        float32
	gap           float32
	rest          style.Color
	hover         style.Color
	closeHover    style.Color
	// circles draws coloured dots without glyphs, as the macOS traffic lights.
	circles bool
}

func controlLookFor(chrome backend.TitleBarChrome, dark bool) controlLook {
	tint := func(lightA, darkA uint8) style.Color {
		if dark {
			return style.RGBA(255, 255, 255, darkA)
		}
		return style.RGBA(0, 0, 0, lightA)
	}
	switch chrome {
	case backend.TitleBarChromeWindows:
		return controlLook{
			width:      46,
			hover:      tint(14, 20),
			closeHover: style.Hex("#c42b1c"),
		}
	case backend.TitleBarChromeKDE:
		return controlLook{
			width: 24, height: 24, radius: 12, gap: 6,
			hover:      tint(18, 24),
			closeHover: style.Hex("#da4453"),
		}
	case backend.TitleBarChromeMacOS:
		return controlLook{width: 12, height: 12, radius: 6, gap: 8, circles: true}
	}
	return controlLook{
		width: 24, height: 24, radius: 12, gap: 8,
		rest:       tint(14, 18),
		hover:      tint(26, 32),
		closeHover: style.Hex("#c42b1c"),
	}
}

func isDark(env MenuEnv) bool { return env.Theme.Scheme == event.ColorSchemeDark }

// trafficLight is the dot colour of a control in the circles look.
func trafficLight(kind ControlKind, focused bool) style.Color {
	if !focused {
		return style.RGBA(128, 128, 128, 90)
	}
	switch kind {
	case ControlClose:
		return style.Hex("#ff5f57")
	case ControlMinimize:
		return style.Hex("#febc2e")
	}
	return style.Hex("#28c840")
}

// DefaultWindowControlsStyle returns the style [DefaultWindowControlsRenderer]
// gives the controls group, so custom groups can start from the built-in look.
func DefaultWindowControlsStyle(p WindowControlsProps) style.Style {
	look := controlLookFor(p.Env.Traits.TitleBarChrome, isDark(p.Env))
	return style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexRow).
		AlignItems(style.AlignCenter).
		Flex(0, 0, style.Auto).
		Gap(look.gap)
}

// DefaultWindowControlStyle returns the style [DefaultWindowControlsRenderer]
// gives one control, so custom controls can start from the built-in look.
func DefaultWindowControlStyle(p WindowControlProps) style.Style {
	look := controlLookFor(p.Env.Traits.TitleBarChrome, isDark(p.Env))
	rest, hover := look.rest, look.hover
	if look.circles {
		rest = trafficLight(p.Kind, p.State.Focused)
		hover = rest
	} else if p.Kind == ControlClose {
		hover = look.closeHover
	}
	if p.Hovered {
		rest = hover
	}
	s := style.S().
		Flex(0, 0, style.Auto).
		Display(style.DisplayFlex).
		AlignItems(style.AlignCenter).
		JustifyContent(style.JustifyCenter).
		Width(style.Px(look.width)).
		Padding(0, 0).
		Background(rest).
		Border(style.BorderRounded(0, style.Transparent, look.radius)).
		Cursor(style.CursorPointer)
	if look.height > 0 {
		s = s.Height(style.Px(look.height))
	} else {
		s = s.Height(style.Pct(100))
	}
	if !look.circles {
		onHover := style.S().Background(hover)
		s = s.Hover(&onHover)
	}
	return s
}

// DefaultWindowControlsRenderer is Kite's built-in look for window controls:
// the Windows 11, KDE Breeze, GNOME Adwaita or macOS traffic light buttons,
// picked from the TitleBarChrome trait. Embed it and override only the
// methods that should differ: its CreateControls builds every control through
// [WindowControlsProps.Controller], so overriding only CreateControl restyles
// the controls of the default group.
type DefaultWindowControlsRenderer struct{}

var _ WindowControlsRenderer = (*DefaultWindowControlsRenderer)(nil)

// CreateControls builds the group: a row holding one control per kind.
func (*DefaultWindowControlsRenderer) CreateControls(p WindowControlsProps) dom.Element {
	group := element.NewBox(p.Env.Document)
	group.SetID("kite-titlebar-controls")
	group.SetAttribute("role", "group")
	group.SetStyle(DefaultWindowControlsStyle(p))
	kinds := p.Controller.Kinds()
	if p.Env.Traits.TitleBarChrome == backend.TitleBarChromeMacOS {
		kinds = []ControlKind{kinds[2], kinds[0], kinds[1]}
	}
	for _, kind := range kinds {
		if control := p.Controller.CreateControl(kind); control != nil {
			group.AppendChild(control)
		}
	}
	return group
}

// UpdateControls refreshes the group. The controls restyle through
// UpdateControl, which the controller calls for each of them.
func (*DefaultWindowControlsRenderer) UpdateControls(el dom.Element, p WindowControlsProps) {
	if group, ok := el.(*element.BoxElement); ok {
		group.SetStyle(DefaultWindowControlsStyle(p))
	}
}

// CreateControl builds one control.
func (*DefaultWindowControlsRenderer) CreateControl(p WindowControlProps) dom.Element {
	btn := element.NewButton(p.Env.Document)
	btn.SetID("kite-titlebar-" + p.Kind.String())
	btn.SetAttribute("aria-label", p.Kind.String())
	btn.SetStyle(DefaultWindowControlStyle(p))
	fillControl(btn, p)
	return btn
}

// UpdateControl restyles one control after its state changed.
func (*DefaultWindowControlsRenderer) UpdateControl(el dom.Element, p WindowControlProps) {
	btn, ok := el.(*element.ButtonElement)
	if !ok || !btn.HasAttribute("kite-content") {
		return
	}
	btn.SetID("kite-titlebar-" + p.Kind.String())
	btn.SetAttribute("aria-label", p.Kind.String())
	btn.SetStyle(DefaultWindowControlStyle(p))
	if have, _ := btn.Attribute("kite-content"); controlContentKey(p) == have {
		return
	}
	fillControl(btn, p)
}

func controlContentKey(p WindowControlProps) string {
	key := p.Kind.String()
	if p.Hovered && p.Kind == ControlClose {
		key += ":hover"
	}
	if isDark(p.Env) {
		key += ":dark"
	}
	return key
}

// DefaultWindowControlGlyph returns the glyph of a control in the built-in
// look and its size in points, or a nil image where the look draws none (the
// macOS traffic lights).
func DefaultWindowControlGlyph(p WindowControlProps) (image.Image, float32) {
	chrome := p.Env.Traits.TitleBarChrome
	if chrome == backend.TitleBarChromeMacOS {
		return nil, 0
	}
	icons := iconsFor(chrome)
	ink := paletteOf(p.Env).Text
	if p.Hovered && p.Kind == ControlClose {
		ink = style.White
	}
	return shell.TintTemplate(icons.of(p.Kind), ink), float32(icons.size)
}

func fillControl(btn *element.ButtonElement, p WindowControlProps) {
	btn.SetAttribute("kite-content", controlContentKey(p))
	glyph, size := DefaultWindowControlGlyph(p)
	img, _ := btn.FirstChild().(*element.ImageElement)
	if glyph == nil {
		if img != nil {
			btn.RemoveChild(img)
		}
		return
	}
	// Hover can change the tint between press and release. Keep the hit target stable.
	if img == nil {
		img = element.NewImage(p.Env.Document, glyph)
		btn.AppendChild(img)
	} else {
		img.SetImage(glyph)
	}
	img.SetStyle(style.S().Width(style.Px(size)).Height(style.Px(size)))
}
