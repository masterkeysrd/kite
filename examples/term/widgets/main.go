package main

import (
	"context"
	"errors"
	"flag"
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
	"github.com/masterkeysrd/kite/term/element"
	st "github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/term/ui"
)

// AppStyle holds the styles of App.
type AppStyle struct {
	Page    st.Style
	Content st.Style
}

var appStyle = AppStyle{
	Page: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		Width(st.Pct(100)).
		Height(st.Pct(100)).
		Background(pageBg),
	Content: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		Flex(1).
		MinHeight(st.Cells(0)).
		Height(st.Pct(100)).
		Padding(1, 2),
}

// App is the component gallery: a category sidebar, a search box and live demos.
var App = kx.FC("ComponentGallery", func(kx.NoProps) kx.Node {
	s := appStyle
	selected, setSelected := kx.UseState(initialCategory())
	query, setQuery := kx.UseState("")
	visible := filterEntries(selected(), query())

	return ui.Box.Style(s.Page,
		Sidebar.Props(SidebarProps{Selected: selected(), OnSelect: setSelected}),
		ui.Box.Style(s.Content,
			GalleryHeader.Props(GalleryHeaderProps{
				Shown:    len(visible),
				Query:    query(),
				OnSearch: setQuery,
			}),
			CardGrid.Props(CardGridProps{Entries: visible, Query: query()}),
		),
	)
})

// SidebarStyle holds the styles of Sidebar.
type SidebarStyle struct {
	Box      st.Style
	Eyebrow  st.Style
	Brand    st.Style
	NavGroup st.Style
	Spacer   st.Style
	Note     st.Style
}

var sidebarStyle = SidebarStyle{
	Box: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		Flex(0, 0, st.Cells(24)).
		Width(st.Cells(24)).
		Height(st.Pct(100)).
		Padding(1, 1).
		Background(panelBg),
	Eyebrow: st.S().Foreground(amber).Bold(true),
	Brand:   st.S().Foreground(white).Bold(true),
	NavGroup: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		Margin(1, 0, 0, 0),
	Spacer: st.S().Flex(1),
	Note:   st.S().Foreground(muted),
}

// SidebarProps configures Sidebar.
type SidebarProps struct {
	Selected string
	OnSelect func(id string)
}

// Sidebar lists the categories with how many components each holds.
var Sidebar = kx.FC("Sidebar", func(p SidebarProps) kx.Node {
	s := sidebarStyle

	return ui.Box.Style(s.Box,
		ui.Box.Style(s.Eyebrow,
			kx.Text("KITE / TERM"),
		),
		ui.Box.Style(s.Brand,
			kx.Text("Components"),
		),
		ui.Box.Style(s.NavGroup,
			kx.Map(categories, func(c category, _ int) kx.Node {
				return NavButton.Props(NavButtonProps{
					Key:    c.ID,
					ID:     "nav-" + c.ID,
					Name:   c.Name,
					Count:  countIn(c.ID),
					Active: c.ID == p.Selected,
					OnPress: func() {
						p.OnSelect(c.ID)
					},
				})
			}),
		),
		ui.Box.Style(s.Spacer),
		ui.Box.Style(s.Note,
			kx.Text("Every element in the terminal port, running live."),
		),
	)
})

// GalleryHeaderStyle holds the styles of GalleryHeader.
type GalleryHeaderStyle struct {
	Box      st.Style
	Text     st.Style
	Title    st.Style
	Subtitle st.Style
	Search   st.Style
}

var galleryHeaderStyle = GalleryHeaderStyle{
	Box: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		JustifyContent(st.JustifyBetween).
		AlignItems(st.AlignCenter).
		Margin(0, 0, 1, 0).
		Flex(0, 0),
	Text:     columnStyle,
	Title:    st.S().Foreground(white).Bold(true),
	Subtitle: st.S().Foreground(muted),
	Search: st.S().
		Width(st.Cells(28)).
		Padding(0, 1).
		Foreground(white).
		Background(st.RGB(44, 52, 74)).
		Hover(st.S().Background(st.RGB(54, 64, 92))).
		Focus(st.S().Background(st.RGB(62, 76, 112))),
}

// GalleryHeaderProps configures GalleryHeader.
type GalleryHeaderProps struct {
	Shown    int
	Query    string
	OnSearch func(query string)
}

// GalleryHeader shows the gallery title, the match count and the search box.
var GalleryHeader = kx.FC("GalleryHeader", func(p GalleryHeaderProps) kx.Node {
	s := galleryHeaderStyle

	return ui.Box.Style(s.Box,
		ui.Box.Style(s.Text,
			ui.Box.Style(s.Title,
				kx.Text("Component gallery"),
			),
			ui.Box(ui.BoxProps{ID: "count", Style: s.Subtitle},
				kx.Textf("%d of %d components", p.Shown, len(entries)),
			),
		),
		ui.Input(ui.InputProps{
			ID:            "search",
			Placeholder:   "Search components",
			Value:         p.Query,
			Style:         s.Search,
			OnValueChange: p.OnSearch,
		}),
	)
})

// CardGridStyle holds the styles of CardGrid.
type CardGridStyle struct {
	Grid  st.Style
	Empty st.Style
}

