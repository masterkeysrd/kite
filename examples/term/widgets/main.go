package main

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/examples/term/demoutil"
	kx "github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitexdt"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/backend/uv"
	st "github.com/masterkeysrd/kite/term/style"
)

var (
	white   = demoutil.White
	accent  = demoutil.Accent
	muted   = demoutil.Muted
	link    = st.RGB(130, 170, 255)
	amber   = demoutil.Amber
	pageBg  = demoutil.PageBg
	panelBg = demoutil.HeaderBg
	cardBg  = demoutil.CardBg
	stageBg = demoutil.StageBg
	line    = demoutil.Line
)

var (
	page = st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		Width(st.Percent(100)).
		Height(st.Percent(100)).
		Background(pageBg)

	sidebar = st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		Flex(0, 0, st.Cells(24)).
		Width(st.Cells(24)).
		Height(st.Percent(100)).
		Padding(1, 1).
		Background(panelBg)

	eyebrow  = st.S().Foreground(amber).Bold(true)
	brand    = st.S().Foreground(white).Bold(true)
	navGroup = st.S().Display(st.DisplayFlex).FlexDirection(st.FlexColumn).Margin(1, 0, 0, 0)
	navItem  = st.S().
			Display(st.DisplayBlock).
			Width(st.Percent(100)).
			Padding(0, 1).
			Border(st.EmptyBorder()).
			Foreground(muted).
			Hover(st.S().Background(st.RGB(45, 52, 72)).Foreground(white)).
			Focus(st.S().Background(st.RGB(55, 65, 95)).Foreground(white).Bold(true))
	navActive = navItem.Background(st.RGB(50, 70, 120)).Foreground(white).Bold(true)
	spacer    = st.S().Flex(1)
	navRow    = st.S().
			Display(st.DisplayFlex).
			FlexDirection(st.FlexRow).
			JustifyContent(st.JustifyBetween).
			Width(st.Percent(100))
	navLabel = st.S().Flex(0, 0)
	navCount = st.S().Flex(0, 0).Margin(0, 0, 0, 1).Foreground(st.RGB(130, 142, 165))
	sideNote = st.S().Foreground(muted)

	content = st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		Flex(1).
		MinHeight(st.Cells(0)).
		Height(st.Percent(100)).
		Padding(1, 2)

	header = st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		JustifyContent(st.JustifyBetween).
		AlignItems(st.AlignCenter).
		Margin(0, 0, 1, 0).
		Flex(0, 0)
	title    = st.S().Foreground(white).Bold(true)
	subtitle = st.S().Foreground(muted)
	search   = st.S().
			Width(st.Cells(28)).
			Padding(0, 1).
			Foreground(white).
			Background(st.RGB(44, 52, 74)).
			Hover(st.S().Background(st.RGB(54, 64, 92))).
			Focus(st.S().Background(st.RGB(62, 76, 112)))

	grid = st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		FlexWrap(st.FlexWrapOn).
		AlignContent(st.AlignStart).
		Flex(1).
		MinHeight(st.Cells(0)).
		OverflowY(st.OverflowAuto).
		ScrollbarY(true)

	cardBox = st.S().
		Display(st.DisplayBlock).
		Width(st.Cells(44)).
		Margin(0, 1, 1, 0).
		Padding(0, 1).
		Border(st.RoundedBorder(), line).
		Background(cardBg)
	cardHead = st.S().
			Display(st.DisplayFlex).
			FlexDirection(st.FlexRow).
			JustifyContent(st.JustifyBetween)
	cardTitle = st.S().Foreground(white).Bold(true)
	tag       = st.S().Foreground(link)
	summary   = st.S().Foreground(muted).Margin(1, 0, 0, 0)
	stage     = st.S().
			Margin(1, 0, 0, 0).
			Padding(1, 1).
			Background(stageBg)
	empty = st.S().Foreground(muted).Padding(1, 2)

	column = st.S().Display(st.DisplayFlex).FlexDirection(st.FlexColumn)
	stack  = column.Gap(1, 0)
	row    = st.S().Display(st.DisplayFlex).FlexDirection(st.FlexRow).AlignItems(st.AlignCenter)
	hint   = st.S().Foreground(muted)
	field  = st.S().
		Width(st.Percent(100)).
		Padding(0, 1).
		Border(st.EmptyBorder()).
		Background(st.RGB(40, 46, 64)).
		Focus(st.S().Background(st.RGB(58, 68, 98)))
	selectField = field.
			Background(st.RGB(50, 58, 88)).
			Focus(st.S().Background(st.RGB(66, 78, 116)))
	fieldLabel = st.S().Foreground(muted)
	strong     = st.S().Foreground(accent).Bold(true)
	gap        = st.S().Margin(0, 1, 0, 0)

	primary = st.S().
		Padding(0, 2).
		Margin(0, 1, 0, 0).
		Border(st.EmptyBorder()).
		Background(st.RGB(60, 90, 170)).
		Foreground(white).
		Hover(st.S().Background(st.RGB(80, 115, 205))).
		Focus(st.S().Background(st.RGB(95, 135, 235)).Bold(true).Underline(true)).
		Active(st.S().Background(st.RGB(45, 70, 135))).
		Disabled(st.S().Foreground(st.RGB(110, 115, 130)))
	quiet = st.S().
		Padding(0, 2).
		Margin(0, 1, 0, 0).
		Border(st.EmptyBorder()).
		Background(st.RGB(55, 60, 78)).
		Foreground(white).
		Hover(st.S().Background(st.RGB(75, 82, 105))).
		Focus(st.S().Background(st.RGB(85, 95, 125)).Bold(true).Underline(true)).
		Disabled(st.S().Foreground(st.RGB(110, 115, 130)))

	table    = st.S().Width(st.Percent(100)).Border(st.SingleBorder(), line).BorderCollapse(st.BorderCollapse)
	cell     = st.S().Padding(0, 1)
	headCell = cell.Bold(true).Background(st.RGB(45, 52, 72))
	footCell = cell.Foreground(muted)

	panel = st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		Width(st.Cells(40)).
		Padding(1, 2).
		Border(st.SingleBorder(), accent).
		Background(st.RGB(40, 46, 66))
	tip = st.S().
		Width(st.Cells(30)).
		Padding(0, 1).
		Border(st.SingleBorder(), amber).
		Background(st.RGB(40, 36, 28)).
		Foreground(white)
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
	Demo                             func() kx.Node
}

