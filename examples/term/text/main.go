package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/examples/term/demoutil"
	kx "github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitexdt"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/backend/uv"
	st "github.com/masterkeysrd/kite/term/style"
	"github.com/rivo/uniseg"
)

const (
	initialInputText = "Hello 日本語 🚀 e\u0301"
	initialAreaText  = "Cafe\u0301 e\u0301 · 日本語テスト\n" +
		"한국어 · 中文排版 · 🚀 👨‍👩‍👧‍👦 🇺🇸\n" +
		"Edit or select across wide graphemes!"
)

const longURL = "https://kite.dev/terminal/inline/unbreakable-long-identifier"

var demoWidths = []int{24, 32, 42}

var pillStyle = st.S().
	Foreground(demoutil.InkDark).
	Background(demoutil.Accent).
	Bold(true)

var flushHintStyle = demoutil.HintStyle.Margin(0, 0, 0, 0)

var App = kx.FC("TextShowcase", func(kx.NoProps) kx.Node {
	return demoutil.Showcase(demoutil.ShowcaseProps{
		IDPrefix: "text",
		Title:    "Terminal Text & Unicode Showcase",
		Subtitle: "Cell attributes · uniseg graphemes · wrapping & overflow · " +
			"interactive sandbox",
		Badge:    "KITE / TERM",
		NoScroll: true,
	},
		term.Box(term.BoxProps{
			ID:    "main-scroll",
			Style: demoutil.ScrollBodyStyle.Gap(1, 0).Padding(1, 2),
		},
			AttributesSection(),
			UnicodeSection(),
			LayoutSection(),
			SandboxSection(),
		),
	)
})

// AttributesSectionStyle holds the styles of AttributesSection.
type AttributesSectionStyle struct {
	Stage st.Style
}

var attributesSectionStyle = AttributesSectionStyle{
	Stage: demoutil.StageStyle,
}

// AttributesSection demonstrates text attributes, inline spans and ::selection.
var AttributesSection = kx.FC("AttributesSection", func(kx.NoProps) kx.Node {
	s := attributesSectionStyle

	return demoutil.SectionCard(
		"section-attributes",
		"1. Text Attributes, Inline Spans & ::selection",
		"style · Span",
		term.Box.Style(s.Stage,
			AttributeSpans(),
			SelectionDemo(),
		),
	)
})

// AttributeSpansStyle holds the styles of AttributeSpans.
type AttributeSpansStyle struct {
	Row       st.Style
	Bold      st.Style
	Italic    st.Style
	Underline st.Style
	Strike    st.Style
	Reverse   st.Style
	Pill      st.Style
}

var attributeSpansStyle = AttributeSpansStyle{
	Row:       demoutil.RowStyle,
	Bold:      st.S().Bold(true).Foreground(demoutil.White),
	Italic:    st.S().Italic(true).Foreground(demoutil.Cyan),
	Underline: st.S().Underline(true).Foreground(demoutil.Mint),
	Strike:    st.S().Strikethrough(true).Foreground(demoutil.Rose),
	Reverse:   st.S().Reverse(true).Foreground(demoutil.Amber),
	Pill:      pillStyle,
}

// AttributeSpans shows one span for each cell attribute.
var AttributeSpans = kx.FC("AttributeSpans", func(kx.NoProps) kx.Node {
	s := attributeSpansStyle

	return term.Box.Style(s.Row,
		term.Span(term.SpanProps{ID: "attr-bold", Style: s.Bold},
			kx.Text("Bold"),
		),
		term.Span(term.SpanProps{ID: "attr-italic", Style: s.Italic},
			kx.Text("Italic"),
		),
		term.Span(term.SpanProps{ID: "attr-underline", Style: s.Underline},
			kx.Text("Underline"),
		),
		term.Span(term.SpanProps{ID: "attr-strike", Style: s.Strike},
			kx.Text("Strikethrough"),
		),
		term.Span(term.SpanProps{ID: "attr-reverse", Style: s.Reverse},
			kx.Text("Reverse"),
		),
		term.Span(term.SpanProps{ID: "attr-pill", Style: s.Pill},
			kx.Text(" FG+BG Pill "),
		),
	)
})

// SelectionDemoStyle holds the styles of SelectionDemo.
type SelectionDemoStyle struct {
	Box    st.Style
	Bold   st.Style
	Styled st.Style
	Pill   st.Style
}

