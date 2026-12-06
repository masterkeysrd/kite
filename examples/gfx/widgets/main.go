package main

import (
	"image"
	"image/color"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/examples/gfx/internal/preview"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/kitex"
)

var (
	white  = style.Hex("#ffffff")
	teal   = style.Hex("#116f73")
	muted  = style.Hex("#486670")
	line   = style.Hex("#c9d9df")
	paper  = style.Hex("#f6fafb")
	amber  = style.Hex("#f1ae58")
	ring   = style.S().Outline(style.Outline{Width: 2, Offset: 1, Color: amber})
	dim    = style.S().Opacity(0.5)
	tealHv = style.S().Background(style.Hex("#0a5559"))
	paleHv = style.S().Background(style.Hex("#edf3f5"))
	navHv  = style.S().Background(style.Hex("#1b3f49"))
)

var (
	page = style.S().
		Display(style.DisplayFlex).
		Width(style.Percent(100)).
		Height(style.Percent(100)).
		Background(style.Hex("#edf3f5"))

	sidebar = style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		Width(style.Px(190)).
		Height(style.Percent(100)).
		Padding(style.EdgesAll(16)).
		Background(style.Hex("#0f2a31")).
		Color(style.Hex("#b9d0d6"))

	brand    = style.S().FontSize(22).FontWeight(style.FontWeightBold).Color(white)
	eyebrow  = style.S().FontSize(11).FontWeight(style.FontWeightBold).Color(amber)
	navGroup = style.S().Margin(style.EdgesTRBL(20, 0, 0, 0)).
			Display(style.DisplayFlex).FlexDirection(style.FlexColumn).Gap(style.Gap{Row: 2})
	navButton = style.S().
			Display(style.DisplayBlock).
			Width(style.Percent(100)).
			TextAlign(style.TextAlignLeft).
			Padding(style.EdgesXY(10, 8)).
			Border(style.BorderRounded(0, style.Transparent, 8)).
			FocusVisible(&ring).
			Hover(&navHv)
	navActive = navButton.Background(style.Hex("#1f4955")).Color(white)
	sideNote  = style.S().FontSize(12).Margin(style.EdgesTRBL(16, 0, 0, 0))

	content = style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		Flex(style.FlexItem{Grow: 1, Shrink: 1, Basis: style.Px(0)}).
		Height(style.Percent(100)).
		Padding(style.EdgesXY(24, 20))

	header = style.S().
		Display(style.DisplayFlex).
		JustifyContent(style.JustifyBetween).
		AlignItems(style.AlignCenter).
		Margin(style.EdgesTRBL(0, 0, 16, 0))
	title    = style.S().FontSize(26).FontWeight(style.FontWeightBold)
	subtitle = style.S().Color(muted).Margin(style.EdgesTRBL(2, 0, 0, 0))
	searchFocus = style.S().
			Background(white).
			Border(style.BorderRounded(1, teal, 8))
	search = style.S().
		Width(style.Px(220)).
		Background(style.Hex("#d8e6eb")).
		Border(style.BorderRounded(1, style.Hex("#9ab5bf"), 8)).
		Focus(&searchFocus)

	grid = style.S().
		Display(style.DisplayFlex).
		FlexWrap(style.FlexWrapOn).
		AlignContent(style.AlignStart).
		Flex(style.FlexItem{Grow: 1, Shrink: 1, Basis: style.Px(0)}).
		OverflowY(style.OverflowAuto).
		OverflowX(style.OverflowHidden)

	cardBox = style.S().
		Display(style.DisplayBlock).
		Width(style.Px(336)).
		Margin(style.EdgesTRBL(0, 16, 16, 0)).
		Padding(style.EdgesAll(16)).
		Background(white).
		Border(style.BorderRounded(1, line, 14)).
		BoxShadow(style.BoxShadow{OffsetY: 3, Blur: 10, Color: style.RGBA(23, 52, 64, 28)})
	cardHead = style.S().
			Display(style.DisplayFlex).
			JustifyContent(style.JustifyBetween).
			AlignItems(style.AlignCenter)
	cardTitle = style.S().FontSize(17).FontWeight(style.FontWeightBold)
	tag       = style.S().
			FontFamily("monospace").FontSize(11).Color(teal).
			Background(style.Hex("#e4f1f2")).
			Padding(style.EdgesXY(6, 2)).
			Border(style.BorderRounded(0, style.Transparent, 6))
	summary = style.S().FontSize(13).Color(muted).Margin(style.EdgesTRBL(6, 0, 0, 0))
	stage   = style.S().
		Margin(style.EdgesTRBL(12, 0, 0, 0)).
		Padding(style.EdgesAll(12)).
		Background(paper).
		Border(style.BorderRounded(1, line, 10))
	empty = style.S().Color(muted).Padding(style.EdgesAll(24))

	column = style.S().Display(style.DisplayFlex).FlexDirection(style.FlexColumn).Gap(style.Gap{Row: 8})
	row    = style.S().Display(style.DisplayFlex).AlignItems(style.AlignCenter).Gap(style.Gap{Column: 8})
	hint   = style.S().FontSize(12).Color(muted)
	grow   = style.S().Flex(style.FlexItem{Grow: 1, Shrink: 1, Basis: style.Px(0)})
	full   = style.S().Width(style.Percent(100))
	label  = style.S().Display(style.DisplayInlineBlock).Cursor(style.CursorPointer)
	strong = style.S().FontWeight(style.FontWeightBold).Color(teal)

	primary = style.S().
		Background(teal).
		Color(white).
		Border(style.BorderRounded(1, teal, 7)).
		Padding(style.EdgesXY(12, 7)).
		FocusVisible(&ring).
		Hover(&tealHv).
		Disabled(&dim)
	quiet = style.S().
		Border(style.BorderRounded(1, style.Hex("#aaaaaa"), 7)).
		Padding(style.EdgesXY(12, 7)).
		FocusVisible(&ring).
		Hover(&paleHv).
		Disabled(&dim)

	cell     = style.S().Padding(style.EdgesXY(8, 5)).FontSize(13)
	headCell = cell.Background(style.Hex("#e4eef1"))
	footCell = cell.Background(style.Hex("#f0f6f7")).Color(muted)

	panel = style.S().
		Width(style.Px(300)).
		Padding(style.EdgesAll(18)).
		Background(white).
		Border(style.BorderRounded(1, line, 14)).
		BoxShadow(style.BoxShadow{OffsetY: 8, Blur: 24, Color: style.RGBA(0, 0, 0, 70)})
	tip = style.S().
		Width(style.Px(220)).
		Padding(style.EdgesAll(12)).
		FontSize(13).
		Background(style.Hex("#0f2a31")).
		Color(white).
		Border(style.BorderRounded(0, style.Transparent, 10))
)