var cardGridStyle = CardGridStyle{
	Grid: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		FlexWrap(st.FlexWrapOn).
		AlignContent(st.AlignStart).
		Flex(1).
		MinHeight(st.Cells(0)).
		OverflowY(st.OverflowAuto).
		ScrollbarY(true),
	Empty: st.S().Foreground(muted).Padding(1, 2),
}

// CardGridProps configures CardGrid.
type CardGridProps struct {
	Entries []entry
	Query   string
}

// CardGrid lays the matching component cards out, or explains that none match.
var CardGrid = kx.FC("CardGrid", func(p CardGridProps) kx.Node {
	s := cardGridStyle

	return ui.Box(ui.BoxProps{ID: "grid", Style: s.Grid},
		kx.Map(p.Entries, func(e entry, _ int) kx.Node {
			return Card.Props(CardProps{Key: e.ID, Entry: e})
		}),
		kx.If(len(p.Entries) == 0, func() kx.Node {
			return ui.Box(ui.BoxProps{ID: "empty", Style: s.Empty},
				kx.Textf("No components match “%s”.", p.Query),
			)
		}),
	)
})

// NavButtonStyle holds the styles of NavButton.
type NavButtonStyle struct {
	Item   st.Style
	Active st.Style
	Row    st.Style
	Label  st.Style
	Count  st.Style
}

var navButtonStyle = func() NavButtonStyle {
	item := st.S().
		Display(st.DisplayBlock).
		Width(st.Pct(100)).
		Padding(0, 1).
		Border(st.EmptyBorder()).
		Foreground(muted).
		Hover(st.S().Background(st.RGB(45, 52, 72)).Foreground(white)).
		Focus(st.S().
			Background(st.RGB(55, 65, 95)).
			Foreground(white).
			Bold(true))

	return NavButtonStyle{
		Item:   item,
		Active: item.Background(st.RGB(50, 70, 120)).Foreground(white).Bold(true),
		Row: st.S().
			Display(st.DisplayFlex).
			FlexDirection(st.FlexRow).
			JustifyContent(st.JustifyBetween).
			Width(st.Pct(100)),
		Label: st.S().Flex(0, 0),
		Count: st.S().
			Flex(0, 0).
			Margin(0, 0, 0, 1).
			Foreground(st.RGB(130, 142, 165)),
	}
}()

// NavButtonProps configures NavButton.
type NavButtonProps struct {
	Key     string
	ID      string
	Name    string
	Count   int
	Active  bool
	OnPress func()
}

// NavButton is one category entry in the sidebar with its component count.
var NavButton = kx.FC("NavButton", func(p NavButtonProps) kx.Node {
	s := navButtonStyle

	style := s.Item
	if p.Active {
		style = s.Active
	}

	return ui.Button(ui.ButtonProps{
		Key:     p.Key,
		ID:      p.ID,
		Style:   style,
		OnPress: p.OnPress,
	},
		ui.Box.Style(s.Row,
			ui.Span.Style(s.Label,
				kx.Text(p.Name),
			),
			ui.Span(ui.SpanProps{ID: p.ID + "-count", Style: s.Count},
				kx.Textf("%d", p.Count),
			),
		))
})

// CardStyle holds the styles of Card.
type CardStyle struct {
	Box     st.Style
	Head    st.Style
	Title   st.Style
	Tag     st.Style
	Summary st.Style
	Stage   st.Style
}

var cardStyle = CardStyle{
	Box: st.S().
		Display(st.DisplayBlock).
		Width(st.Cells(44)).
		Margin(0, 1, 1, 0).
		Padding(0, 1).
		Border(st.RoundedBorder(), line).
		Background(cardBg),
	Head: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		JustifyContent(st.JustifyBetween),
	Title:   st.S().Foreground(white).Bold(true),
	Tag:     st.S().Foreground(link),
	Summary: st.S().Foreground(muted).Margin(1, 0, 0, 0),
	Stage: st.S().
		Margin(1, 0, 0, 0).
		Padding(1, 1).
		Background(stageBg),
}

// CardProps configures Card.
type CardProps struct {
	Key   string
	Entry entry
}

// Card presents one catalog entry with its live demo.
var Card = kx.FC("Card", func(p CardProps) kx.Node {
	s := cardStyle

	return ui.Box(ui.BoxProps{ID: "card-" + p.Entry.ID, Style: s.Box},
		ui.Box.Style(s.Head,
			ui.Span.Style(s.Title,
				kx.Text(p.Entry.Name),
			),
			ui.Span.Style(s.Tag,
				kx.Text(p.Entry.Tag),
			),
		),
		ui.Box.Style(s.Summary,
			kx.Text(p.Entry.Summary),
		),
		ui.Box.Style(s.Stage, p.Entry.Demo()),
	)
})

// BoxDemoStyle holds the styles of BoxDemo.
type BoxDemoStyle struct {
	Row st.Style
}

var boxDemoStyle = BoxDemoStyle{Row: rowStyle}