var selectionDemoStyle = SelectionDemoStyle{
	Box: st.S().
		Selection(st.S().Foreground(demoutil.InkDark).Background(demoutil.Amber)),
	Bold: st.S().Bold(true).Foreground(demoutil.Cyan),
	Styled: st.S().
		Italic(true).
		Underline(true).
		Foreground(demoutil.Mint),
	Pill: pillStyle,
}

// SelectionDemo is a paragraph of styled spans to drag-select across.
var SelectionDemo = kx.FC("SelectionDemo", func(kx.NoProps) kx.Node {
	s := selectionDemoStyle

	return term.Box(term.BoxProps{ID: "selection-demo", Style: s.Box},
		kx.Text("Drag-select across "),
		term.Span.Style(s.Bold,
			kx.Text("inline spans"),
		),
		kx.Text(", "),
		term.Span.Style(s.Styled,
			kx.Text("styled runs"),
		),
		kx.Text(", and "),
		term.Span.Style(s.Pill,
			kx.Text(" highlighted tokens "),
		),
		kx.Text(" to preview custom ::selection colors."),
	)
})

// UnicodeSectionStyle holds the styles of UnicodeSection.
type UnicodeSectionStyle struct {
	Hint  st.Style
	Table st.Style
	Head  st.Style
	Key   st.Style
	Val   st.Style
}

var unicodeSectionStyle = UnicodeSectionStyle{
	Hint: flushHintStyle,
	Table: st.S().
		Border(st.SingleBorder(), demoutil.Line).
		BorderCollapse(st.BorderCollapse),
	Head: st.S().
		Padding(0, 1).
		Border(st.SingleBorder(), demoutil.Line).
		Bold(true).
		Foreground(demoutil.White).
		Background(st.RGB(42, 50, 70)),
	Key: st.S().
		Padding(0, 1).
		Border(st.SingleBorder(), demoutil.Line).
		Foreground(demoutil.Cyan),
	Val: st.S().
		Padding(0, 1).
		Border(st.SingleBorder(), demoutil.Line).
		Foreground(demoutil.White),
}

// UnicodeSection demonstrates combining marks, CJK, emoji and ZWJ clusters.
var UnicodeSection = kx.FC("UnicodeSection", func(kx.NoProps) kx.Node {
	s := unicodeSectionStyle

	return demoutil.SectionCard(
		"section-unicode",
		"2. Unicode, Wide CJK & Grapheme Clusters",
		"uniseg · EastAsianWidth",
		term.Box.Style(s.Hint,
			kx.Text("Combining marks, double-width CJK, emoji, and ZWJ clusters "+
				"keep cell borders aligned with zero drift."),
		),
		term.Table(term.TableProps{ID: "unicode-table", Style: s.Table},
			term.THead(term.THeadProps{},
				term.TR(term.TRProps{},
					term.TH.Style(s.Head,
						kx.Text("Script"),
					),
					term.TH.Style(s.Head,
						kx.Text("Clusters (Aligned Borders)"),
					),
				),
			),
			term.TBody(term.TBodyProps{},
				kx.Map(unicodeRows, func(r unicodeRow, _ int) kx.Node {
					return term.TR(term.TRProps{Key: r.Key, ID: "unicode-row-" + r.Key},
						term.TD.Style(s.Key,
							kx.Text(r.Label),
						),
						term.TD.Style(s.Val,
							kx.Text(r.Sample),
						),
					)
				}),
			),
		),
	)
})

// LayoutSectionStyle holds the styles of LayoutSection.
type LayoutSectionStyle struct {
	Row   st.Style
	Label st.Style
	Stage st.Style
}

var layoutSectionStyle = LayoutSectionStyle{
	Row:   demoutil.RowStyle,
	Label: demoutil.LabelStyle,
	Stage: demoutil.StageStyle,
}

