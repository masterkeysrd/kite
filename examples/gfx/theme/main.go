package main

import (
	"github.com/masterkeysrd/kite/examples/gfx/internal/preview"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/kitex"
)

// palette holds every color the interface uses. GFX styles cannot query the
// host's color scheme, so the component picks a palette and builds its styles
// from it.
type palette struct {
	Name                               string
	Page, Surface, Text, Muted, Border style.Color
	Accent, AccentText, Hover, Shadow  style.Color
}

var (
	light = palette{
		Name:       "light",
		Page:       style.Hex("#edf3f5"),
		Surface:    style.Hex("#ffffff"),
		Text:       style.Hex("#111827"),
		Muted:      style.Hex("#486670"),
		Border:     style.Hex("#c9d9df"),
		Accent:     style.Hex("#116f73"),
		AccentText: style.Hex("#ffffff"),
		Hover:      style.Hex("#e3eef0"),
		Shadow:     style.RGBA(23, 52, 64, 36),
	}
	dark = palette{
		Name:       "dark",
		Page:       style.Hex("#0e1a1f"),
		Surface:    style.Hex("#16262d"),
		Text:       style.Hex("#e8f1f3"),
		Muted:      style.Hex("#93aeb6"),
		Border:     style.Hex("#2a4048"),
		Accent:     style.Hex("#3fb6bb"),
		AccentText: style.Hex("#06191c"),
		Hover:      style.Hex("#20363e"),
		Shadow:     style.RGBA(0, 0, 0, 120),
	}
)

// choice is the user's pick: follow the system or force a palette.
type choice string

const (
	followSystem choice = "system"
	forceLight   choice = "light"
	forceDark    choice = "dark"
)

var choices = []struct {
	Value choice
	Label string
}{
	{followSystem, "System"}, {forceLight, "Light"}, {forceDark, "Dark"},
}

// resolve returns the palette to draw with. An unknown system scheme falls
// back to light.
func resolve(c choice, system gfx.ColorScheme) palette {
	switch {
	case c == forceLight:
		return light
	case c == forceDark:
		return dark
	case system == gfx.ColorSchemeDark:
		return dark
	default:
		return light
	}
}

type Styles struct {
	Page, Card, Eyebrow, Title, Body      style.Style
	Segmented, Segment, SegmentOn, Status style.Style
	Swatches, Swatch, SwatchName          style.Style
	Primary, Quiet, Row                   style.Style
}

func themed(p palette) Styles {
	ring := style.S().Outline(style.Outline{Width: 2, Offset: 1, Color: style.Hex("#f1ae58")})
	hover := style.S().Background(p.Hover)
	accentHover := style.S().Background(p.Accent)
	segment := style.S().
		Padding(style.EdgesXY(16, 7)).
		Color(p.Text).
		Border(style.BorderRounded(1, p.Border, 8)).
		FocusVisible(&ring).
		Hover(&hover)
	return Styles{
		Page: style.S().
			Width(style.Percent(100)).
			Height(style.Percent(100)).
			Padding(style.EdgesAll(28)).
			Background(p.Page).
			Color(p.Text),

		Card: style.S().
			Padding(style.EdgesAll(20)).
			Background(p.Surface).
			Border(style.BorderRounded(1, p.Border, 14)).
			BoxShadow(style.BoxShadow{OffsetY: 5, Blur: 14, Color: p.Shadow}),

		Eyebrow: style.S().FontSize(12).FontWeight(style.FontWeightBold).Color(p.Muted),
		Title:   style.S().FontSize(28).FontWeight(style.FontWeightBold),
		Body:    style.S().Color(p.Muted).Margin(style.EdgesTRBL(4, 0, 14, 0)),

		Segmented: style.S().
			Display(style.DisplayFlex).
			Gap(style.Gap{Column: 8}).
			Margin(style.EdgesTRBL(0, 0, 14, 0)),
		Segment: segment,
		SegmentOn: segment.
			Background(p.Accent).
			Color(p.AccentText).
			Border(style.BorderRounded(1, p.Accent, 8)).
			Hover(&accentHover),

		Status: style.S().Color(p.Muted).FontSize(13),

		Swatches: style.S().
			Display(style.DisplayFlex).
			Gap(style.Gap{Column: 10}).
			Margin(style.EdgesTRBL(14, 0, 14, 0)),
		Swatch: style.S().
			Width(style.Px(44)).
			Height(style.Px(44)).
			Border(style.BorderRounded(1, p.Border, 10)),
		SwatchName: style.S().FontSize(11).Color(p.Muted).Margin(style.EdgesTRBL(4, 0, 0, 0)),

		Row: style.S().Display(style.DisplayFlex).Gap(style.Gap{Column: 10}),
		Primary: style.S().
			Background(p.Accent).
			Color(p.AccentText).
			Border(style.BorderRounded(1, p.Accent, 7)).
			Padding(style.EdgesXY(14, 8)).
			FocusVisible(&ring),
		Quiet: style.S().
			Color(p.Text).
			Border(style.BorderRounded(1, p.Border, 7)).
			Padding(style.EdgesXY(14, 8)).
			FocusVisible(&ring).
			Hover(&hover),
	}
}