// BoxDemo shows flex growth between sibling boxes.
var BoxDemo = kx.FC("BoxDemo", func(kx.NoProps) kx.Node {
	s := boxDemoStyle

	return ui.Box(ui.BoxProps{ID: "demo-box", Style: s.Row},
		Swatch.Props(SwatchProps{Grow: 1, Bg: st.RGB(40, 110, 120), Text: "grow 1"}),
		Swatch.Props(SwatchProps{Grow: 2, Bg: st.RGB(50, 90, 150), Text: "grow 2"}),
		Swatch.Props(SwatchProps{Grow: 1, Bg: st.RGB(150, 100, 30), Text: "grow 1"}),
	)
})

// SwatchStyle holds the styles of Swatch.
type SwatchStyle struct {
	Box st.Style
}

var swatchStyle = SwatchStyle{
	Box: st.S().
		Padding(0, 1).
		Margin(0, 1, 0, 0).
		Foreground(white),
}

// SwatchProps configures Swatch.
type SwatchProps struct {
	Grow int
	Bg   color.Color
	Text string
}

// Swatch is a colored box that grows by the given flex factor.
var Swatch = kx.FC("Swatch", func(p SwatchProps) kx.Node {
	s := swatchStyle

	return ui.Box.Style(
		s.Box.Flex(p.Grow, 1, st.Cells(0)).Background(p.Bg),
		kx.Text(p.Text),
	)
})

// SpanDemoStyle holds the styles of SpanDemo.
type SpanDemoStyle struct {
	Strong st.Style
}

var spanDemoStyle = SpanDemoStyle{
	Strong: st.S().Foreground(accent).Bold(true),
}

// SpanDemo shows an inline styled span and a line break.
var SpanDemo = kx.FC("SpanDemo", func(kx.NoProps) kx.Node {
	s := spanDemoStyle

	return ui.Box(ui.BoxProps{ID: "demo-span"},
		ui.Span.Style(s.Strong,
			kx.Text("Kite"),
		),
		kx.Text(" draws every widget"),
		ui.Br(ui.BrProps{}),
		kx.Text("on its own line."),
	)
})

// LabelDemoStyle holds the styles of LabelDemo.
type LabelDemoStyle struct {
	Stack st.Style
	Field st.Style
	Hint  st.Style
}

var labelDemoStyle = LabelDemoStyle{
	Stack: stackStyle,
	Field: fieldStyle,
	Hint:  hintStyle,
}

// LabelDemo shows a label that focuses the control it names.
var LabelDemo = kx.FC("LabelDemo", func(kx.NoProps) kx.Node {
	s := labelDemoStyle

	return ui.Box.Style(s.Stack,
		Labeled.Props(LabeledProps{ID: "demo-label-input", Text: "Email address"},
			ui.Input(ui.InputProps{
				ID:          "demo-label-input",
				Placeholder: "you@example.com",
				Style:       s.Field,
			}),
		),
		ui.Span.Style(s.Hint,
			kx.Text("Click the label to focus the field."),
		),
	)
})

// LabeledStyle holds the styles of Labeled.
type LabeledStyle struct {
	Column st.Style
	Label  st.Style
}

var labeledStyle = LabeledStyle{
	Column: columnStyle,
	Label:  st.S().Foreground(muted),
}

// LabeledProps configures Labeled.
type LabeledProps struct {
	ID   string
	Text string
}

// Labeled puts a caption above a control and ties them together, so clicking
// the caption focuses the control with the given ID.
var Labeled = kx.FCC("Labeled", func(p LabeledProps, children ...kx.Node) kx.Node {
	s := labeledStyle

	return ui.Box.Style(s.Column,
		ui.Label(ui.LabelProps{
			ID:    p.ID + "-label",
			For:   p.ID,
			Style: s.Label,
		},
			kx.Text(p.Text),
		),
		kx.Fragment(children...),
	)
})

// ListDemoStyle holds the styles of ListDemo.
type ListDemoStyle struct {
	Row  st.Style
	Half st.Style
}

var listDemoStyle = ListDemoStyle{
	Row:  rowStyle.AlignItems(st.AlignStart),
	Half: st.S().Flex(1, 1, st.Cells(0)),
}

// ListDemo shows an unordered and an ordered list side by side.
var ListDemo = kx.FC("ListDemo", func(kx.NoProps) kx.Node {
	s := listDemoStyle

	return ui.Box(ui.BoxProps{ID: "demo-lists", Style: s.Row},
		ui.Box.Style(s.Half,
			ui.UL(ui.ULProps{ID: "demo-ul"},
				kx.Map(bullets, func(text string, _ int) kx.Node {
					return ui.LI(ui.LIProps{Key: text},
						kx.Text(text),
					)
				}),
			),
		),
		ui.Box.Style(s.Half,
			ui.OL(ui.OLProps{ID: "demo-ol"},
				kx.Map(steps, func(text string, _ int) kx.Node {
					return ui.LI(ui.LIProps{Key: text},
						kx.Text(text),
					)
				}),
			),
		),
	)
})

// ButtonDemoStyle holds the styles of ButtonDemo.
type ButtonDemoStyle struct {
	Stack   st.Style
	Row     st.Style
	Primary st.Style
	Quiet   st.Style
	Hint    st.Style
}

var buttonDemoStyle = ButtonDemoStyle{
	Stack:   stackStyle,
	Row:     rowStyle,
	Primary: primaryButtonStyle,
	Quiet:   quietButtonStyle,
	Hint:    hintStyle,
}