type category struct{ ID, Name string }

var categories = []category{
	{"all", "All components"},
	{"layout", "Layout"},
	{"text", "Text"},
	{"forms", "Forms"},
	{"display", "Display"},
	{"overlays", "Overlays"},
}

type entry struct {
	ID, Category, Name, Tag, Summary string
	Demo                             func() kitex.Node
}

var entries = []entry{
	{"view", "layout", "View", "gfx.View",
		"The basic container. Lay children out with flexbox or grid, add padding, borders and shadows, and scroll with overflow.",
		func() kitex.Node { return ViewDemo() }},
	{"text", "text", "Text", "gfx.Text",
		"Inline text that wraps inside its container. Style size, weight, color and line height.",
		func() kitex.Node { return TextDemo() }},
	{"span", "text", "Span and Br", "gfx.Span",
		"Span styles part of a line. Br breaks the line where you want it.",
		func() kitex.Node { return SpanDemo() }},
	{"label", "text", "Label", "gfx.Label",
		"Captions a control. Clicking the label focuses or toggles the control it names.",
		func() kitex.Node { return LabelDemo() }},
	{"lists", "text", "Lists", "gfx.UL",
		"UL draws bullets, OL numbers its items, and LI is one entry.",
		func() kitex.Node { return ListDemo() }},
	{"button", "forms", "Button", "gfx.Button",
		"Runs an action on click, Enter or Space. Style hover, focus-visible and disabled states.",
		func() kitex.Node { return ButtonDemo() }},
	{"textinput", "forms", "TextInput", "gfx.TextInput",
		"A single-line field with a placeholder, selection, clipboard support and an optional password mask.",
		func() kitex.Node { return TextInputDemo() }},
	{"textarea", "forms", "TextArea", "gfx.TextArea",
		"A multi-line field that wraps long lines and scrolls to the caret.",
		func() kitex.Node { return TextAreaDemo() }},
	{"checkbox", "forms", "Checkbox", "gfx.Checkbox",
		"A box that toggles on and off. It reports a change only when the user toggles it.",
		func() kitex.Node { return CheckboxDemo() }},
	{"radio", "forms", "RadioGroup", "gfx.RadioGroup",
		"Radios share one selection. Arrow keys move between them, wrapping at the ends.",
		func() kitex.Node { return RadioDemo() }},
	{"select", "forms", "Select", "gfx.Select",
		"Pick one option from a menu that opens below the control, or above it when there is no room. SelectOption lists the choices.",
		func() kitex.Node { return SelectDemo() }},
	{"progress", "display", "Progress", "gfx.Progress",
		"Shows how far a task has come, or an endless sweep when the length is unknown.",
		func() kitex.Node { return ProgressDemo() }},
	{"table", "display", "Table", "gfx.Table",
		"Rows and columns that share widths. Cells can span columns and rows. Built from THead, TBody, TFoot, TR, TH and TD.",
		func() kitex.Node { return TableDemo() }},
	{"image", "display", "Image", "gfx.Image",
		"Draws a Go image, scaled to the size you give it.",
		func() kitex.Node { return ImageDemo() }},
	{"overlay", "overlays", "Overlay", "gfx.Overlay",
		"A layer anchored to another element. It flips to the other side when space runs out.",
		func() kitex.Node { return OverlayDemo() }},
	{"dialog", "overlays", "Dialog", "gfx.Dialog",
		"A modal layer that dims the window, traps focus, and closes on Escape or a click outside.",
		func() kitex.Node { return DialogDemo() }},
}

