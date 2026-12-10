package main

import (
	"flag"
	"image"
	"image/color"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/examples/gfx/demoutil"
	"github.com/masterkeysrd/kite/examples/gfx/internal/preview"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/kitex"
)

// GalleryStyle holds the styles for the component gallery shell.
type GalleryStyle struct {
	Page    style.Style
	Content style.Style
}

var galleryStyle = GalleryStyle{
	Page: demoutil.ShellPageStyle,
	Content: style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		Flex(1, 1, style.Px(0)).
		Height(style.Pct(100)).
		Padding(20, 24),
}

// App is the component gallery: a category sidebar, a search field and one
// live card per GFX element.
var App = kitex.FC("ComponentGallery", func(kitex.NoProps) kitex.Node {
	s := galleryStyle

	selected, setSelected := kitex.UseState(initialCategory())
	query, setQuery := kitex.UseState("")

	visible := filterEntries(selected(), query())

	return gfx.View.Style(s.Page,
		Sidebar.Props(SidebarProps{Selected: selected(), OnSelect: setSelected}),
		gfx.View.Style(s.Content,
			Header.Props(HeaderProps{
				Shown:   len(visible),
				Total:   len(entries),
				Query:   query(),
				OnQuery: setQuery,
			}),
			EntryGrid.Props(EntryGridProps{Entries: visible, Query: query()}),
		),
	)
})

// SidebarStyle holds the styles for Sidebar.
type SidebarStyle struct {
	Sidebar  style.Style
	Eyebrow  style.Style
	Brand    style.Style
	NavGroup style.Style
	SideNote style.Style
}

var sidebarStyle = SidebarStyle{
	Sidebar: style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		Width(style.Px(190)).
		Height(style.Pct(100)).
		Padding(16).
		Background(demoutil.SidebarBg).
		Border(style.Border{
			Widths: style.Edges{Right: 1},
			Color:  demoutil.SidebarBorder,
		}).
		Color(demoutil.SidebarText),
	Eyebrow: style.S().
		FontSize(11).
		FontWeight(style.FontWeightBold).
		Color(demoutil.Sky),
	Brand: style.S().
		FontSize(22).
		FontWeight(style.FontWeightBold).
		Color(demoutil.White),
	NavGroup: style.S().
		MarginTop(20).
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		RowGap(2),
	SideNote: style.S().
		FontSize(12).
		Color(demoutil.SidebarMuted).
		MarginTop(16),
}

// SidebarProps configures a Sidebar.
type SidebarProps struct {
	Selected string
	OnSelect func(id string)
}

// Sidebar lists the component categories with their counts.
var Sidebar = kitex.FC("Sidebar", func(p SidebarProps) kitex.Node {
	s := sidebarStyle

	return gfx.View.Style(s.Sidebar,
		gfx.View.Style(s.Eyebrow,
			kitex.Text("KITE   /   GFX"),
		),
		gfx.View.Style(s.Brand,
			kitex.Text("Components"),
		),
		gfx.View.Style(s.NavGroup,
			kitex.Map(categories, func(c category, _ int) kitex.Node {
				return CategoryButton.Props(CategoryButtonProps{
					Key:      c.ID,
					Category: c,
					Active:   c.ID == p.Selected,
					OnSelect: p.OnSelect,
				})
			}),
		),
		gfx.View.Style(s.SideNote,
			kitex.Text("Every element in the GFX port, running live."),
		),
	)
})

// CategoryButtonStyle holds the styles for CategoryButton.
type CategoryButtonStyle struct {
	Button style.Style
	Active style.Style
}

var categoryButtonStyle = newCategoryButtonStyle()

func newCategoryButtonStyle() CategoryButtonStyle {
	button := style.S().
		Display(style.DisplayBlock).
		Width(style.Pct(100)).
		TextAlign(style.TextAlignLeft).
		Padding(8, 10).
		Border(style.BorderRounded(0, style.Transparent, 8)).
		FocusVisible(&demoutil.FocusRing).
		Hover(&demoutil.NavHoverStyle)

	return CategoryButtonStyle{
		Button: button,
		Active: button.
			Background(demoutil.NavActiveBg).
			Color(demoutil.Sky).
			FontWeight(style.FontWeightSemiBold),
	}
}

// CategoryButtonProps configures a CategoryButton.
type CategoryButtonProps struct {
	Key      string
	Category category
	Active   bool
	OnSelect func(id string)
}

// CategoryButton selects one category and shows how many entries it holds.
var CategoryButton = kitex.FC("CategoryButton", func(p CategoryButtonProps) kitex.Node {
	s := categoryButtonStyle

	look := s.Button
	if p.Active {
		look = s.Active
	}

	choose := func() {
		p.OnSelect(p.Category.ID)
	}

	return gfx.Button(gfx.ButtonProps{
		ID:      "nav-" + p.Category.ID,
		Style:   look,
		OnPress: choose,
	},
		kitex.Textf("%s  ·  %d", p.Category.Name, countIn(p.Category.ID)),
	)
})

// HeaderStyle holds the styles for Header.
type HeaderStyle struct {
	Header   style.Style
	Title    style.Style
	Subtitle style.Style
	Search   style.Style
}

var headerStyle = newHeaderStyle()