// LayoutSection demonstrates alignment, wrapping, white-space and overflow.
var LayoutSection = kx.FC("LayoutSection", func(kx.NoProps) kx.Node {
	s := layoutSectionStyle
	width, setWidth := kx.UseState(32)

	return demoutil.SectionCard(
		"section-layout",
		"3. Alignment, Wrapping, WhiteSpace & Overflow",
		"TextAlign · TextOverflow · WhiteSpace · OverflowWrap",
		term.Box.Style(s.Row,
			term.Span(term.SpanProps{ID: "width-label", Style: s.Label},
				kx.Textf("Demo width: %d cells", width()),
			),
			WidthButtons.Props(WidthButtonsProps{Width: width(), OnWidth: setWidth}),
		),
		term.Box.Style(s.Stage,
			term.Span.Style(s.Label,
				kx.Text("TextAlign (Left / Center / Right)"),
			),
			AlignBoxes.Props(BoxGroupProps{Width: width()}),
		),
		term.Box.Style(s.Stage,
			term.Span.Style(s.Label,
				kx.Text("TextOverflow (Ellipsis vs Clip)"),
			),
			OverflowBoxes.Props(BoxGroupProps{Width: width()}),
		),
		term.Box.Style(s.Stage,
			term.Span.Style(s.Label,
				kx.Text("WhiteSpace (Normal / NoWrap / Pre / PreWrap)"),
			),
			WhiteSpaceBoxes.Props(BoxGroupProps{Width: width()}),
		),
		term.Box.Style(s.Stage,
			term.Span.Style(s.Label,
				kx.Text("WordBreak & OverflowWrap (Long Tokens / CJK)"),
			),
			WrapBoxes.Props(BoxGroupProps{Width: width()}),
		),
	)
})

// WidthButtonsStyle holds the styles of WidthButtons.
type WidthButtonsStyle struct {
	Row    st.Style
	Btn    st.Style
	Active st.Style
}

var widthButtonsStyle = WidthButtonsStyle{
	Row:    demoutil.RowStyle,
	Btn:    demoutil.BtnStyle,
	Active: demoutil.BtnPrimaryStyle,
}

// WidthButtonsProps configures WidthButtons.
type WidthButtonsProps struct {
	Width   int
	OnWidth func(width int)
}

// WidthButtons picks the width of the demo boxes.
var WidthButtons = kx.FC("WidthButtons", func(p WidthButtonsProps) kx.Node {
	s := widthButtonsStyle

	return term.Box.Style(s.Row,
		kx.Map(demoWidths, func(w int, _ int) kx.Node {
			style := s.Btn
			if w == p.Width {
				style = s.Active
			}

			return term.Button(term.ButtonProps{
				Key:   fmt.Sprintf("w-%d", w),
				ID:    fmt.Sprintf("width-%d", w),
				Style: style,
				OnPress: func() {
					p.OnWidth(w)
				},
			},
				kx.Textf("%d cols", w),
			)
		}),
	)
})

// BoxGroupProps configures the groups of demo boxes.
type BoxGroupProps struct {
	Width int
}

// AlignBoxesStyle holds the styles of AlignBoxes.
type AlignBoxesStyle struct {
	Left   st.Style
	Center st.Style
	Right  st.Style
}

var alignBoxesStyle = AlignBoxesStyle{
	Left:   st.S().TextAlign(st.TextAlignLeft),
	Center: st.S().TextAlign(st.TextAlignCenter),
	Right:  st.S().TextAlign(st.TextAlignRight),
}

// AlignBoxes shows left, center and right text alignment.
var AlignBoxes = kx.FC("AlignBoxes", func(p BoxGroupProps) kx.Node {
	s := alignBoxesStyle

	return kx.Fragment(
		DemoBox.Props(DemoBoxProps{
			ID: "align-left", Style: s.Left, Width: p.Width, Text: "Left aligned",
		}),
		DemoBox.Props(DemoBoxProps{
			ID: "align-center", Style: s.Center, Width: p.Width, Text: "Centered text",
		}),
		DemoBox.Props(DemoBoxProps{
			ID: "align-right", Style: s.Right, Width: p.Width, Text: "Right aligned",
		}),
	)
})

// OverflowBoxesStyle holds the styles of OverflowBoxes.
type OverflowBoxesStyle struct {
	Ellipsis st.Style
	Clip     st.Style
}

var overflowBoxesStyle = OverflowBoxesStyle{
	Ellipsis: st.S().
		WhiteSpace(st.WhiteSpaceNoWrap).
		TextOverflow(st.TextOverflowEllipsis).
		OverflowX(st.OverflowClip),
	Clip: st.S().
		WhiteSpace(st.WhiteSpaceNoWrap).
		TextOverflow(st.TextOverflowClip).
		OverflowX(st.OverflowClip),
}