func filterEntries(category, query string) []entry {
	q := strings.ToLower(strings.TrimSpace(query))
	var out []entry
	for _, e := range entries {
		if category != "all" && e.Category != category {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(e.Name+" "+e.Tag+" "+e.Summary), q) {
			continue
		}
		out = append(out, e)
	}
	return out
}

func countIn(category string) int {
	return len(filterEntries(category, ""))
}

func labelFor(id, text string) kitex.Node {
	return gfx.Label(gfx.LabelProps{ID: id + "-label", For: id, Style: label}, kitex.Text(text))
}

func block(s style.Style, text string) kitex.Node {
	return gfx.View(gfx.ViewProps{}, gfx.Text(gfx.TextProps{Style: s}, kitex.Text(text)))
}

func swatch(weight int, color, text string) kitex.Node {
	return gfx.View(gfx.ViewProps{Style: style.S().
		Flex(style.FlexItem{Grow: weight, Shrink: 1, Basis: style.Px(0)}).
		Padding(style.EdgesXY(8, 12)).
		FontSize(12).
		Color(white).
		Background(style.Hex(color)).
		Border(style.BorderRounded(0, style.Transparent, 8))}, kitex.Text(text))
}

var ViewDemo = kitex.FC("ViewDemo", func(kitex.NoProps) kitex.Node {
	return gfx.View(gfx.ViewProps{ID: "demo-view", Style: row},
		swatch(1, "#116f73", "grow 1"),
		swatch(2, "#2f7f9c", "grow 2"),
		swatch(1, "#c77d0a", "grow 1"),
	)
})

var TextDemo = kitex.FC("TextDemo", func(kitex.NoProps) kitex.Node {
	return gfx.View(gfx.ViewProps{ID: "demo-text", Style: column},
		block(style.S().FontSize(20).FontWeight(style.FontWeightBold), "Heading"),
		block(style.S().LineHeight(1.4), "Body text wraps to the width of its container and keeps its line height."),
		block(style.S().FontSize(12).Color(muted), "Small and muted."),
	)
})

var SpanDemo = kitex.FC("SpanDemo", func(kitex.NoProps) kitex.Node {
	return gfx.View(gfx.ViewProps{ID: "demo-span"},
		gfx.Span(gfx.SpanProps{Style: strong}, kitex.Text("Kite")),
		kitex.Text(" draws every widget"),
		gfx.Br(gfx.BrProps{}),
		kitex.Text("on its own line."),
	)
})