func newHeaderStyle() HeaderStyle {
	searchFocus := style.S().
		Background(demoutil.White).
		Border(style.BorderRounded(1, demoutil.Accent, 8)).
		Media(demoutil.DarkQuery, style.S().
			Background(demoutil.DarkSurfaceBg).
			Border(style.BorderRounded(1, demoutil.Sky, 8)))

	return HeaderStyle{
		Header: style.S().
			Display(style.DisplayFlex).
			JustifyContent(style.JustifyBetween).
			AlignItems(style.AlignCenter).
			MarginBottom(16),
		Title:    style.S().FontSize(26).FontWeight(style.FontWeightBold),
		Subtitle: demoutil.SubtitleStyle.MarginTop(2),
		Search: style.S().
			Width(style.Px(220)).
			Background(demoutil.White).
			Border(style.BorderRounded(1, demoutil.Border, 8)).
			Focus(&searchFocus).
			Media(demoutil.DarkQuery, style.S().
				Background(demoutil.DarkSurfaceBg).
				Color(demoutil.DarkInk).
				Border(style.BorderRounded(1, demoutil.DarkLine, 8))),
	}
}

// HeaderProps configures a Header.
type HeaderProps struct {
	Shown   int
	Total   int
	Query   string
	OnQuery func(query string)
}

// Header shows the title, the match count and the search field.
var Header = kitex.FC("Header", func(p HeaderProps) kitex.Node {
	s := headerStyle

	return gfx.View.Style(s.Header,
		gfx.View(gfx.ViewProps{},
			gfx.View.Style(s.Title,
				kitex.Text("Component gallery"),
			),
			gfx.View(gfx.ViewProps{ID: "count", Style: s.Subtitle},
				kitex.Textf("%d of %d components", p.Shown, p.Total),
			),
		),
		gfx.TextInput(gfx.TextInputProps{
			ID:              "search",
			Placeholder:     "Search components",
			AccessibleLabel: "Search components",
			Value:           p.Query,
			Style:           s.Search,
			OnChange:        p.OnQuery,
		}),
	)
})

// EntryGridStyle holds the styles for EntryGrid.
type EntryGridStyle struct {
	Grid  style.Style
	Empty style.Style
}

var entryGridStyle = EntryGridStyle{
	Grid: style.S().
		Display(style.DisplayFlex).
		FlexWrap(style.FlexWrapOn).
		AlignContent(style.AlignStart).
		Flex(1, 1, style.Px(0)).
		OverflowY(style.OverflowAuto).
		OverflowX(style.OverflowHidden),
	Empty: style.S().Color(demoutil.Muted).Padding(24),
}

// EntryGridProps configures an EntryGrid.
type EntryGridProps struct {
	Entries []entry
	Query   string
}

// EntryGrid lays out one card per entry, or a note when none match.
var EntryGrid = kitex.FC("EntryGrid", func(p EntryGridProps) kitex.Node {
	s := entryGridStyle

	return gfx.View(gfx.ViewProps{ID: "grid", Style: s.Grid},
		kitex.Map(p.Entries, func(e entry, _ int) kitex.Node {
			return GalleryCard.Props(galleryCardProps{Key: e.ID, Entry: e})
		}),
		kitex.If(len(p.Entries) == 0, func() kitex.Node {
			return gfx.View(gfx.ViewProps{ID: "empty", Style: s.Empty},
				kitex.Textf("No components match “%s”.", p.Query),
			)
		}),
	)
})

// GalleryCardStyle holds the styles for one gallery card.
type GalleryCardStyle struct {
	Card    style.Style
	Summary style.Style
	Stage   style.Style
}

var galleryCardStyle = GalleryCardStyle{
	Card: style.S().
		Display(style.DisplayBlock).
		Width(style.Px(336)).
		Margin(0, 16, 16, 0),
	Summary: style.S().
		FontSize(13).
		Color(demoutil.Muted).
		MarginTop(6).
		Media(demoutil.DarkQuery, style.S().Color(demoutil.DarkMuted)),
	Stage: demoutil.StageStyle.
		MarginTop(12).
		Border(style.BorderRounded(1, demoutil.Line, 10)).
		Media(demoutil.DarkQuery, style.S().
			Border(style.BorderRounded(1, demoutil.DarkLine, 10))),
}

type galleryCardProps struct {
	Key   string
	Entry entry
}

// GalleryCard wraps one entry's demo in a titled section card.
var GalleryCard = kitex.FC("GalleryCard", func(p galleryCardProps) kitex.Node {
	s := galleryCardStyle
	e := p.Entry

	return demoutil.SectionCard.Props(demoutil.SectionCardProps{
		ID:    "card-" + e.ID,
		Title: e.Name,
		Tag:   e.Tag,
		Style: s.Card,
	},
		gfx.View.Style(s.Summary,
			kitex.Text(e.Summary),
		),
		gfx.View.Style(s.Stage,
			e.Demo(),
		),
	)
})

// Shared building blocks reused by the demo styles below.
var (
	columnStyle  = demoutil.ColumnStyle
	rowStyle     = demoutil.RowStyle
	hintStyle    = demoutil.HintStyle
	fullStyle    = style.S().Width(style.Pct(100))
	quietStyle   = demoutil.QuietButtonStyle
	primaryStyle = demoutil.PrimaryButtonStyle.Padding(7, 12)
)