// OverflowBoxes contrasts ellipsis and clip text overflow.
var OverflowBoxes = kx.FC("OverflowBoxes", func(p BoxGroupProps) kx.Node {
	s := overflowBoxesStyle

	return kx.Fragment(
		LabeledBox.Props(LabeledBoxProps{
			Label: "TextOverflowEllipsis + WhiteSpaceNoWrap",
			ID:    "overflow-ellipsis",
			Style: s.Ellipsis,
			Width: p.Width,
			Text: "Single-line terminal text truncates cleanly with an ellipsis " +
				"when constrained.",
		}),
		LabeledBox.Props(LabeledBoxProps{
			Label: "TextOverflowClip + WhiteSpaceNoWrap",
			ID:    "overflow-clip",
			Style: s.Clip,
			Width: p.Width,
			Text: "Single-line terminal text clips sharply at the box edge " +
				"without an ellipsis.",
		}),
	)
})

// WhiteSpaceBoxesStyle holds the styles of WhiteSpaceBoxes.
type WhiteSpaceBoxesStyle struct {
	Normal  st.Style
	NoWrap  st.Style
	Pre     st.Style
	PreWrap st.Style
}

var whiteSpaceBoxesStyle = WhiteSpaceBoxesStyle{
	Normal:  st.S().WhiteSpace(st.WhiteSpaceNormal),
	NoWrap:  st.S().WhiteSpace(st.WhiteSpaceNoWrap).OverflowX(st.OverflowClip),
	Pre:     st.S().WhiteSpace(st.WhiteSpacePre).OverflowX(st.OverflowClip),
	PreWrap: st.S().WhiteSpace(st.WhiteSpacePreWrap),
}

// WhiteSpaceBoxes shows the four white-space modes.
var WhiteSpaceBoxes = kx.FC("WhiteSpaceBoxes", func(p BoxGroupProps) kx.Node {
	s := whiteSpaceBoxesStyle

	return kx.Fragment(
		LabeledBox.Props(LabeledBoxProps{
			Label: "WhiteSpaceNormal (collapses spaces, wraps)",
			ID:    "ws-normal",
			Style: s.Normal,
			Width: p.Width,
			Text:  "  Collapsed    spaces   wrap   at   the   box   edge.",
		}),
		LabeledBox.Props(LabeledBoxProps{
			Label: "WhiteSpaceNoWrap (collapses spaces, no soft wrap)",
			ID:    "ws-nowrap",
			Style: s.NoWrap,
			Width: p.Width,
			Text:  "  Collapsed    spaces   stay   on   one   single   line.",
		}),
		LabeledBox.Props(LabeledBoxProps{
			Label: "WhiteSpacePre (preserves spaces & \\n, no soft wrap)",
			ID:    "ws-pre",
			Style: s.Pre,
			Width: p.Width,
			Text:  "  Kept    spaces\n  &  manual  break.",
		}),
		LabeledBox.Props(LabeledBoxProps{
			Label: "WhiteSpacePreWrap (preserves spaces & wraps)",
			ID:    "ws-prewrap",
			Style: s.PreWrap,
			Width: p.Width,
			Text:  "  Kept    spaces   with   automatic   soft   wrapping.",
		}),
	)
})

// WrapBoxesStyle holds the styles of WrapBoxes.
type WrapBoxesStyle struct {
	Normal st.Style
	Break  st.Style
	Any    st.Style
	CJK    st.Style
}

var wrapBoxesStyle = WrapBoxesStyle{
	Normal: st.S().
		OverflowWrap(st.OverflowWrapNormal).
		WordBreak(st.WordBreakNormal).
		OverflowX(st.OverflowClip),
	Break: st.S().
		OverflowWrap(st.OverflowWrapBreakWord).
		WordBreak(st.WordBreakNormal),
	Any: st.S().
		OverflowWrap(st.OverflowWrapAnywhere).
		WordBreak(st.WordBreakBreakAll),
	CJK: st.S().WordBreak(st.WordBreakKeepAll),
}