// ButtonDemo shows a counter button, a reset button and a disabled button.
var ButtonDemo = kx.FC("ButtonDemo", func(kx.NoProps) kx.Node {
	s := buttonDemoStyle
	clicks, setClicks := kx.UseState(0)

	increment := func() {
		setClicks(clicks() + 1)
	}

	reset := func() {
		setClicks(0)
	}

	return ui.Box.Style(s.Stack,
		ui.Box.Style(s.Row,
			ui.Button(ui.ButtonProps{
				ID:      "demo-button",
				Style:   s.Primary,
				OnPress: increment,
			},
				kx.Textf("Clicks: %d", clicks()),
			),
			ui.Button(ui.ButtonProps{
				ID:      "demo-button-reset",
				Style:   s.Quiet,
				OnPress: reset,
			},
				kx.Text("Reset"),
			),
			ui.Button(ui.ButtonProps{
				ID:       "demo-button-disabled",
				Style:    s.Quiet,
				Disabled: true,
			},
				kx.Text("Disabled"),
			),
		),
		ui.Span.Style(s.Hint,
			kx.Text("Tab moves between buttons; Enter presses."),
		),
	)
})

// InputDemoStyle holds the styles of InputDemo.
type InputDemoStyle struct {
	Stack  st.Style
	Column st.Style
	Field  st.Style
	Hint   st.Style
}

var inputDemoStyle = InputDemoStyle{
	Stack:  stackStyle,
	Column: columnStyle,
	Field:  fieldStyle,
	Hint:   hintStyle,
}

// InputDemo shows a text input and a password input with live feedback.
var InputDemo = kx.FC("InputDemo", func(kx.NoProps) kx.Node {
	s := inputDemoStyle
	name, setName := kx.UseState("")
	secret, setSecret := kx.UseState("")

	greeting := "Type your name above."
	if name() != "" {
		greeting = "Hello, " + name() + "!"
	}

	return ui.Box.Style(s.Stack,
		Labeled.Props(LabeledProps{ID: "demo-name", Text: "Name"},
			ui.Input(ui.InputProps{
				ID:            "demo-name",
				Placeholder:   "Ada Lovelace",
				Style:         s.Field,
				OnValueChange: setName,
			}),
		),
		Labeled.Props(LabeledProps{ID: "demo-secret", Text: "Passphrase"},
			ui.Input(ui.InputProps{
				ID:            "demo-secret",
				Placeholder:   "At least 8 characters",
				Password:      true,
				Style:         s.Field,
				OnValueChange: setSecret,
			}),
		),
		ui.Box.Style(s.Column,
			ui.Box(ui.BoxProps{ID: "demo-greeting", Style: s.Hint},
				kx.Text(greeting),
			),
			ui.Box(ui.BoxProps{ID: "demo-secret-count", Style: s.Hint},
				kx.Textf("%d characters in the passphrase.",
					utf8.RuneCountInString(secret())),
			),
		),
	)
})

// TextAreaDemoStyle holds the styles of TextAreaDemo.
type TextAreaDemoStyle struct {
	Stack st.Style
	Area  st.Style
	Hint  st.Style
}

var textAreaDemoStyle = TextAreaDemoStyle{
	Stack: stackStyle,
	Area:  fieldStyle.Height(st.Cells(4)),
	Hint:  hintStyle,
}

// TextAreaDemo shows a multi-line field with a character counter.
var TextAreaDemo = kx.FC("TextAreaDemo", func(kx.NoProps) kx.Node {
	s := textAreaDemoStyle
	bio, setBio := kx.UseState("")

	return ui.Box.Style(s.Stack,
		Labeled.Props(LabeledProps{ID: "demo-bio", Text: "Bio"},
			ui.TextArea(ui.TextAreaProps{
				ID:            "demo-bio",
				Placeholder:   "Tell us about yourself",
				Style:         s.Area,
				OnValueChange: setBio,
			}),
		),
		ui.Box(ui.BoxProps{ID: "demo-bio-count", Style: s.Hint},
			kx.Textf("%d / %d characters", utf8.RuneCountInString(bio()), bioLimit),
		),
	)
})

// CheckboxDemoStyle holds the styles of CheckboxDemo.
type CheckboxDemoStyle struct {
	Stack  st.Style
	Column st.Style
	Row    st.Style
	Gap    st.Style
	Hint   st.Style
}

var checkboxDemoStyle = CheckboxDemoStyle{
	Stack:  stackStyle,
	Column: columnStyle,
	Row:    rowStyle,
	Gap:    st.S().Margin(0, 1, 0, 0),
	Hint:   hintStyle,
}

// CheckboxDemo shows enabled, disabled and label-linked checkboxes.
var CheckboxDemo = kx.FC("CheckboxDemo", func(kx.NoProps) kx.Node {
	s := checkboxDemoStyle
	news, setNews := kx.UseState(true)
	terms, setTerms := kx.UseState(false)

	return ui.Box.Style(s.Stack,
		ui.Box.Style(s.Column,
			CheckRow.Props(CheckRowProps{
				ID:       "demo-news",
				Label:    "Product news",
				Checked:  news(),
				OnChange: setNews,
			}),
			CheckRow.Props(CheckRowProps{
				ID:       "demo-terms",
				Label:    "Accept the terms",
				Checked:  terms(),
				OnChange: setTerms,
			}),
			ui.Box.Style(s.Row,
				ui.Checkbox(ui.CheckboxProps{
					ID:       "demo-locked",
					Checked:  true,
					Disabled: true,
					Style:    s.Gap,
				}),
				ui.Span.Style(s.Hint,
					kx.Text("Locked option"),
				),
			),
		),
		ui.Box(ui.BoxProps{ID: "demo-checks", Style: s.Hint},
			kx.Textf("News is %s. Terms are %s.", onOff(news()), onOff(terms())),
		),
	)
})