// SwatchStyle holds the styles for a Swatch.
type SwatchStyle struct {
	Box style.Style
}

var swatchStyle = SwatchStyle{
	Box: style.S().
		Padding(12, 8).
		FontSize(12).
		Color(demoutil.White).
		Border(style.BorderRounded(0, style.Transparent, 8)),
}

type swatchProps struct {
	Key    string
	Weight int
	Color  string
	Text   string
}

// Swatch is a colored flex item that grows by Weight.
var Swatch = kitex.FC("Swatch", func(p swatchProps) kitex.Node {
	s := swatchStyle

	box := s.Box.
		Flex(float32(p.Weight), 1, style.Px(0)).
		Background(style.Hex(p.Color))

	return gfx.View.Style(box,
		kitex.Text(p.Text),
	)
})

// ViewDemoStyle holds the styles for ViewDemo.
type ViewDemoStyle struct {
	Row style.Style
}

var viewDemoStyle = ViewDemoStyle{Row: rowStyle}

// ViewDemo shows flex items sharing a row.
var ViewDemo = kitex.FC("ViewDemo", func(kitex.NoProps) kitex.Node {
	s := viewDemoStyle

	return gfx.View(gfx.ViewProps{ID: "demo-view", Style: s.Row},
		Swatch.Props(swatchProps{Key: "a", Weight: 1, Color: "#116f73", Text: "grow 1"}),
		Swatch.Props(swatchProps{Key: "b", Weight: 2, Color: "#2f7f9c", Text: "grow 2"}),
		Swatch.Props(swatchProps{Key: "c", Weight: 1, Color: "#c77d0a", Text: "grow 1"}),
	)
})

type blockProps struct {
	Style style.Style
	Text  string
}

// Block is a View wrapping one styled Text.
var Block = kitex.FC("Block", func(p blockProps) kitex.Node {
	return gfx.View(gfx.ViewProps{},
		gfx.Text.Style(p.Style,
			kitex.Text(p.Text),
		),
	)
})

// TextDemoStyle holds the styles for TextDemo.
type TextDemoStyle struct {
	Column  style.Style
	Heading style.Style
	Body    style.Style
	Small   style.Style
}

var textDemoStyle = TextDemoStyle{
	Column:  columnStyle,
	Heading: style.S().FontSize(20).FontWeight(style.FontWeightBold),
	Body:    style.S().LineHeight(1.4),
	Small:   style.S().FontSize(12).Color(demoutil.Muted),
}

// TextDemo shows text sizes, weights and wrapping.
var TextDemo = kitex.FC("TextDemo", func(kitex.NoProps) kitex.Node {
	s := textDemoStyle

	return gfx.View(gfx.ViewProps{ID: "demo-text", Style: s.Column},
		Block.Props(blockProps{Style: s.Heading, Text: "Heading"}),
		Block.Props(blockProps{
			Style: s.Body,
			Text:  "Body text wraps to the width of its container and keeps its line height.",
		}),
		Block.Props(blockProps{Style: s.Small, Text: "Small and muted."}),
	)
})

// SpanDemoStyle holds the styles for SpanDemo.
type SpanDemoStyle struct {
	Strong style.Style
}

var spanDemoStyle = SpanDemoStyle{
	Strong: style.S().
		FontWeight(style.FontWeightBold).
		Color(demoutil.Accent).
		Media(demoutil.DarkQuery, style.S().Color(demoutil.Sky)),
}

// SpanDemo shows inline styling and a forced line break.
var SpanDemo = kitex.FC("SpanDemo", func(kitex.NoProps) kitex.Node {
	s := spanDemoStyle

	return gfx.View(gfx.ViewProps{ID: "demo-span"},
		gfx.Span.Style(s.Strong,
			kitex.Text("Kite"),
		),
		kitex.Text(" draws every widget"),
		gfx.Br(gfx.BrProps{}),
		kitex.Text("on its own line."),
	)
})

// FieldLabelStyle holds the styles for a FieldLabel.
type FieldLabelStyle struct {
	Label style.Style
}

var fieldLabelStyle = FieldLabelStyle{
	Label: style.S().Display(style.DisplayInlineBlock).Cursor(style.CursorPointer),
}

type fieldLabelProps struct {
	ID   string
	Text string
}

// FieldLabel captions the control with the given ID.
var FieldLabel = kitex.FC("FieldLabel", func(p fieldLabelProps) kitex.Node {
	s := fieldLabelStyle

	return gfx.Label(gfx.LabelProps{ID: p.ID + "-label", For: p.ID, Style: s.Label},
		kitex.Text(p.Text),
	)
})

// LabelDemoStyle holds the styles for LabelDemo.
type LabelDemoStyle struct {
	Column style.Style
	Input  style.Style
	Hint   style.Style
}

var labelDemoStyle = LabelDemoStyle{
	Column: columnStyle,
	Input:  fullStyle,
	Hint:   hintStyle,
}