var LabelDemo = kitex.FC("LabelDemo", func(kitex.NoProps) kitex.Node {
	return gfx.View(gfx.ViewProps{Style: column},
		labelFor("demo-label-input", "Email address"),
		gfx.TextInput(gfx.TextInputProps{
			ID: "demo-label-input", Placeholder: "you@example.com", Style: full,
			AccessibleLabel: "Email address",
		}),
		gfx.View(gfx.ViewProps{Style: hint}, kitex.Text("Click the label to focus the field.")),
	)
})

var ListDemo = kitex.FC("ListDemo", func(kitex.NoProps) kitex.Node {
	item := func(text string) kitex.Node { return gfx.LI(gfx.LIProps{}, kitex.Text(text)) }
	return gfx.View(gfx.ViewProps{ID: "demo-lists", Style: row.AlignItems(style.AlignStart)},
		gfx.View(gfx.ViewProps{Style: grow},
			gfx.UL(gfx.ULProps{ID: "demo-ul"}, item("Flexbox"), item("Grid"), item("Overflow")),
		),
		gfx.View(gfx.ViewProps{Style: grow},
			gfx.OL(gfx.OLProps{ID: "demo-ol"}, item("Mount"), item("Layout"), item("Paint")),
		),
	)
})

var ButtonDemo = kitex.FC("ButtonDemo", func(kitex.NoProps) kitex.Node {
	clicks, setClicks := kitex.UseState(0)
	return gfx.View(gfx.ViewProps{Style: column},
		gfx.View(gfx.ViewProps{Style: row},
			gfx.Button(gfx.ButtonProps{ID: "demo-button", Style: primary,
				OnPress: func() { setClicks(clicks() + 1) },
			}, kitex.Textf("Clicks: %d", clicks())),
			gfx.Button(gfx.ButtonProps{ID: "demo-button-reset", Style: quiet,
				OnPress: func() { setClicks(0) },
			}, kitex.Text("Reset")),
			gfx.Button(gfx.ButtonProps{ID: "demo-button-disabled", Style: quiet, Disabled: true},
				kitex.Text("Disabled")),
		),
		gfx.View(gfx.ViewProps{Style: hint}, kitex.Text("Tab to a button to see its focus ring.")),
	)
})

var TextInputDemo = kitex.FC("TextInputDemo", func(kitex.NoProps) kitex.Node {
	name, setName := kitex.UseState("")
	secret, setSecret := kitex.UseState("")
	greeting := "Type your name above."
	if name() != "" {
		greeting = "Hello, " + name() + "!"
	}
	return gfx.View(gfx.ViewProps{Style: column},
		gfx.TextInput(gfx.TextInputProps{ID: "demo-name", Placeholder: "Your name", Style: full,
			AccessibleLabel: "Your name", OnChange: setName}),
		gfx.TextInput(gfx.TextInputProps{ID: "demo-secret", Placeholder: "Passphrase", Password: true, Style: full,
			AccessibleLabel: "Passphrase", OnChange: setSecret}),
		gfx.View(gfx.ViewProps{ID: "demo-greeting", Style: hint}, kitex.Text(greeting)),
		gfx.View(gfx.ViewProps{ID: "demo-secret-count", Style: hint},
			kitex.Textf("%d characters in the passphrase.", utf8.RuneCountInString(secret()))),
	)
})

const bioLimit = 140

var TextAreaDemo = kitex.FC("TextAreaDemo", func(kitex.NoProps) kitex.Node {
	bio, setBio := kitex.UseState("")
	return gfx.View(gfx.ViewProps{Style: column},
		gfx.TextArea(gfx.TextAreaProps{ID: "demo-bio", Placeholder: "Tell us about yourself",
			AccessibleLabel: "Bio", Style: full.Height(style.Px(84)), OnChange: setBio}),
		gfx.View(gfx.ViewProps{ID: "demo-bio-count", Style: hint},
			kitex.Textf("%d / %d characters", utf8.RuneCountInString(bio()), bioLimit)),
	)
})