// CheckRowStyle holds the styles of CheckRow.
type CheckRowStyle struct {
	Row st.Style
	Gap st.Style
}

var checkRowStyle = CheckRowStyle{
	Row: rowStyle,
	Gap: st.S().Margin(0, 1, 0, 0),
}

// CheckRowProps configures CheckRow.
type CheckRowProps struct {
	ID       string
	Label    string
	Checked  bool
	OnChange func(checked bool)
}

// CheckRow is a checkbox with a label that toggles it.
var CheckRow = kx.FC("CheckRow", func(p CheckRowProps) kx.Node {
	s := checkRowStyle

	return ui.Box.Style(s.Row,
		ui.Checkbox(ui.CheckboxProps{
			ID:              p.ID,
			Checked:         p.Checked,
			OnCheckedChange: p.OnChange,
			Style:           s.Gap,
		}),
		ui.Label(ui.LabelProps{
			ID:  p.ID + "-label",
			For: p.ID,
		},
			kx.Text(p.Label),
		),
	)
})

// RadioDemoStyle holds the styles of RadioDemo.
type RadioDemoStyle struct {
	Stack  st.Style
	Group  st.Style
	Choice st.Style
	Gap    st.Style
	Hint   st.Style
}

var radioDemoStyle = RadioDemoStyle{
	Stack:  stackStyle,
	Group:  columnStyle,
	Choice: rowStyle,
	Gap:    st.S().Margin(0, 1, 0, 0),
	Hint:   hintStyle,
}

// RadioDemo shows a radio group with a selected plan.
var RadioDemo = kx.FC("RadioDemo", func(kx.NoProps) kx.Node {
	s := radioDemoStyle
	plan, setPlan := kx.UseState("pro")

	return ui.Box.Style(s.Stack,
		ui.RadioGroup(ui.RadioGroupProps{
			ID:            "demo-plan",
			Value:         plan(),
			OnValueChange: setPlan,
			Style:         s.Group,
		},
			kx.Map(plans, func(p option, _ int) kx.Node {
				id := "demo-plan-" + p.Value

				return ui.Box(ui.BoxProps{Key: p.Value, Style: s.Choice},
					ui.Radio(ui.RadioProps{
						ID:    id,
						Name:  "plan",
						Value: p.Value,
						Style: s.Gap,
					}),
					ui.Label(ui.LabelProps{
						ID:  id + "-label",
						For: id,
					},
						kx.Text(p.Name),
					),
				)
			}),
		),
		ui.Box(ui.BoxProps{ID: "demo-plan-value", Style: s.Hint},
			kx.Textf("Selected plan: %s.", plan()),
		),
	)
})

// SelectDemoStyle holds the styles of SelectDemo.
type SelectDemoStyle struct {
	Stack  st.Style
	Select st.Style
	Hint   st.Style
}

var selectDemoStyle = SelectDemoStyle{
	Stack: stackStyle,
	Select: fieldStyle.
		Background(st.RGB(50, 58, 88)).
		Focus(st.S().Background(st.RGB(66, 78, 116))),
	Hint: hintStyle,
}

// SelectDemo shows a dropdown that reports the chosen fruit.
var SelectDemo = kx.FC("SelectDemo", func(kx.NoProps) kx.Node {
	s := selectDemoStyle
	fruit, setFruit := kx.UseState("")

	return ui.Box.Style(s.Stack,
		Labeled.Props(LabeledProps{ID: "demo-fruit", Text: "Favorite fruit"},
			ui.Select(ui.SelectProps{
				ID:            "demo-fruit",
				Value:         fruit(),
				OnValueChange: setFruit,
				Style:         s.Select,
			},
				kx.Map(fruits, func(f option, _ int) kx.Node {
					return ui.Option(ui.OptionProps{
						Key:   f.Value,
						Value: f.Value,
						Text:  f.Name,
					})
				}),
			),
		),
		ui.Box(ui.BoxProps{ID: "demo-fruit-value", Style: s.Hint},
			kx.Text(fruitSummary(fruit())),
		),
	)
})

// TableDemoStyle holds the styles of TableDemo.
type TableDemoStyle struct {
	Table st.Style
	Cell  st.Style
	Head  st.Style
	Foot  st.Style
}

var tableDemoStyle = func() TableDemoStyle {
	cell := st.S().Padding(0, 1)

	return TableDemoStyle{
		Table: st.S().
			Width(st.Pct(100)).
			Border(st.SingleBorder(), line).
			BorderCollapse(st.BorderCollapse),
		Cell: cell,
		Head: cell.Bold(true).Background(st.RGB(45, 52, 72)),
		Foot: cell.Foreground(muted),
	}
}()