// LabelDemo shows a label that focuses its field.
var LabelDemo = kitex.FC("LabelDemo", func(kitex.NoProps) kitex.Node {
	s := labelDemoStyle

	return gfx.View.Style(s.Column,
		FieldLabel.Props(fieldLabelProps{ID: "demo-label-input", Text: "Email address"}),
		gfx.TextInput(gfx.TextInputProps{
			ID:              "demo-label-input",
			Placeholder:     "you@example.com",
			Style:           s.Input,
			AccessibleLabel: "Email address",
		}),
		gfx.View.Style(s.Hint,
			kitex.Text("Click the label to focus the field."),
		),
	)
})

// ListDemoStyle holds the styles for ListDemo.
type ListDemoStyle struct {
	Row  style.Style
	Grow style.Style
}

var listDemoStyle = ListDemoStyle{
	Row:  rowStyle.AlignItems(style.AlignStart),
	Grow: style.S().Flex(1, 1, style.Px(0)),
}

// ListDemo shows a bulleted and a numbered list.
var ListDemo = kitex.FC("ListDemo", func(kitex.NoProps) kitex.Node {
	s := listDemoStyle

	return gfx.View(gfx.ViewProps{ID: "demo-lists", Style: s.Row},
		gfx.View.Style(s.Grow,
			gfx.UL(gfx.ULProps{ID: "demo-ul"},
				kitex.Map(bulletItems, func(text string, _ int) kitex.Node {
					return gfx.LI(gfx.LIProps{Key: text},
						kitex.Text(text),
					)
				}),
			),
		),
		gfx.View.Style(s.Grow,
			gfx.OL(gfx.OLProps{ID: "demo-ol"},
				kitex.Map(numberedItems, func(text string, _ int) kitex.Node {
					return gfx.LI(gfx.LIProps{Key: text},
						kitex.Text(text),
					)
				}),
			),
		),
	)
})

// ButtonDemoStyle holds the styles for ButtonDemo.
type ButtonDemoStyle struct {
	Column  style.Style
	Row     style.Style
	Primary style.Style
	Quiet   style.Style
	Hint    style.Style
}

var buttonDemoStyle = ButtonDemoStyle{
	Column:  columnStyle,
	Row:     rowStyle,
	Primary: primaryStyle,
	Quiet:   quietStyle,
	Hint:    hintStyle,
}

// ButtonDemo shows a click counter, a reset button and a disabled button.
var ButtonDemo = kitex.FC("ButtonDemo", func(kitex.NoProps) kitex.Node {
	s := buttonDemoStyle

	clicks, setClicks := kitex.UseState(0)

	increment := func() {
		setClicks(clicks() + 1)
	}

	reset := func() {
		setClicks(0)
	}

	return gfx.View.Style(s.Column,
		gfx.View.Style(s.Row,
			gfx.Button(gfx.ButtonProps{
				ID:      "demo-button",
				Style:   s.Primary,
				OnPress: increment,
			},
				kitex.Textf("Clicks: %d", clicks()),
			),
			gfx.Button(gfx.ButtonProps{
				ID:      "demo-button-reset",
				Style:   s.Quiet,
				OnPress: reset,
			},
				kitex.Text("Reset"),
			),
			gfx.Button(gfx.ButtonProps{
				ID:       "demo-button-disabled",
				Style:    s.Quiet,
				Disabled: true,
			},
				kitex.Text("Disabled"),
			),
		),
		gfx.View.Style(s.Hint,
			kitex.Text("Tab to a button to see its focus ring."),
		),
	)
})

// TextInputDemoStyle holds the styles for TextInputDemo.
type TextInputDemoStyle struct {
	Column style.Style
	Input  style.Style
	Hint   style.Style
}

var textInputDemoStyle = TextInputDemoStyle{
	Column: columnStyle,
	Input:  fullStyle,
	Hint:   hintStyle,
}

// TextInputDemo shows a plain and a password text field.
var TextInputDemo = kitex.FC("TextInputDemo", func(kitex.NoProps) kitex.Node {
	s := textInputDemoStyle

	name, setName := kitex.UseState("")
	secret, setSecret := kitex.UseState("")

	greeting := "Type your name above."
	if name() != "" {
		greeting = "Hello, " + name() + "!"
	}

	return gfx.View.Style(s.Column,
		gfx.TextInput(gfx.TextInputProps{
			ID:              "demo-name",
			Placeholder:     "Your name",
			Style:           s.Input,
			AccessibleLabel: "Your name",
			OnChange:        setName,
		}),
		gfx.TextInput(gfx.TextInputProps{
			ID:              "demo-secret",
			Placeholder:     "Passphrase",
			Password:        true,
			Style:           s.Input,
			AccessibleLabel: "Passphrase",
			OnChange:        setSecret,
		}),
		gfx.View(gfx.ViewProps{ID: "demo-greeting", Style: s.Hint},
			kitex.Text(greeting),
		),
		gfx.View(gfx.ViewProps{ID: "demo-secret-count", Style: s.Hint},
			kitex.Textf("%d characters in the passphrase.", utf8.RuneCountInString(secret())),
		),
	)
})

const bioLimit = 140

// TextAreaDemoStyle holds the styles for TextAreaDemo.
type TextAreaDemoStyle struct {
	Column style.Style
	Area   style.Style
	Hint   style.Style
}

var textAreaDemoStyle = TextAreaDemoStyle{
	Column: columnStyle,
	Area:   fullStyle.Height(style.Px(84)),
	Hint:   hintStyle,
}