var CheckboxDemo = kitex.FC("CheckboxDemo", func(kitex.NoProps) kitex.Node {
	news, setNews := kitex.UseState(true)
	terms, setTerms := kitex.UseState(false)
	state := func(on bool) string {
		if on {
			return "on"
		}
		return "off"
	}
	return gfx.View(gfx.ViewProps{Style: column},
		gfx.View(gfx.ViewProps{Style: row},
			gfx.Checkbox(gfx.CheckboxProps{ID: "demo-news", Checked: news(), OnChange: setNews,
				AccessibleLabel: "Product news"}),
			labelFor("demo-news", "Product news"),
		),
		gfx.View(gfx.ViewProps{Style: row},
			gfx.Checkbox(gfx.CheckboxProps{ID: "demo-terms", Checked: terms(), OnChange: setTerms,
				AccessibleLabel: "Accept the terms"}),
			labelFor("demo-terms", "Accept the terms"),
		),
		gfx.View(gfx.ViewProps{Style: row},
			gfx.Checkbox(gfx.CheckboxProps{ID: "demo-locked", Checked: true, Disabled: true,
				AccessibleLabel: "Locked option"}),
			gfx.Text(gfx.TextProps{Style: hint}, kitex.Text("Locked option")),
		),
		gfx.View(gfx.ViewProps{ID: "demo-checks", Style: hint},
			kitex.Textf("News is %s. Terms are %s.", state(news()), state(terms()))),
	)
})

var fruits = []struct {
	Value, Name string
	Disabled    bool
}{
	{"apple", "Apple", false},
	{"banana", "Banana", false},
	{"cherry", "Cherry", false},
	{"durian", "Durian (out of season)", true},
	{"elderberry", "Elderberry", false},
}

var SelectDemo = kitex.FC("SelectDemo", func(kitex.NoProps) kitex.Node {
	fruit, setFruit := kitex.UseState("")
	options := make([]kitex.Node, len(fruits))
	summary := "Nothing chosen yet."
	for i, f := range fruits {
		options[i] = gfx.SelectOption(gfx.SelectOptionProps{
			Key: f.Value, Value: f.Value, Label: f.Name, Disabled: f.Disabled,
		})
		if f.Value == fruit() {
			summary = "You picked " + f.Name + "."
		}
	}
	return gfx.View(gfx.ViewProps{Style: column},
		gfx.Select(gfx.SelectProps{
			ID: "demo-fruit", Value: fruit(), Placeholder: "Pick a fruit",
			AccessibleLabel: "Fruit", Style: full, OnChange: setFruit,
		}, options...),
		gfx.View(gfx.ViewProps{ID: "demo-fruit-value", Style: hint}, kitex.Text(summary)),
	)
})

var plans = []struct{ Value, Name string }{
	{"free", "Free"},
	{"pro", "Pro"},
	{"team", "Team"},
}

var RadioDemo = kitex.FC("RadioDemo", func(kitex.NoProps) kitex.Node {
	plan, setPlan := kitex.UseState("pro")
	choices := make([]kitex.Node, len(plans))
	for i, p := range plans {
		id := "demo-plan-" + p.Value
		choices[i] = gfx.View(gfx.ViewProps{Key: p.Value, Style: row},
			gfx.Radio(gfx.RadioProps{ID: id, Value: p.Value, AccessibleLabel: p.Name}),
			labelFor(id, p.Name),
		)
	}
	return gfx.View(gfx.ViewProps{Style: column},
		gfx.RadioGroup(gfx.RadioGroupProps{ID: "demo-plan", Value: plan(), OnChange: setPlan,
			AccessibleLabel: "Plan", Style: column}, choices...),
		gfx.View(gfx.ViewProps{ID: "demo-plan-value", Style: hint}, kitex.Textf("Selected plan: %s.", plan())),
	)
})

var ProgressDemo = kitex.FC("ProgressDemo", func(kitex.NoProps) kitex.Node {
	done, setDone := kitex.UseState(40)
	step := func(delta int) func() {
		return func() { setDone(min(100, max(0, done()+delta))) }
	}
	return gfx.View(gfx.ViewProps{Style: column},
		gfx.Progress(gfx.ProgressProps{ID: "demo-progress", Value: float32(done()), Max: 100,
			AccessibleLabel: "Upload", Style: full}),
		gfx.View(gfx.ViewProps{Style: row},
			gfx.Button(gfx.ButtonProps{ID: "demo-progress-less", Style: quiet, OnPress: step(-10)}, kitex.Text("−10")),
			gfx.Button(gfx.ButtonProps{ID: "demo-progress-more", Style: quiet, OnPress: step(10)}, kitex.Text("+10")),
			gfx.View(gfx.ViewProps{ID: "demo-progress-value", Style: hint}, kitex.Textf("%d%%", done())),
		),
		gfx.Progress(gfx.ProgressProps{ID: "demo-waiting", Indeterminate: true,
			AccessibleLabel: "Waiting", Style: full, FillStyle: style.S().Background(amber)}),
	)
})