// TableDemo shows a table with a header, body rows and a spanning footer.
var TableDemo = kx.FC("TableDemo", func(kx.NoProps) kx.Node {
	s := tableDemoStyle

	return ui.Table(ui.TableProps{ID: "demo-table", Style: s.Table},
		ui.THead(ui.THeadProps{},
			ui.TR(ui.TRProps{},
				kx.Map(tableHeads, func(text string, _ int) kx.Node {
					return ui.TH(ui.THProps{Key: text, Style: s.Head},
						kx.Text(text),
					)
				}),
			),
		),
		ui.TBody(ui.TBodyProps{},
			kx.Map(tableRows, func(r tableRow, _ int) kx.Node {
				return ui.TR(ui.TRProps{Key: r.Name},
					ui.TD.Style(s.Cell,
						kx.Text(r.Name),
					),
					ui.TD.Style(s.Cell,
						kx.Text(r.Role),
					),
					ui.TD.Style(s.Cell,
						kx.Text(r.Port),
					),
				)
			}),
		),
		ui.TFoot(ui.TFootProps{},
			ui.TR(ui.TRProps{},
				ui.TD(ui.TDProps{Style: s.Foot, ColSpan: 3},
					kx.Text("3 packages"),
				),
			),
		),
	)
})

// OverlayDemoStyle holds the styles of OverlayDemo.
type OverlayDemoStyle struct {
	Row st.Style
	Btn st.Style
}

var overlayDemoStyle = OverlayDemoStyle{
	Row: rowStyle,
	Btn: quietButtonStyle,
}

// OverlayDemo shows a tip anchored to a button that flips when space runs out.
var OverlayDemo = kx.FC("OverlayDemo", func(kx.NoProps) kx.Node {
	s := overlayDemoStyle
	open, setOpen := kx.UseState(false)
	anchor := kx.UseRef[dom.Element](nil)

	toggle := func() {
		setOpen(!open())
	}

	return ui.Box.Style(s.Row,
		ui.Button(ui.ButtonProps{
			ID:      "demo-tip-button",
			Ref:     anchor,
			Style:   s.Btn,
			OnPress: toggle,
		},
			kx.Text("Toggle tip"),
		),
		kx.If(open() && anchor.Current != nil, func() kx.Node {
			return AnchoredTip.Props(AnchoredTipProps{Anchor: anchor.Current})
		}),
	)
})

// AnchoredTipStyle holds the styles of AnchoredTip.
type AnchoredTipStyle struct {
	Tip st.Style
}

var anchoredTipStyle = AnchoredTipStyle{
	Tip: st.S().
		Width(st.Cells(30)).
		Padding(0, 1).
		Border(st.SingleBorder(), amber).
		Background(st.RGB(40, 36, 28)).
		Foreground(white).
		PositionArea(st.PositionAreaBottomStart).
		PositionTryFallbacks(st.AnchorFallbackFlipBlock),
}

// AnchoredTipProps configures AnchoredTip.
type AnchoredTipProps struct {
	Anchor dom.Element
}

// AnchoredTip is a popover shown below its anchor that flips when space runs out.
var AnchoredTip = kx.FC("AnchoredTip", func(p AnchoredTipProps) kx.Node {
	s := anchoredTipStyle
	tip := kx.UseRef[dom.Element](nil)

	kx.UseLayoutEffect(func() {
		if tip.Current != nil {
			_ = tip.Current.ShowPopover(dom.PopoverOptions{Source: p.Anchor})
		}
	})

	return ui.Box(ui.BoxProps{
		ID:      "demo-tip",
		Ref:     tip,
		Popover: dom.PopoverManual,
		Style:   s.Tip,
	},
		kx.Text("Popovers sit next to their anchor and flip when space runs out."),
	)
})

// DialogDemoStyle holds the styles of DialogDemo.
type DialogDemoStyle struct {
	Row     st.Style
	Result  st.Style
	Primary st.Style
}

var dialogDemoStyle = DialogDemoStyle{
	Row:     rowStyle,
	Result:  hintStyle,
	Primary: primaryButtonStyle,
}

// DialogDemo shows a modal dialog that closes on Escape or a choice.
var DialogDemo = kx.FC("DialogDemo", func(kx.NoProps) kx.Node {
	s := dialogDemoStyle
	open, setOpen := kx.UseState(false)
	result, setResult := kx.UseState("No decision yet.")

	decide := func(text string) func() {
		return func() {
			setResult(text)
			setOpen(false)
		}
	}

	show := func() {
		setOpen(true)
	}

	return ui.Box(ui.BoxProps{},
		ui.Box.Style(s.Row,
			ui.Button(ui.ButtonProps{
				ID:      "demo-dialog-open",
				Style:   s.Primary,
				OnPress: show,
			},
				kx.Text("Reset settings…"),
			),
		),
		ui.Box(ui.BoxProps{ID: "demo-dialog-result", Style: s.Result},
			kx.Text(result()),
		),
		kx.If(open(), func() kx.Node {
			return ResetDialog.Props(ResetDialogProps{
				OnDismiss: decide("Dismissed the dialog."),
				OnCancel:  decide("Kept your settings."),
				OnConfirm: decide("Settings were reset."),
			})
		}),
	)
})