// TextAreaDemo shows a multi-line field with a character counter.
var TextAreaDemo = kitex.FC("TextAreaDemo", func(kitex.NoProps) kitex.Node {
	s := textAreaDemoStyle

	bio, setBio := kitex.UseState("")

	return gfx.View.Style(s.Column,
		gfx.TextArea(gfx.TextAreaProps{
			ID:              "demo-bio",
			Placeholder:     "Tell us about yourself",
			AccessibleLabel: "Bio",
			Style:           s.Area,
			OnChange:        setBio,
		}),
		gfx.View(gfx.ViewProps{ID: "demo-bio-count", Style: s.Hint},
			kitex.Textf("%d / %d characters", utf8.RuneCountInString(bio()), bioLimit),
		),
	)
})

// CheckboxDemoStyle holds the styles for CheckboxDemo.
type CheckboxDemoStyle struct {
	Column style.Style
	Row    style.Style
	Hint   style.Style
}

var checkboxDemoStyle = CheckboxDemoStyle{
	Column: columnStyle,
	Row:    rowStyle,
	Hint:   hintStyle,
}

// CheckboxDemo shows toggleable and locked checkboxes with their labels.
var CheckboxDemo = kitex.FC("CheckboxDemo", func(kitex.NoProps) kitex.Node {
	s := checkboxDemoStyle

	news, setNews := kitex.UseState(true)
	terms, setTerms := kitex.UseState(false)

	return gfx.View.Style(s.Column,
		gfx.View.Style(s.Row,
			gfx.Checkbox(gfx.CheckboxProps{
				ID:              "demo-news",
				Checked:         news(),
				OnChange:        setNews,
				AccessibleLabel: "Product news",
			}),
			FieldLabel.Props(fieldLabelProps{ID: "demo-news", Text: "Product news"}),
		),
		gfx.View.Style(s.Row,
			gfx.Checkbox(gfx.CheckboxProps{
				ID:              "demo-terms",
				Checked:         terms(),
				OnChange:        setTerms,
				AccessibleLabel: "Accept the terms",
			}),
			FieldLabel.Props(fieldLabelProps{ID: "demo-terms", Text: "Accept the terms"}),
		),
		gfx.View.Style(s.Row,
			gfx.Checkbox(gfx.CheckboxProps{
				ID:              "demo-locked",
				Checked:         true,
				Disabled:        true,
				AccessibleLabel: "Locked option",
			}),
			gfx.Text.Style(s.Hint,
				kitex.Text("Locked option"),
			),
		),
		gfx.View(gfx.ViewProps{ID: "demo-checks", Style: s.Hint},
			kitex.Textf("News is %s. Terms are %s.", onOff(news()), onOff(terms())),
		),
	)
})

// SelectDemoStyle holds the styles for SelectDemo.
type SelectDemoStyle struct {
	Column style.Style
	Select style.Style
	Hint   style.Style
}

var selectDemoStyle = SelectDemoStyle{
	Column: columnStyle,
	Select: fullStyle,
	Hint:   hintStyle,
}

// SelectDemo shows a drop-down with one disabled option.
var SelectDemo = kitex.FC("SelectDemo", func(kitex.NoProps) kitex.Node {
	s := selectDemoStyle

	fruit, setFruit := kitex.UseState("")

	summary := fruitSummary(fruit())

	return gfx.View.Style(s.Column,
		gfx.Select(gfx.SelectProps{
			ID:              "demo-fruit",
			Value:           fruit(),
			Placeholder:     "Pick a fruit",
			AccessibleLabel: "Fruit",
			Style:           s.Select,
			OnChange:        setFruit,
		},
			kitex.Map(fruits, func(f fruitOption, _ int) kitex.Node {
				return gfx.SelectOption(gfx.SelectOptionProps{
					Key:      f.Value,
					Value:    f.Value,
					Label:    f.Name,
					Disabled: f.Disabled,
				})
			}),
		),
		gfx.View(gfx.ViewProps{ID: "demo-fruit-value", Style: s.Hint},
			kitex.Text(summary),
		),
	)
})

// RadioDemoStyle holds the styles for RadioDemo.
type RadioDemoStyle struct {
	Column style.Style
	Row    style.Style
	Hint   style.Style
}

var radioDemoStyle = RadioDemoStyle{
	Column: columnStyle,
	Row:    rowStyle,
	Hint:   hintStyle,
}

// RadioDemo shows a radio group backed by one selection.
var RadioDemo = kitex.FC("RadioDemo", func(kitex.NoProps) kitex.Node {
	s := radioDemoStyle

	plan, setPlan := kitex.UseState("pro")

	return gfx.View.Style(s.Column,
		gfx.RadioGroup(gfx.RadioGroupProps{
			ID:              "demo-plan",
			Value:           plan(),
			OnChange:        setPlan,
			AccessibleLabel: "Plan",
			Style:           s.Column,
		},
			kitex.Map(plans, func(p planOption, _ int) kitex.Node {
				id := "demo-plan-" + p.Value

				return gfx.View(gfx.ViewProps{Key: p.Value, Style: s.Row},
					gfx.Radio(gfx.RadioProps{ID: id, Value: p.Value, AccessibleLabel: p.Name}),
					FieldLabel.Props(fieldLabelProps{ID: id, Text: p.Name}),
				)
			}),
		),
		gfx.View(gfx.ViewProps{ID: "demo-plan-value", Style: s.Hint},
			kitex.Textf("Selected plan: %s.", plan()),
		),
	)
})