type SwatchProps struct {
	Name  string
	Color style.Color
	Style Styles
}

var Swatch = kitex.FC("Swatch", func(p SwatchProps) kitex.Node {
	return gfx.View(gfx.ViewProps{},
		gfx.View(gfx.ViewProps{Style: p.Style.Swatch.Background(p.Color)}),
		gfx.View(gfx.ViewProps{Style: p.Style.SwatchName}, kitex.Text(p.Name)),
	)
})

var App = kitex.FC("ThemeApp", func(kitex.NoProps) kitex.Node {
	pick, setPick := kitex.UseState(followSystem)
	system := gfx.UseColorScheme()
	active := resolve(pick(), system)
	s := themed(active)

	segments := make([]kitex.Node, len(choices))
	for i, c := range choices {
		segmentStyle := s.Segment
		if pick() == c.Value {
			segmentStyle = s.SegmentOn
		}
		segments[i] = gfx.Button(gfx.ButtonProps{
			ID:              "choice-" + string(c.Value),
			Role:            "radio",
			AccessibleLabel: c.Label + " appearance",
			Style:           segmentStyle,
			OnPress:         func() { setPick(c.Value) },
		}, kitex.Text(c.Label))
	}

	status := "Following your system, which is " + system.String() + "."
	switch {
	case pick() != followSystem:
		status = "Fixed to " + string(pick()) + ". Your system is " + system.String() + "."
	case system == gfx.ColorSchemeUnknown:
		status = "Your system did not report a preference, so Light is used."
	}

	return gfx.View(gfx.ViewProps{ID: "page", Style: s.Page},
		gfx.View(gfx.ViewProps{Style: s.Card},
			gfx.View(gfx.ViewProps{Style: s.Eyebrow}, kitex.Text("SETTINGS   /   APPEARANCE")),
			gfx.View(gfx.ViewProps{Style: s.Title}, kitex.Text("Theme")),
			gfx.View(gfx.ViewProps{Style: s.Body}, kitex.Text("Choose how the interface looks. System follows your operating system and updates when it changes.")),
			gfx.View(gfx.ViewProps{ID: "choices", Style: s.Segmented}, segments...),
			gfx.View(gfx.ViewProps{ID: "status", Style: s.Status}, kitex.Text(status)),
			gfx.View(gfx.ViewProps{ID: "active", Style: s.Status}, kitex.Text("Active theme: "+active.Name)),
			gfx.View(gfx.ViewProps{Style: s.Swatches},
				Swatch.Props(SwatchProps{Name: "Page", Color: active.Page, Style: s}),
				Swatch.Props(SwatchProps{Name: "Surface", Color: active.Surface, Style: s}),
				Swatch.Props(SwatchProps{Name: "Text", Color: active.Text, Style: s}),
				Swatch.Props(SwatchProps{Name: "Accent", Color: active.Accent, Style: s}),
			),
			gfx.View(gfx.ViewProps{Style: s.Row},
				gfx.Button(gfx.ButtonProps{ID: "save", Style: s.Primary}, kitex.Text("Save changes")),
				gfx.Button(gfx.ButtonProps{ID: "cancel", Style: s.Quiet}, kitex.Text("Cancel")),
			),
		),
	)
})

func main() {
	preview.Run("Theme", 520, 470, App())
}