// WrapBoxes shows overflow-wrap and word-break on long tokens and CJK text.
var WrapBoxes = kx.FC("WrapBoxes", func(p BoxGroupProps) kx.Node {
	s := wrapBoxesStyle

	return kx.Fragment(
		LabeledBox.Props(LabeledBoxProps{
			Label: "OverflowWrapNormal + WordBreakNormal (clips long URL)",
			ID:    "wrap-normal",
			Style: s.Normal,
			Width: p.Width,
			Text:  longURL,
		}),
		LabeledBox.Props(LabeledBoxProps{
			Label: "OverflowWrapBreakWord (breaks long URL cleanly)",
			ID:    "wrap-breakword",
			Style: s.Break,
			Width: p.Width,
			Text:  longURL,
		}),
		LabeledBox.Props(LabeledBoxProps{
			Label: "OverflowWrapAnywhere + WordBreakBreakAll",
			ID:    "wrap-anywhere",
			Style: s.Any,
			Width: p.Width,
			Text:  longURL,
		}),
		LabeledBox.Props(LabeledBoxProps{
			Label: "CJK cluster wrap (WordBreakKeepAll / BreakAnywhere)",
			ID:    "wrap-cjk",
			Style: s.CJK,
			Width: p.Width,
			Text:  "日本語の長い文章もボックス幅に合わせて折り返されます。",
		}),
	)
})

// LabeledBoxStyle holds the styles of LabeledBox.
type LabeledBoxStyle struct {
	Column st.Style
	Label  st.Style
}

var labeledBoxStyle = LabeledBoxStyle{
	Column: demoutil.ColumnStyle,
	Label:  flushHintStyle,
}

// LabeledBoxProps configures LabeledBox.
type LabeledBoxProps struct {
	Label string
	ID    string
	Width int
	Style st.Style
	Text  string
}

// LabeledBox renders a caption above a DemoBox.
var LabeledBox = kx.FC("LabeledBox", func(p LabeledBoxProps) kx.Node {
	s := labeledBoxStyle

	return term.Box.Style(s.Column,
		term.Span.Style(s.Label,
			kx.Text(p.Label),
		),
		DemoBox.Props(DemoBoxProps{
			ID:    p.ID,
			Style: p.Style,
			Width: p.Width,
			Text:  p.Text,
		}),
	)
})

// DemoBoxStyle holds the styles of DemoBox.
type DemoBoxStyle struct {
	Box st.Style
}

var demoBoxStyle = DemoBoxStyle{
	Box: st.S().
		Padding(0, 1).
		Border(st.SingleBorder(), demoutil.Line).
		Background(demoutil.CardBg).
		Foreground(demoutil.White),
}

// DemoBoxProps configures DemoBox.
type DemoBoxProps struct {
	ID    string
	Width int
	Style st.Style
	Text  string
}

// DemoBox renders bordered text at a fixed cell width.
var DemoBox = kx.FC("DemoBox", func(p DemoBoxProps) kx.Node {
	s := demoBoxStyle

	return term.Box(term.BoxProps{
		ID:    p.ID,
		Style: s.Box.Width(st.Cells(p.Width)).Merge(p.Style),
	},
		kx.Text(p.Text),
	)
})

// SandboxSectionStyle holds the styles of SandboxSection.
type SandboxSectionStyle struct {
	Row  st.Style
	Hint st.Style
	Btn  st.Style
}

var sandboxSectionStyle = SandboxSectionStyle{
	Row:  demoutil.RowStyle,
	Hint: flushHintStyle,
	Btn:  demoutil.BtnStyle,
}

// SandboxSection offers an editable Input and TextArea with live statistics.
var SandboxSection = kx.FC("SandboxSection", func(kx.NoProps) kx.Node {
	s := sandboxSectionStyle
	inputVal, setInputVal := kx.UseState(initialInputText)
	areaVal, setAreaVal := kx.UseState(initialAreaText)

	reset := func() {
		setInputVal(initialInputText)
		setAreaVal(initialAreaText)
	}

	return demoutil.SectionCard(
		"section-sandbox",
		"4. Interactive Text Sandbox",
		"Input · TextArea",
		term.Box.Style(s.Row,
			term.Span.Style(s.Hint,
				kx.Text("Test caret stepping, selection, and editing "+
					"across ASCII, CJK, combining marks, and emoji."),
			),
			term.Button(term.ButtonProps{
				ID:      "sandbox-reset",
				Style:   s.Btn,
				OnPress: reset,
			},
				kx.Text("Reset sample"),
			),
		),
		SandboxFields.Props(SandboxFieldsProps{
			Input:         inputVal(),
			Area:          areaVal(),
			OnInputChange: setInputVal,
			OnAreaChange:  setAreaVal,
		}),
	)
})