// ProgressDemoStyle holds the styles for ProgressDemo.
type ProgressDemoStyle struct {
	Column  style.Style
	Row     style.Style
	Bar     style.Style
	Waiting style.Style
	Quiet   style.Style
	Hint    style.Style
}

var progressDemoStyle = ProgressDemoStyle{
	Column:  columnStyle,
	Row:     rowStyle,
	Bar:     fullStyle,
	Waiting: style.S().Background(demoutil.Warning),
	Quiet:   quietStyle,
	Hint:    hintStyle,
}

// ProgressDemo shows a determinate bar with step buttons and an indeterminate bar.
var ProgressDemo = kitex.FC("ProgressDemo", func(kitex.NoProps) kitex.Node {
	s := progressDemoStyle

	done, setDone := kitex.UseState(40)

	less := func() {
		setDone(min(100, max(0, done()-10)))
	}

	more := func() {
		setDone(min(100, max(0, done()+10)))
	}

	return gfx.View.Style(s.Column,
		gfx.Progress(gfx.ProgressProps{
			ID:              "demo-progress",
			Value:           float32(done()),
			Max:             100,
			AccessibleLabel: "Upload",
			Style:           s.Bar,
		}),
		gfx.View.Style(s.Row,
			gfx.Button(gfx.ButtonProps{
				ID:      "demo-progress-less",
				Style:   s.Quiet,
				OnPress: less,
			},
				kitex.Text("−10"),
			),
			gfx.Button(gfx.ButtonProps{
				ID:      "demo-progress-more",
				Style:   s.Quiet,
				OnPress: more,
			},
				kitex.Text("+10"),
			),
			gfx.View(gfx.ViewProps{ID: "demo-progress-value", Style: s.Hint},
				kitex.Textf("%d%%", done()),
			),
		),
		gfx.Progress(gfx.ProgressProps{
			ID:              "demo-waiting",
			Indeterminate:   true,
			AccessibleLabel: "Waiting",
			Style:           s.Bar,
			FillStyle:       s.Waiting,
		}),
	)
})

// TableDemoStyle holds the styles for TableDemo.
type TableDemoStyle struct {
	Table style.Style
	Cell  style.Style
	Head  style.Style
	Foot  style.Style
}

var tableDemoStyle = TableDemoStyle{
	Table: fullStyle.BorderCollapse(style.BorderCollapse),
	Cell:  demoutil.CellStyle,
	Head:  demoutil.HeadCellStyle,
	Foot:  demoutil.FootCellStyle,
}

// TableDemo shows a table with a header, body rows and a spanning footer.
var TableDemo = kitex.FC("TableDemo", func(kitex.NoProps) kitex.Node {
	s := tableDemoStyle

	return gfx.Table(gfx.TableProps{ID: "demo-table", Style: s.Table},
		gfx.THead(gfx.TableGroupProps{},
			gfx.TR(gfx.TableRowProps{},
				kitex.Map(tableHeaders, func(h string, _ int) kitex.Node {
					return gfx.TH(gfx.TableCellProps{Key: h, Style: s.Head},
						kitex.Text(h),
					)
				}),
			),
		),
		gfx.TBody(gfx.TableGroupProps{},
			kitex.Map(packages, func(pkg packageRow, _ int) kitex.Node {
				return gfx.TR(gfx.TableRowProps{Key: pkg.Name},
					gfx.TD.Style(s.Cell,
						kitex.Text(pkg.Name),
					),
					gfx.TD.Style(s.Cell,
						kitex.Text(pkg.Role),
					),
					gfx.TD.Style(s.Cell,
						kitex.Text(pkg.Port),
					),
				)
			}),
		),
		gfx.TFoot(gfx.TableGroupProps{},
			gfx.TR(gfx.TableRowProps{},
				gfx.TD(gfx.TableCellProps{Style: s.Foot, ColSpan: 3},
					kitex.Text("3 packages"),
				),
			),
		),
	)
})

// ImageDemoStyle holds the styles for ImageDemo.
type ImageDemoStyle struct {
	Image style.Style
}

var imageDemoStyle = ImageDemoStyle{
	Image: fullStyle.
		Height(style.Px(bannerHeight)).
		Border(style.BorderRounded(0, style.Transparent, 8)),
}

// ImageDemo shows an image drawn in code.
var ImageDemo = kitex.FC("ImageDemo", func(kitex.NoProps) kitex.Node {
	s := imageDemoStyle

	return gfx.Image(gfx.ImageProps{
		ID:              "demo-image",
		Source:          banner,
		AccessibleLabel: "Teal to amber stripes",
		Style:           s.Image,
	})
})

// OverlayDemoStyle holds the styles for OverlayDemo.
type OverlayDemoStyle struct {
	Row    style.Style
	Button style.Style
	Tip    style.Style
}

var overlayDemoStyle = OverlayDemoStyle{
	Row:    rowStyle,
	Button: quietStyle,
	Tip: style.S().
		Width(style.Px(220)).
		Padding(12).
		FontSize(13).
		Background(demoutil.SidebarBg).
		Color(demoutil.White).
		Border(style.BorderRounded(1, style.Hex("#263042"), 10)),
}