var TableDemo = kitex.FC("TableDemo", func(kitex.NoProps) kitex.Node {
	data := func(text string) kitex.Node { return gfx.TD(gfx.TableCellProps{Style: cell}, kitex.Text(text)) }
	head := func(text string) kitex.Node { return gfx.TH(gfx.TableCellProps{Style: headCell}, kitex.Text(text)) }
	body := func(name, role, port string) kitex.Node {
		return gfx.TR(gfx.TableRowProps{Key: name}, data(name), data(role), data(port))
	}
	return gfx.Table(gfx.TableProps{ID: "demo-table", Style: full},
		gfx.THead(gfx.TableGroupProps{}, gfx.TR(gfx.TableRowProps{}, head("Package"), head("Role"), head("Port"))),
		gfx.TBody(gfx.TableGroupProps{},
			body("gfx", "Desktop and web", "GPU"),
			body("term", "Terminal", "Cells"),
			body("kitex", "Components", "Shared"),
		),
		gfx.TFoot(gfx.TableGroupProps{}, gfx.TR(gfx.TableRowProps{},
			gfx.TD(gfx.TableCellProps{Style: footCell, ColSpan: 3}, kitex.Text("3 packages")))),
	)
})

const (
	bannerWidth  = 280
	bannerHeight = 110
)

// The banner is drawn in code, so the example needs no image files.
var banner = func() image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, bannerWidth, bannerHeight))
	for y := range bannerHeight {
		for x := range bannerWidth {
			t := float64(x) / (bannerWidth - 1)
			shade := 0.88 + 0.12*math.Sin(float64(x+y)/9)
			mix := func(a, b float64) uint8 { return uint8((a + (b-a)*t) * shade) }
			img.SetNRGBA(x, y, color.NRGBA{R: mix(17, 241), G: mix(111, 174), B: mix(115, 88), A: 255})
		}
	}
	return img
}()

var ImageDemo = kitex.FC("ImageDemo", func(kitex.NoProps) kitex.Node {
	return gfx.Image(gfx.ImageProps{ID: "demo-image", Source: banner, AccessibleLabel: "Teal to amber stripes",
		Style: full.Height(style.Px(bannerHeight)).Border(style.BorderRounded(0, style.Transparent, 8))})
})

var OverlayDemo = kitex.FC("OverlayDemo", func(kitex.NoProps) kitex.Node {
	open, setOpen := kitex.UseState(false)
	anchor := kitex.UseRef[*element.ButtonElement](nil)
	children := []kitex.Node{
		gfx.Button(gfx.ButtonProps{ID: "demo-tip-button", Ref: anchor, Style: quiet,
			OnPress: func() { setOpen(!open()) }}, kitex.Text("Toggle tip")),
	}
	if open() && anchor.Current != nil {
		children = append(children, gfx.Overlay(gfx.OverlayProps{
			ID:   "demo-tip",
			Role: "tooltip",
			Config: element.OverlayConfig{
				Anchor: anchor.Current, Placement: geom.PlacementBottom, Flip: true, ZIndex: 50,
			},
		}, gfx.View(gfx.ViewProps{Style: tip}, kitex.Text("Overlays sit next to their anchor and flip when space runs out."))))
	}
	return gfx.View(gfx.ViewProps{Style: row}, children...)
})