// ResetDialogStyle holds the styles of ResetDialog.
type ResetDialogStyle struct {
	Panel   st.Style
	Column  st.Style
	Heading st.Style
	Body    st.Style
	Actions st.Style
	Primary st.Style
	Quiet   st.Style
}

var resetDialogStyle = ResetDialogStyle{
	Panel: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		Width(st.Cells(40)).
		Padding(1, 2).
		Border(st.SingleBorder(), accent).
		Background(st.RGB(40, 46, 66)),
	Column:  columnStyle,
	Heading: st.S().Bold(true).Foreground(white),
	Body:    hintStyle,
	Actions: rowStyle.Margin(1, 0, 0, 0).JustifyContent(st.JustifyEnd),
	Primary: primaryButtonStyle,
	Quiet:   quietButtonStyle,
}

// ResetDialogProps configures ResetDialog.
type ResetDialogProps struct {
	OnDismiss func()
	OnCancel  func()
	OnConfirm func()
}

// ResetDialog asks for confirmation and dismisses itself on Escape.
var ResetDialog = kx.FC("ResetDialog", func(p ResetDialogProps) kx.Node {
	s := resetDialogStyle

	handleClose := func(event.Event) {
		p.OnDismiss()
	}

	return ui.Dialog(ui.DialogProps{
		ID:      "demo-dialog",
		Open:    true,
		Modal:   true,
		ZIndex:  100,
		OnClose: handleClose,
	},
		ui.Box.Style(s.Panel,
			ui.Box.Style(s.Column,
				ui.Span.Style(s.Heading,
					kx.Text("Reset settings?"),
				),
			),
			ui.Box.Style(s.Column,
				ui.Span.Style(s.Body,
					kx.Text("Every option returns to its default. "+
						"Press Escape to keep your settings."),
				),
			),
			ui.Box.Style(s.Actions,
				ui.Button(ui.ButtonProps{
					ID:      "demo-dialog-cancel",
					Style:   s.Quiet,
					OnPress: p.OnCancel,
				},
					kx.Text("Cancel"),
				),
				ui.Button(ui.ButtonProps{
					ID:      "demo-dialog-confirm",
					Style:   s.Primary,
					OnPress: p.OnConfirm,
				},
					kx.Text("Reset"),
				),
			),
		),
	)
})

// CanvasDemoStyle styles the sparkline and its chart hint.
type CanvasDemoStyle struct {
	// Column stacks the plot above the hint.
	Column st.Style
	// Stroke colors the sample line.
	Stroke color.Color
	// Hint styles the full example path.
	Hint st.Style
}

var canvasDemoStyle = CanvasDemoStyle{
	Column: columnStyle,
	Stroke: accent,
	Hint:   hintStyle,
}

// CanvasDemo plots a fixed series using Braille dots.
var CanvasDemo = kx.FC("CanvasDemo", func(kx.NoProps) kx.Node {
	s := canvasDemoStyle
	ref := kx.UseRef[*element.CanvasElement](nil)
	kx.UseLayoutEffect(func() {
		if ref.Current == nil {
			return
		}
		ctx := ref.Current.Context()
		ctx.Color, _ = color.NRGBAModel.Convert(s.Stroke).(color.NRGBA)
		size := ctx.Size()
		samples := [...]int{1, 3, 2, 5, 4, 0, 2, 6, 3, 4, 2, 5, 7, 3, 4, 6}
		var previous geom.CellPoint
		for i, value := range samples {
			point := geom.CellPoint{
				X: i * (size.Width - 1) / (len(samples) - 1),
				Y: size.Height - 1 - value,
			}
			if i > 0 {
				ctx.Line(previous, point)
			}
			previous = point
		}
	})

	return ui.Box.Style(s.Column,
		ui.Canvas(ui.CanvasProps{
			ID:     "demo-canvas",
			Ref:    ref,
			Width:  76,
			Height: 8,
			Mode:   element.CanvasBraille,
		}),
		ui.Box.Style(s.Hint,
			kx.Text("Full charts: examples/term/canvas"),
		),
	)
})

type category struct{ ID, Name string }

var startCategory = flag.String("category", "all", "category the gallery starts on")