// SandboxFieldsStyle holds the styles of SandboxFields.
type SandboxFieldsStyle struct {
	Stage     st.Style
	Label     st.Style
	AreaLabel st.Style
	Input     st.Style
	Area      st.Style
	Stats     st.Style
}

var sandboxFieldsStyle = SandboxFieldsStyle{
	Stage:     demoutil.StageStyle,
	Label:     demoutil.LabelStyle,
	AreaLabel: demoutil.LabelStyle.Margin(1, 0, 0, 0),
	Input:     demoutil.InputStyle,
	Area:      demoutil.InputStyle.Height(st.Cells(5)),
	Stats:     flushHintStyle,
}

// SandboxFieldsProps configures SandboxFields.
type SandboxFieldsProps struct {
	Input         string
	Area          string
	OnInputChange func(value string)
	OnAreaChange  func(value string)
}

// SandboxFields is the editable Input and TextArea with their statistics.
var SandboxFields = kx.FC("SandboxFields", func(p SandboxFieldsProps) kx.Node {
	s := sandboxFieldsStyle

	inRunes, inBytes, inGraphemes, inWidth := textStats(p.Input)
	arRunes, arBytes, arGraphemes, _ := textStats(p.Area)
	arLines := strings.Count(p.Area, "\n") + 1

	return term.Box.Style(s.Stage,
		term.Label(term.LabelProps{
			For:   "sandbox-input",
			Style: s.Label,
		},
			kx.Text("Single-line Input"),
		),
		term.Input(term.InputProps{
			ID:            "sandbox-input",
			Value:         p.Input,
			Placeholder:   "Type mixed ASCII, CJK, or emoji...",
			Style:         s.Input,
			OnValueChange: p.OnInputChange,
		}),
		term.Box(term.BoxProps{ID: "sandbox-input-stats", Style: s.Stats},
			kx.Textf("Input: %d runes · %d bytes · %d graphemes · %d cells",
				inRunes, inBytes, inGraphemes, inWidth),
		),
		term.Label(term.LabelProps{
			For:   "sandbox-textarea",
			Style: s.AreaLabel,
		},
			kx.Text("Multi-line TextArea"),
		),
		term.TextArea(term.TextAreaProps{
			ID:            "sandbox-textarea",
			Value:         p.Area,
			Placeholder:   "Type multiple lines...",
			Style:         s.Area,
			OnValueChange: p.OnAreaChange,
		}),
		term.Box(term.BoxProps{ID: "sandbox-textarea-stats", Style: s.Stats},
			kx.Textf("TextArea: %d runes · %d bytes · %d graphemes · %d lines",
				arRunes, arBytes, arGraphemes, arLines),
		),
	)
})

type unicodeRow struct {
	Key    string
	Label  string
	Sample string
}

var unicodeRows = []unicodeRow{
	{
		"combining",
		"Marks",
		"e\u0301  n\u0303  Cafe\u0301  Z\u030d\u0355a\u030a\u0323l\u0336g\u0308o\u0327",
	},
	{"ja", "Japanese", "日本語のテキスト"},
	{"ko", "Korean", "한국어 테스트"},
	{"zh", "Chinese", "中文排版"},
	{"emoji", "Emoji", "🚀 🎨 ✨"},
	{"zwj", "ZWJ/Flag", "👨‍👩‍👧‍👦  🇺🇸"},
}

func textStats(s string) (runes, bytes, graphemes, width int) {
	return utf8.RuneCountInString(s), len(s), uniseg.GraphemeClusterCount(s), uniseg.StringWidth(s)
}

func AppWithBar() kx.Node {
	return demoutil.KitexWithExitBar(App(),
		demoutil.H("Tab", "focus"),
		demoutil.H("Ctrl+Shift+C", "pick"),
		demoutil.H("Ctrl+C", "quit"),
	)
}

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
	root.Render(AppWithBar())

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