var DialogDemo = kitex.FC("DialogDemo", func(kitex.NoProps) kitex.Node {
	open, setOpen := kitex.UseState(false)
	result, setResult := kitex.UseState("No decision yet.")
	decide := func(text string) func() {
		return func() { setResult(text); setOpen(false) }
	}
	children := []kitex.Node{
		gfx.View(gfx.ViewProps{Style: row},
			gfx.Button(gfx.ButtonProps{ID: "demo-dialog-open", Style: primary,
				OnPress: func() { setOpen(true) }}, kitex.Text("Reset settings…")),
		),
		gfx.View(gfx.ViewProps{ID: "demo-dialog-result", Style: hint.Margin(style.EdgesTRBL(8, 0, 0, 0))},
			kitex.Text(result())),
	}
	if open() {
		children = append(children, gfx.Dialog(gfx.DialogProps{
			ID: "demo-dialog", AccessibleLabel: "Reset settings", OnCancel: decide("Dismissed the dialog."),
		}, gfx.View(gfx.ViewProps{Style: panel},
			block(style.S().FontSize(18).FontWeight(style.FontWeightBold), "Reset settings?"),
			gfx.View(gfx.ViewProps{Style: hint.Margin(style.EdgesTRBL(6, 0, 16, 0))},
				kitex.Text("Every option returns to its default. Press Escape to keep your settings.")),
			gfx.View(gfx.ViewProps{Style: row.JustifyContent(style.JustifyEnd)},
				gfx.Button(gfx.ButtonProps{ID: "demo-dialog-cancel", Style: quiet,
					OnPress: decide("Kept your settings.")}, kitex.Text("Cancel")),
				gfx.Button(gfx.ButtonProps{ID: "demo-dialog-confirm", Style: primary,
					OnPress: decide("Settings were reset.")}, kitex.Text("Reset")),
			),
		)))
	}
	return gfx.View(gfx.ViewProps{}, children...)
})

func card(e entry) kitex.Node {
	return gfx.View(gfx.ViewProps{Key: e.ID, ID: "card-" + e.ID, Style: cardBox},
		gfx.View(gfx.ViewProps{Style: cardHead},
			gfx.View(gfx.ViewProps{Style: cardTitle}, kitex.Text(e.Name)),
			gfx.View(gfx.ViewProps{Style: tag}, kitex.Text(e.Tag)),
		),
		gfx.View(gfx.ViewProps{Style: summary}, kitex.Text(e.Summary)),
		gfx.View(gfx.ViewProps{Style: stage}, e.Demo()),
	)
}

var App = kitex.FC("ComponentGallery", func(kitex.NoProps) kitex.Node {
	selected, setSelected := kitex.UseState("all")
	query, setQuery := kitex.UseState("")
	visible := filterEntries(selected(), query())

	nav := make([]kitex.Node, len(categories))
	for i, c := range categories {
		s := navButton
		if c.ID == selected() {
			s = navActive
		}
		nav[i] = gfx.Button(gfx.ButtonProps{
			Key: c.ID, ID: "nav-" + c.ID, Style: s,
			OnPress: func() { setSelected(c.ID) },
		}, kitex.Textf("%s  ·  %d", c.Name, countIn(c.ID)))
	}

	cards := make([]kitex.Node, len(visible))
	for i, e := range visible {
		cards[i] = card(e)
	}
	if len(cards) == 0 {
		cards = append(cards, gfx.View(gfx.ViewProps{ID: "empty", Style: empty},
			kitex.Textf("No components match “%s”.", query())))
	}

	return gfx.View(gfx.ViewProps{Style: page},
		gfx.View(gfx.ViewProps{Style: sidebar},
			gfx.View(gfx.ViewProps{Style: eyebrow}, kitex.Text("KITE   /   GFX")),
			gfx.View(gfx.ViewProps{Style: brand}, kitex.Text("Components")),
			gfx.View(gfx.ViewProps{Style: navGroup}, nav...),
			gfx.View(gfx.ViewProps{Style: sideNote}, kitex.Text("Every element in the GFX port, running live.")),
		),
		gfx.View(gfx.ViewProps{Style: content},
			gfx.View(gfx.ViewProps{Style: header},
				gfx.View(gfx.ViewProps{},
					gfx.View(gfx.ViewProps{Style: title}, kitex.Text("Component gallery")),
					gfx.View(gfx.ViewProps{ID: "count", Style: subtitle},
						kitex.Textf("%d of %d components", len(visible), len(entries))),
				),
				gfx.TextInput(gfx.TextInputProps{
					ID: "search", Placeholder: "Search components", AccessibleLabel: "Search components",
					Value: query(), Style: search, OnChange: setQuery,
				}),
			),
			gfx.View(gfx.ViewProps{ID: "grid", Style: grid}, cards...),
		),
	)
})

func main() {
	preview.Run("Component gallery", 960, 680, App())
}