// OverlayDemo shows a tooltip anchored to a button.
var OverlayDemo = kitex.FC("OverlayDemo", func(kitex.NoProps) kitex.Node {
	s := overlayDemoStyle

	open, setOpen := kitex.UseState(false)
	anchor := kitex.UseRef[*element.ButtonElement](nil)

	toggle := func() {
		setOpen(!open())
	}

	return gfx.View.Style(s.Row,
		gfx.Button(gfx.ButtonProps{
			ID:      "demo-tip-button",
			Ref:     anchor,
			Style:   s.Button,
			OnPress: toggle,
		},
			kitex.Text("Toggle tip"),
		),
		kitex.If(open() && anchor.Current != nil, func() kitex.Node {
			return gfx.Overlay(gfx.OverlayProps{
				ID:   "demo-tip",
				Role: "tooltip",
				Config: element.OverlayConfig{
					Anchor:    anchor.Current,
					Placement: geom.PlacementBottom,
					Flip:      true,
					ZIndex:    50,
				},
			},
				gfx.View.Style(s.Tip,
					kitex.Text("Overlays sit next to their anchor and flip when space runs out."),
				),
			)
		}),
	)
})

// DialogDemoStyle holds the styles for DialogDemo.
type DialogDemoStyle struct {
	Row     style.Style
	Result  style.Style
	Primary style.Style
}

var dialogDemoStyle = DialogDemoStyle{
	Row:     rowStyle,
	Result:  hintStyle.MarginTop(8),
	Primary: primaryStyle,
}

// DialogDemo shows a modal confirmation dialog and its outcome.
var DialogDemo = kitex.FC("DialogDemo", func(kitex.NoProps) kitex.Node {
	s := dialogDemoStyle

	open, setOpen := kitex.UseState(false)
	result, setResult := kitex.UseState("No decision yet.")

	show := func() {
		setOpen(true)
	}

	dismiss := func() {
		setResult("Dismissed the dialog.")
		setOpen(false)
	}

	keep := func() {
		setResult("Kept your settings.")
		setOpen(false)
	}

	confirm := func() {
		setResult("Settings were reset.")
		setOpen(false)
	}

	return gfx.View(gfx.ViewProps{},
		gfx.View.Style(s.Row,
			gfx.Button(gfx.ButtonProps{
				ID:      "demo-dialog-open",
				Style:   s.Primary,
				OnPress: show,
			},
				kitex.Text("Reset settings…"),
			),
		),
		gfx.View(gfx.ViewProps{ID: "demo-dialog-result", Style: s.Result},
			kitex.Text(result()),
		),
		kitex.If(open(), func() kitex.Node {
			return ResetDialog.Props(ResetDialogProps{
				OnDismiss: dismiss,
				OnKeep:    keep,
				OnConfirm: confirm,
			})
		}),
	)
})

// ResetDialogStyle holds the styles for ResetDialog.
type ResetDialogStyle struct {
	Panel   style.Style
	Title   style.Style
	Body    style.Style
	Actions style.Style
	Quiet   style.Style
	Primary style.Style
}

var resetDialogStyle = ResetDialogStyle{
	Panel: style.S().
		Width(style.Px(300)).
		Padding(18).
		Background(demoutil.White).
		Border(style.BorderRounded(1, demoutil.Line, 14)).
		BoxShadow(style.BoxShadow{OffsetY: 8, Blur: 24, Color: style.RGBA(15, 23, 42, 48)}).
		Media(demoutil.DarkQuery, style.S().
			Background(demoutil.DarkSurfaceBg).
			Color(demoutil.DarkInk).
			Border(style.BorderRounded(1, demoutil.DarkLine, 14))),
	Title:   style.S().FontSize(18).FontWeight(style.FontWeightBold),
	Body:    hintStyle.Margin(6, 0, 16, 0),
	Actions: rowStyle.JustifyContent(style.JustifyEnd),
	Quiet:   quietStyle,
	Primary: primaryStyle,
}

// ResetDialogProps configures a ResetDialog.
type ResetDialogProps struct {
	OnDismiss func()
	OnKeep    func()
	OnConfirm func()
}

// ResetDialog asks whether to reset the settings.
var ResetDialog = kitex.FC("ResetDialog", func(p ResetDialogProps) kitex.Node {
	s := resetDialogStyle

	return gfx.Dialog(gfx.DialogProps{
		ID:              "demo-dialog",
		AccessibleLabel: "Reset settings",
		OnCancel:        p.OnDismiss,
	},
		gfx.View.Style(s.Panel,
			Block.Props(blockProps{Style: s.Title, Text: "Reset settings?"}),
			gfx.View.Style(s.Body,
				kitex.Text("Every option returns to its default. "+
					"Press Escape to keep your settings."),
			),
			gfx.View.Style(s.Actions,
				gfx.Button(gfx.ButtonProps{
					ID:      "demo-dialog-cancel",
					Style:   s.Quiet,
					OnPress: p.OnKeep,
				},
					kitex.Text("Cancel"),
				),
				gfx.Button(gfx.ButtonProps{
					ID:      "demo-dialog-confirm",
					Style:   s.Primary,
					OnPress: p.OnConfirm,
				},
					kitex.Text("Reset"),
				),
			),
		),
	)
})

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
	Demo                             kitex.Component[kitex.NoProps]
}