func initialCategory() string {
	for _, c := range categories {
		if c.ID == *startCategory {
			return c.ID
		}
	}

	return "all"
}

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
	{
		"box", "layout", "Box", "ui.Box",
		"The basic container. Lay children out with flexbox, grid or blocks, " +
			"and add padding, borders and scrolling.",
		BoxDemo,
	},
	{
		"span", "text", "Span and Br", "ui.Span",
		"Span styles part of a line. Br breaks the line where you want it.",
		SpanDemo,
	},
	{
		"label", "text", "Label", "ui.Label",
		"Captions a control. Clicking the label focuses or toggles the control " +
			"it names.",
		LabelDemo,
	},
	{
		"lists", "text", "Lists", "ui.UL",
		"UL draws bullets, OL numbers its items, and LI is one entry.",
		ListDemo,
	},
	{
		"button", "forms", "Button", "ui.Button",
		"Runs an action on click, Enter or Space. Style hover, focus, active " +
			"and disabled states.",
		ButtonDemo,
	},
	{
		"input", "forms", "Input", "ui.Input",
		"A single-line field with a placeholder, selection, clipboard support " +
			"and an optional password mask.",
		InputDemo,
	},
	{
		"textarea", "forms", "TextArea", "ui.TextArea",
		"A multi-line field that wraps long lines and follows the caret.",
		TextAreaDemo,
	},
	{
		"checkbox", "forms", "Checkbox", "ui.Checkbox",
		"A box that toggles on and off with a click or Space.",
		CheckboxDemo,
	},
	{
		"radio", "forms", "RadioGroup", "ui.RadioGroup",
		"Radios share one selection. Arrow keys move between them.",
		RadioDemo,
	},
	{
		"select", "forms", "Select", "ui.Select",
		"Pick one option from a menu that opens below the control, or above it " +
			"when there is no room.",
		SelectDemo,
	},
	{
		"table", "display", "Table", "ui.Table",
		"Rows and columns that share widths. Cells can span columns and rows. " +
			"Built from THead, TBody, TFoot, TR, TH and TD.",
		TableDemo,
	},
	{
		"popover", "overlays", "Popover", "ui.Box",
		"A popover anchored to another element. It flips to the other side when " +
			"space runs out.",
		OverlayDemo,
	},
	{
		"dialog", "overlays", "Dialog", "ui.Dialog",
		"A modal dialog that traps focus and closes on Escape. Render it with " +
			"Open and Modal set.",
		DialogDemo,
	},
	{
		"canvas", "display", "Canvas · Sparkline", "ui.Canvas",
		"Plot a series with eight Braille dots per terminal cell.",
		CanvasDemo,
	},
}

type option struct{ Value, Name string }

var plans = []option{
	{"free", "Free"},
	{"pro", "Pro"},
	{"team", "Team"},
}

var fruits = []option{
	{"apple", "Apple"},
	{"banana", "Banana"},
	{"cherry", "Cherry"},
	{"elderberry", "Elderberry"},
}

type tableRow struct{ Name, Role, Port string }

var tableHeads = []string{"Package", "Role", "Port"}

var tableRows = []tableRow{
	{"term", "Terminal", "Cells"},
	{"gfx", "Desktop and web", "GPU"},
	{"kitex", "Components", "Shared"},
}

var bullets = []string{"Flexbox", "Grid", "Overflow"}

var steps = []string{"Mount", "Layout", "Paint"}

const bioLimit = 140

func filterEntries(category, query string) []entry {
	q := strings.ToLower(strings.TrimSpace(query))

	var out []entry
	for _, e := range entries {
		if category != "all" && e.Category != category {
			continue
		}

		haystack := strings.ToLower(e.Name + " " + e.Tag + " " + e.Summary)
		if q != "" && !strings.Contains(haystack, q) {
			continue
		}

		out = append(out, e)
	}

	return out
}

func countIn(category string) int {
	return len(filterEntries(category, ""))
}

func onOff(on bool) string {
	if on {
		return "on"
	}

	return "off"
}

func fruitSummary(value string) string {
	for _, f := range fruits {
		if f.Value == value {
			return "You picked " + f.Name + "."
		}
	}

	return "Nothing chosen yet."
}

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

var columnStyle = st.S().Display(st.DisplayFlex).FlexDirection(st.FlexColumn)

var stackStyle = columnStyle.Gap(1, 0)

var rowStyle = st.S().
	Display(st.DisplayFlex).
	FlexDirection(st.FlexRow).
	AlignItems(st.AlignCenter)

var hintStyle = st.S().Foreground(muted)

var fieldStyle = st.S().
	Width(st.Pct(100)).
	Padding(0, 1).
	Border(st.EmptyBorder()).
	Background(st.RGB(40, 46, 64)).
	Focus(st.S().Background(st.RGB(58, 68, 98)))

var primaryButtonStyle = st.S().
	Padding(0, 2).
	Margin(0, 1, 0, 0).
	Border(st.EmptyBorder()).
	Background(st.RGB(60, 90, 170)).
	Foreground(white).
	Hover(st.S().Background(st.RGB(80, 115, 205))).
	Focus(st.S().
		Background(st.RGB(95, 135, 235)).
		Bold(true).
		Underline(true)).
	Active(st.S().Background(st.RGB(45, 70, 135))).
	Disabled(st.S().Foreground(st.RGB(110, 115, 130)))

var quietButtonStyle = st.S().
	Padding(0, 2).
	Margin(0, 1, 0, 0).
	Border(st.EmptyBorder()).
	Background(st.RGB(55, 60, 78)).
	Foreground(white).
	Hover(st.S().Background(st.RGB(75, 82, 105))).
	Focus(st.S().
		Background(st.RGB(85, 95, 125)).
		Bold(true).
		Underline(true)).
	Disabled(st.S().Foreground(st.RGB(110, 115, 130)))

const (
	snapshotWidth  = 120
	snapshotHeight = 38
)

func main() {
	defer demoutil.SetupLogging()()

	done, err := demoutil.SnapshotOnRequest(App(), snapshotWidth, snapshotHeight)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if done {
		return
	}

	b, err := uv.New()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}

	eng := term.New(b, term.WithMouseMode(term.MouseModeTrack))

	kx.EnableDevMode = true
	root := ui.CreateRoot(eng.Document().Body())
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