var entries = []entry{
	{"box", "layout", "Box", "term.Box",
		"The basic container. Lay children out with flexbox, grid or blocks, and add padding, borders and scrolling.",
		func() kx.Node { return BoxDemo() }},
	{"span", "text", "Span and Br", "term.Span",
		"Span styles part of a line. Br breaks the line where you want it.",
		func() kx.Node { return SpanDemo() }},
	{"label", "text", "Label", "term.Label",
		"Captions a control. Clicking the label focuses or toggles the control it names.",
		func() kx.Node { return LabelDemo() }},
	{"lists", "text", "Lists", "term.UL",
		"UL draws bullets, OL numbers its items, and LI is one entry.",
		func() kx.Node { return ListDemo() }},
	{"button", "forms", "Button", "term.Button",
		"Runs an action on click, Enter or Space. Style hover, focus, active and disabled states.",
		func() kx.Node { return ButtonDemo() }},
	{"input", "forms", "Input", "term.Input",
		"A single-line field with a placeholder, selection, clipboard support and an optional password mask.",
		func() kx.Node { return InputDemo() }},
	{"textarea", "forms", "TextArea", "term.TextArea",
		"A multi-line field that wraps long lines and follows the caret.",
		func() kx.Node { return TextAreaDemo() }},
	{"checkbox", "forms", "Checkbox", "term.Checkbox",
		"A box that toggles on and off with a click or Space.",
		func() kx.Node { return CheckboxDemo() }},
	{"radio", "forms", "RadioGroup", "term.RadioGroup",
		"Radios share one selection. Arrow keys move between them.",
		func() kx.Node { return RadioDemo() }},
	{"select", "forms", "Select", "term.Select",
		"Pick one option from a menu that opens below the control, or above it when there is no room.",
		func() kx.Node { return SelectDemo() }},
	{"table", "display", "Table", "term.Table",
		"Rows and columns that share widths. Cells can span columns and rows. Built from THead, TBody, TFoot, TR, TH and TD.",
		func() kx.Node { return TableDemo() }},
	{"overlay", "overlays", "Overlay", "term.Overlay",
		"A layer anchored to another element. It flips to the other side when space runs out.",
		func() kx.Node { return OverlayDemo() }},
	{"dialog", "overlays", "Dialog", "term.Dialog",
		"A modal layer that traps focus. Close it from your own handler, for example on Escape.",
		func() kx.Node { return DialogDemo() }},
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

func countIn(category string) int { return len(filterEntries(category, "")) }

func block(s st.Style, text string) kx.Node {
	return term.Box.Style(column, term.Span.Style(s, kx.Text(text)))
}

// labeled puts a caption on the row above a control and ties them together, so
// clicking the caption focuses the control with the given ID.
func labeled(id, text string, control kx.Node) kx.Node {
	return term.Box.Style(column,
		term.Label(term.LabelProps{ID: id + "-label", For: id, Style: fieldLabel}, kx.Text(text)),
		control,
	)
}

func swatch(grow int, bg color.Color, text string) kx.Node {
	return term.Box.Style(st.S().
		Flex(grow, 1, st.Cells(0)).
		Padding(0, 1).
		Margin(0, 1, 0, 0).
		Background(bg).
		Foreground(white), kx.Text(text))
}

var BoxDemo = kx.FC("BoxDemo", func(kx.NoProps) kx.Node {
	return term.Box(term.BoxProps{ID: "demo-box", Style: row},
		swatch(1, st.RGB(40, 110, 120), "grow 1"),
		swatch(2, st.RGB(50, 90, 150), "grow 2"),
		swatch(1, st.RGB(150, 100, 30), "grow 1"),
	)
})

var SpanDemo = kx.FC("SpanDemo", func(kx.NoProps) kx.Node {
	return term.Box(term.BoxProps{ID: "demo-span"},
		term.Span.Style(strong, kx.Text("Kite")),
		kx.Text(" draws every widget"),
		term.Br(term.BrProps{}),
		kx.Text("on its own line."),
	)
})

var LabelDemo = kx.FC("LabelDemo", func(kx.NoProps) kx.Node {
	return term.Box.Style(stack,
		labeled("demo-label-input", "Email address",
			term.Input(term.InputProps{ID: "demo-label-input", Placeholder: "you@example.com", Style: field})),
		term.Span.Style(hint, kx.Text("Click the label to focus the field.")),
	)
})

var ListDemo = kx.FC("ListDemo", func(kx.NoProps) kx.Node {
	item := func(text string) kx.Node { return term.LI(term.LIProps{}, kx.Text(text)) }
	half := st.S().Flex(1, 1, st.Cells(0))
	return term.Box(term.BoxProps{ID: "demo-lists", Style: row.AlignItems(st.AlignStart)},
		term.Box.Style(half,
			term.UL(term.ULProps{ID: "demo-ul"}, item("Flexbox"), item("Grid"), item("Overflow")),
		),
		term.Box.Style(half,
			term.OL(term.OLProps{ID: "demo-ol"}, item("Mount"), item("Layout"), item("Paint")),
		),
	)
})

var ButtonDemo = kx.FC("ButtonDemo", func(kx.NoProps) kx.Node {
	clicks, setClicks := kx.UseState(0)
	return term.Box.Style(stack,
		term.Box.Style(row,
			term.Button(term.ButtonProps{ID: "demo-button", Style: primary,
				OnPress: func() { setClicks(clicks() + 1) },
			}, kx.Textf("Clicks: %d", clicks())),
			term.Button(term.ButtonProps{ID: "demo-button-reset", Style: quiet,
				OnPress: func() { setClicks(0) },
			}, kx.Text("Reset")),
			term.Button(term.ButtonProps{ID: "demo-button-disabled", Style: quiet, Disabled: true},
				kx.Text("Disabled")),
		),
		term.Span.Style(hint, kx.Text("Tab moves between buttons; Enter presses.")),
	)
})

var InputDemo = kx.FC("InputDemo", func(kx.NoProps) kx.Node {
	name, setName := kx.UseState("")
	secret, setSecret := kx.UseState("")
	greeting := "Type your name above."
	if name() != "" {
		greeting = "Hello, " + name() + "!"
	}
	return term.Box.Style(stack,
		labeled("demo-name", "Name",
			term.Input(term.InputProps{ID: "demo-name", Placeholder: "Ada Lovelace", Style: field, OnValueChange: setName})),
		labeled("demo-secret", "Passphrase",
			term.Input(term.InputProps{ID: "demo-secret", Placeholder: "At least 8 characters", Password: true, Style: field, OnValueChange: setSecret})),
		term.Box.Style(column,
			term.Box(term.BoxProps{ID: "demo-greeting", Style: hint}, kx.Text(greeting)),
			term.Box(term.BoxProps{ID: "demo-secret-count", Style: hint},
				kx.Textf("%d characters in the passphrase.", utf8.RuneCountInString(secret()))),
		),
	)
})

const bioLimit = 140

var TextAreaDemo = kx.FC("TextAreaDemo", func(kx.NoProps) kx.Node {
	bio, setBio := kx.UseState("")
	return term.Box.Style(stack,
		labeled("demo-bio", "Bio",
			term.TextArea(term.TextAreaProps{ID: "demo-bio", Placeholder: "Tell us about yourself",
				Style: field.Height(st.Cells(4)), OnValueChange: setBio})),
		term.Box(term.BoxProps{ID: "demo-bio-count", Style: hint},
			kx.Textf("%d / %d characters", utf8.RuneCountInString(bio()), bioLimit)),
	)
})

var CheckboxDemo = kx.FC("CheckboxDemo", func(kx.NoProps) kx.Node {
	news, setNews := kx.UseState(true)
	terms, setTerms := kx.UseState(false)
	state := func(on bool) string {
		if on {
			return "on"
		}
		return "off"
	}
	return term.Box.Style(stack,
		term.Box.Style(column,
			term.Box.Style(row,
				term.Checkbox(term.CheckboxProps{ID: "demo-news", Checked: news(), OnCheckedChange: setNews, Style: gap}),
				term.Label(term.LabelProps{ID: "demo-news-label", For: "demo-news"}, kx.Text("Product news")),
			),
			term.Box.Style(row,
				term.Checkbox(term.CheckboxProps{ID: "demo-terms", Checked: terms(), OnCheckedChange: setTerms, Style: gap}),
				term.Label(term.LabelProps{ID: "demo-terms-label", For: "demo-terms"}, kx.Text("Accept the terms")),
			),
			term.Box.Style(row,
				term.Checkbox(term.CheckboxProps{ID: "demo-locked", Checked: true, Disabled: true, Style: gap}),
				term.Span.Style(hint, kx.Text("Locked option")),
			),
		),
		term.Box(term.BoxProps{ID: "demo-checks", Style: hint},
			kx.Textf("News is %s. Terms are %s.", state(news()), state(terms()))),
	)
})

var plans = []struct{ Value, Name string }{
	{"free", "Free"},
	{"pro", "Pro"},
	{"team", "Team"},
}

var RadioDemo = kx.FC("RadioDemo", func(kx.NoProps) kx.Node {
	plan, setPlan := kx.UseState("pro")
	choices := make([]kx.Node, len(plans))
	for i, p := range plans {
		id := "demo-plan-" + p.Value
		choices[i] = term.Box(term.BoxProps{Key: p.Value, Style: row},
			term.Radio(term.RadioProps{ID: id, Name: "plan", Value: p.Value, Style: gap}),
			term.Label(term.LabelProps{ID: id + "-label", For: id}, kx.Text(p.Name)),
		)
	}
	return term.Box.Style(stack,
		term.RadioGroup(term.RadioGroupProps{ID: "demo-plan", Value: plan(), OnValueChange: setPlan, Style: column}, choices...),
		term.Box(term.BoxProps{ID: "demo-plan-value", Style: hint}, kx.Textf("Selected plan: %s.", plan())),
	)
})

var fruits = []struct{ Value, Name string }{
	{"apple", "Apple"},
	{"banana", "Banana"},
	{"cherry", "Cherry"},
	{"elderberry", "Elderberry"},
}

var SelectDemo = kx.FC("SelectDemo", func(kx.NoProps) kx.Node {
	fruit, setFruit := kx.UseState("")
	options := make([]kx.Node, len(fruits))
	summary := "Nothing chosen yet."
	for i, f := range fruits {
		options[i] = term.Option(term.OptionProps{Key: f.Value, Value: f.Value, Text: f.Name})
		if f.Value == fruit() {
			summary = "You picked " + f.Name + "."
		}
	}
	return term.Box.Style(stack,
		labeled("demo-fruit", "Favorite fruit",
			term.Select(term.SelectProps{ID: "demo-fruit", Value: fruit(), OnValueChange: setFruit, Style: selectField}, options...)),
		term.Box(term.BoxProps{ID: "demo-fruit-value", Style: hint}, kx.Text(summary)),
	)
})

var TableDemo = kx.FC("TableDemo", func(kx.NoProps) kx.Node {
	data := func(text string) kx.Node { return term.TD(term.TDProps{Style: cell}, kx.Text(text)) }
	head := func(text string) kx.Node { return term.TH(term.THProps{Style: headCell}, kx.Text(text)) }
	body := func(name, role, port string) kx.Node {
		return term.TR(term.TRProps{Key: name}, data(name), data(role), data(port))
	}
	return term.Table(term.TableProps{ID: "demo-table", Style: table},
		term.THead(term.THeadProps{}, term.TR(term.TRProps{}, head("Package"), head("Role"), head("Port"))),
		term.TBody(term.TBodyProps{},
			body("term", "Terminal", "Cells"),
			body("gfx", "Desktop and web", "GPU"),
			body("kitex", "Components", "Shared"),
		),
		term.TFoot(term.TFootProps{}, term.TR(term.TRProps{},
			term.TD(term.TDProps{Style: footCell, ColSpan: 3}, kx.Text("3 packages")))),
	)
})

var OverlayDemo = kx.FC("OverlayDemo", func(kx.NoProps) kx.Node {
	open, setOpen := kx.UseState(false)
	anchor := kx.UseRef[dom.Element](nil)
	children := []kx.Node{
		term.Button(term.ButtonProps{ID: "demo-tip-button", Ref: anchor, Style: quiet,
			OnPress: func() { setOpen(!open()) }}, kx.Text("Toggle tip")),
	}
	if open() && anchor.Current != nil {
		children = append(children, term.Overlay(term.OverlayProps{
			ID: "demo-tip", Anchor: anchor.Current, Placement: geom.PlacementBottom, Flip: true, ZIndex: 50,
		}, term.Box.Style(tip, kx.Text("Overlays sit next to their anchor and flip when space runs out."))))
	}
	return term.Box.Style(row, children...)
})

var DialogDemo = kx.FC("DialogDemo", func(kx.NoProps) kx.Node {
	open, setOpen := kx.UseState(false)
	result, setResult := kx.UseState("No decision yet.")
	decide := func(text string) func() {
		return func() { setResult(text); setOpen(false) }
	}
	children := []kx.Node{
		term.Box.Style(row,
			term.Button(term.ButtonProps{ID: "demo-dialog-open", Style: primary,
				OnPress: func() { setOpen(true) }}, kx.Text("Reset settings…")),
		),
		term.Box(term.BoxProps{ID: "demo-dialog-result", Style: hint}, kx.Text(result())),
	}
	if open() {
		dismiss := decide("Dismissed the dialog.")
		children = append(children, term.Dialog(term.DialogProps{
			ID: "demo-dialog", ZIndex: 100,
			OnKeyDown: func(e *event.KeyEvent) {
				if e.MatchString("esc") {
					dismiss()
					e.PreventDefault()
				}
			},
		}, term.Box.Style(panel,
			block(st.S().Bold(true).Foreground(white), "Reset settings?"),
			block(hint, "Every option returns to its default. Press Escape to keep your settings."),
			term.Box.Style(row.Margin(1, 0, 0, 0).JustifyContent(st.JustifyEnd),
				term.Button(term.ButtonProps{ID: "demo-dialog-cancel", Style: quiet,
					OnPress: decide("Kept your settings.")}, kx.Text("Cancel")),
				term.Button(term.ButtonProps{ID: "demo-dialog-confirm", Style: primary,
					OnPress: decide("Settings were reset.")}, kx.Text("Reset")),
			),
		)))
	}
	return term.Box(term.BoxProps{}, children...)
})

func card(e entry) kx.Node {
	return term.Box(term.BoxProps{Key: e.ID, ID: "card-" + e.ID, Style: cardBox},
		term.Box.Style(cardHead,
			term.Span.Style(cardTitle, kx.Text(e.Name)),
			term.Span.Style(tag, kx.Text(e.Tag)),
		),
		term.Box.Style(summary, kx.Text(e.Summary)),
		term.Box.Style(stage, e.Demo()),
	)
}

var App = kx.FC("ComponentGallery", func(kx.NoProps) kx.Node {
	selected, setSelected := kx.UseState("all")
	query, setQuery := kx.UseState("")
	visible := filterEntries(selected(), query())

	nav := make([]kx.Node, len(categories))
	for i, c := range categories {
		s := navItem
		if c.ID == selected() {
			s = navActive
		}
		nav[i] = term.Button(term.ButtonProps{
			Key: c.ID, ID: "nav-" + c.ID, Style: s,
			OnPress: func() { setSelected(c.ID) },
		}, term.Box.Style(navRow,
			term.Span.Style(navLabel, kx.Text(c.Name)),
			term.Span(term.SpanProps{ID: "nav-" + c.ID + "-count", Style: navCount}, kx.Textf("%d", countIn(c.ID))),
		))
	}

	cards := make([]kx.Node, len(visible))
	for i, e := range visible {
		cards[i] = card(e)
	}
	if len(cards) == 0 {
		cards = append(cards, term.Box(term.BoxProps{ID: "empty", Style: empty},
			kx.Textf("No components match “%s”.", query())))
	}

	return term.Box.Style(page,
		term.Box.Style(sidebar,
			term.Box.Style(eyebrow, kx.Text("KITE / TERM")),
			term.Box.Style(brand, kx.Text("Components")),
			term.Box.Style(navGroup, nav...),
			term.Box.Style(spacer),
			term.Box.Style(sideNote, kx.Text("Every element in the terminal port, running live.")),
		),
		term.Box.Style(content,
			term.Box.Style(header,
				term.Box.Style(column,
					term.Box.Style(title, kx.Text("Component gallery")),
					term.Box(term.BoxProps{ID: "count", Style: subtitle},
						kx.Textf("%d of %d components", len(visible), len(entries))),
				),
				term.Input(term.InputProps{
					ID: "search", Placeholder: "Search components",
					Value: query(), Style: search, OnValueChange: setQuery,
				}),
			),
			term.Box(term.BoxProps{ID: "grid", Style: grid}, cards...),
		),
	)
})

func main() {
	defer demoutil.SetupLogging()()

	b, err := uv.New()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}

	eng := term.New(b, term.WithMouseMode(term.MouseModeTrack))

	kx.EnableDevMode = true
	root := term.CreateRoot(eng)
	defer root.Unmount()
	root.Render(demoutil.KitexWithExitBar(App(),
		demoutil.H("Tab", "focus"),
		demoutil.H("Ctrl+Shift+C", "pick"),
		demoutil.H("Ctrl+C", "quit"),
	))

	ctx, cancel := demoutil.ExitContext(context.Background(), eng, "ctrl+c")
	defer cancel()

	insp, err := devtools.Install(eng, devtools.Options{})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}
	kitexdt.Register(insp)

	if err := eng.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		fmt.Fprintln(os.Stderr, err)
	}
}