var entries = []entry{
	{
		ID: "view", Category: "layout", Name: "View", Tag: "gfx.View",
		Summary: "The basic container. Lay children out with flexbox or grid, " +
			"add padding, borders and shadows, and scroll with overflow.",
		Demo: ViewDemo,
	},
	{
		ID: "text", Category: "text", Name: "Text", Tag: "gfx.Text",
		Summary: "Inline text that wraps inside its container. " +
			"Style size, weight, color and line height.",
		Demo: TextDemo,
	},
	{
		ID: "span", Category: "text", Name: "Span and Br", Tag: "gfx.Span",
		Summary: "Span styles part of a line. Br breaks the line where you want it.",
		Demo:    SpanDemo,
	},
	{
		ID: "label", Category: "text", Name: "Label", Tag: "gfx.Label",
		Summary: "Captions a control. Clicking the label focuses or toggles " +
			"the control it names.",
		Demo: LabelDemo,
	},
	{
		ID: "lists", Category: "text", Name: "Lists", Tag: "gfx.UL",
		Summary: "UL draws bullets, OL numbers its items, and LI is one entry.",
		Demo:    ListDemo,
	},
	{
		ID: "button", Category: "forms", Name: "Button", Tag: "gfx.Button",
		Summary: "Runs an action on click, Enter or Space. " +
			"Style hover, focus-visible and disabled states.",
		Demo: ButtonDemo,
	},
	{
		ID: "textinput", Category: "forms", Name: "TextInput", Tag: "gfx.TextInput",
		Summary: "A single-line field with a placeholder, selection, clipboard " +
			"support and an optional password mask.",
		Demo: TextInputDemo,
	},
	{
		ID: "textarea", Category: "forms", Name: "TextArea", Tag: "gfx.TextArea",
		Summary: "A multi-line field that wraps long lines and scrolls to the caret.",
		Demo:    TextAreaDemo,
	},
	{
		ID: "checkbox", Category: "forms", Name: "Checkbox", Tag: "gfx.Checkbox",
		Summary: "A box that toggles on and off. It reports a change only when " +
			"the user toggles it.",
		Demo: CheckboxDemo,
	},
	{
		ID: "radio", Category: "forms", Name: "RadioGroup", Tag: "gfx.RadioGroup",
		Summary: "Radios share one selection. Arrow keys move between them, " +
			"wrapping at the ends.",
		Demo: RadioDemo,
	},
	{
		ID: "select", Category: "forms", Name: "Select", Tag: "gfx.Select",
		Summary: "Pick one option from a menu that opens below the control, or " +
			"above it when there is no room. SelectOption lists the choices.",
		Demo: SelectDemo,
	},
	{
		ID: "progress", Category: "display", Name: "Progress", Tag: "gfx.Progress",
		Summary: "Shows how far a task has come, or an endless sweep when the " +
			"length is unknown.",
		Demo: ProgressDemo,
	},
	{
		ID: "table", Category: "display", Name: "Table", Tag: "gfx.Table",
		Summary: "Rows and columns that share widths. Cells can span columns and " +
			"rows. Built from THead, TBody, TFoot, TR, TH and TD.",
		Demo: TableDemo,
	},
	{
		ID: "image", Category: "display", Name: "Image", Tag: "gfx.Image",
		Summary: "Draws a Go image, scaled to the size you give it.",
		Demo:    ImageDemo,
	},
	{
		ID: "overlay", Category: "overlays", Name: "Overlay", Tag: "gfx.Overlay",
		Summary: "A layer anchored to another element. It flips to the other side " +
			"when space runs out.",
		Demo: OverlayDemo,
	},
	{
		ID: "dialog", Category: "overlays", Name: "Dialog", Tag: "gfx.Dialog",
		Summary: "A modal layer that dims the window, traps focus, and closes on " +
			"Escape or a click outside.",
		Demo: DialogDemo,
	},
}

var bulletItems = []string{"Flexbox", "Grid", "Overflow"}

var numberedItems = []string{"Mount", "Layout", "Paint"}

type fruitOption struct {
	Value, Name string
	Disabled    bool
}

var fruits = []fruitOption{
	{"apple", "Apple", false},
	{"banana", "Banana", false},
	{"cherry", "Cherry", false},
	{"durian", "Durian (out of season)", true},
	{"elderberry", "Elderberry", false},
}

type planOption struct{ Value, Name string }

var plans = []planOption{
	{"free", "Free"},
	{"pro", "Pro"},
	{"team", "Team"},
}

var tableHeaders = []string{"Package", "Role", "Port"}

type packageRow struct{ Name, Role, Port string }

var packages = []packageRow{
	{"gfx", "Desktop and web", "GPU"},
	{"term", "Terminal", "Cells"},
	{"kitex", "Components", "Shared"},
}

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
			mix := func(a, b float64) uint8 {
				return uint8((a + (b-a)*t) * shade)
			}
			img.SetNRGBA(x, y, color.NRGBA{
				R: mix(2, 99),
				G: mix(132, 102),
				B: mix(199, 241),
				A: 255,
			})
		}
	}

	return img
}()

func main() {
	preview.Run("Component gallery", 960, 600, App())
}
