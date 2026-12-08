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
	initialAreaText  = "Cafe\u0301 e\u0301 · 日本語テスト\n한국어 · 中文排版 · 🚀 👨‍👩‍👧‍👦 🇺🇸\nEdit or select across wide graphemes!"
)

var (
	demoTableStyle = st.S().Border(st.SingleBorder(), demoutil.Line).BorderCollapse(st.BorderCollapse)
	tableHeadStyle = st.S().
			Padding(0, 1).
			Border(st.SingleBorder(), demoutil.Line).
			Bold(true).
			Foreground(demoutil.White).
			Background(st.RGB(42, 50, 70))
	tableKeyStyle = st.S().
			Padding(0, 1).
			Border(st.SingleBorder(), demoutil.Line).
			Foreground(demoutil.Cyan)
	tableValStyle = st.S().
			Padding(0, 1).
			Border(st.SingleBorder(), demoutil.Line).
			Foreground(demoutil.White)

	selectionBoxStyle = st.S().
				Selection(st.S().Foreground(demoutil.InkDark).Background(demoutil.Amber))

	demoBoxBase = st.S().
			Padding(0, 1).
			Border(st.SingleBorder(), demoutil.Line).
			Background(demoutil.CardBg).
			Foreground(demoutil.White)

	areaStyle = demoutil.InputStyle.Height(st.Cells(5))
)

type unicodeRow struct {
	Key    string
	Label  string
	Sample string
}

var unicodeRows = []unicodeRow{
	{"combining", "Marks", "e\u0301  n\u0303  Cafe\u0301  Z\u030d\u0355a\u030a\u0323l\u0336g\u0308o\u0327"},
	{"ja", "Japanese", "日本語のテキスト"},
	{"ko", "Korean", "한국어 테스트"},
	{"zh", "Chinese", "中文排版"},
	{"emoji", "Emoji", "🚀 🎨 ✨"},
	{"zwj", "ZWJ/Flag", "👨‍👩‍👧‍👦  🇺🇸"},
}

var demoWidths = []int{24, 32, 42}

func textStats(s string) (runes, bytes, graphemes, width int) {
	return utf8.RuneCountInString(s), len(s), uniseg.GraphemeClusterCount(s), uniseg.StringWidth(s)
}

var AttributesSection = kx.FC("AttributesSection", func(kx.NoProps) kx.Node {
	return demoutil.SectionCard("section-attributes", "1. Text Attributes, Inline Spans & ::selection", "style · Span",
		term.Box.Style(demoutil.StageStyle,
			term.Box.Style(demoutil.RowStyle,
				term.Span(term.SpanProps{ID: "attr-bold", Style: st.S().Bold(true).Foreground(demoutil.White)}, kx.Text("Bold")),
				term.Span(term.SpanProps{ID: "attr-italic", Style: st.S().Italic(true).Foreground(demoutil.Cyan)}, kx.Text("Italic")),
				term.Span(term.SpanProps{ID: "attr-underline", Style: st.S().Underline(true).Foreground(demoutil.Mint)}, kx.Text("Underline")),
				term.Span(term.SpanProps{ID: "attr-strike", Style: st.S().Strikethrough(true).Foreground(demoutil.Rose)}, kx.Text("Strikethrough")),
				term.Span(term.SpanProps{ID: "attr-reverse", Style: st.S().Reverse(true).Foreground(demoutil.Amber)}, kx.Text("Reverse")),
				term.Span(term.SpanProps{ID: "attr-pill", Style: st.S().Foreground(demoutil.InkDark).Background(demoutil.Accent).Bold(true)}, kx.Text(" FG+BG Pill ")),
			),
			term.Box(term.BoxProps{ID: "selection-demo", Style: selectionBoxStyle},
				kx.Text("Drag-select across "),
				term.Span.Style(st.S().Bold(true).Foreground(demoutil.Cyan), kx.Text("inline spans")),
				kx.Text(", "),
				term.Span.Style(st.S().Italic(true).Underline(true).Foreground(demoutil.Mint), kx.Text("styled runs")),
				kx.Text(", and "),
				term.Span.Style(st.S().Foreground(demoutil.InkDark).Background(demoutil.Accent).Bold(true), kx.Text(" highlighted tokens ")),
				kx.Text(" to preview custom ::selection colors."),
			),
		),
	)
})

var UnicodeSection = kx.FC("UnicodeSection", func(kx.NoProps) kx.Node {
	rows := make([]kx.Node, 0, len(unicodeRows))
	for _, r := range unicodeRows {
		rows = append(rows, term.TR(term.TRProps{Key: r.Key, ID: "unicode-row-" + r.Key},
			term.TD(term.TDProps{Style: tableKeyStyle}, kx.Text(r.Label)),
			term.TD(term.TDProps{Style: tableValStyle}, kx.Text(r.Sample)),
		))
	}

	return demoutil.SectionCard("section-unicode", "2. Unicode, Wide CJK & Grapheme Clusters", "uniseg · EastAsianWidth",
		term.Box.Style(demoutil.HintStyle.Margin(0, 0, 0, 0), kx.Text("Combining marks, double-width CJK, emoji, and ZWJ clusters keep cell borders aligned with zero drift.")),
		term.Table(term.TableProps{ID: "unicode-table", Style: demoTableStyle},
			term.THead(term.THeadProps{},
				term.TR(term.TRProps{},
					term.TH(term.THProps{Style: tableHeadStyle}, kx.Text("Script")),
					term.TH(term.THProps{Style: tableHeadStyle}, kx.Text("Clusters (Aligned Borders)")),
				),
			),
			term.TBody(term.TBodyProps{}, rows...),
		),
	)
})

var LayoutSection = kx.FC("LayoutSection", func(kx.NoProps) kx.Node {
	demoWidth, setDemoWidth := kx.UseState(32)

	widthButtons := make([]kx.Node, 0, len(demoWidths))
	for _, w := range demoWidths {
		btnStyle := demoutil.BtnStyle
		if w == demoWidth() {
			btnStyle = demoutil.BtnPrimaryStyle
		}
		width := w
		widthButtons = append(widthButtons, term.Button(term.ButtonProps{
			Key:     fmt.Sprintf("w-%d", width),
			ID:      fmt.Sprintf("width-%d", width),
			Style:   btnStyle,
			OnPress: func() { setDemoWidth(width) },
		}, kx.Textf("%d cols", width)))
	}

	box := func(id string, s st.Style, text string) kx.Node {
		return term.Box(term.BoxProps{
			ID:    id,
			Style: demoBoxBase.Width(st.Cells(demoWidth())).Merge(s),
		}, kx.Text(text))
	}

	labeledBox := func(label, id string, s st.Style, text string) kx.Node {
		return term.Box.Style(demoutil.ColumnStyle,
			term.Span.Style(demoutil.HintStyle.Margin(0, 0, 0, 0), kx.Text(label)),
			box(id, s, text),
		)
	}

	return demoutil.SectionCard("section-layout", "3. Alignment, Wrapping, WhiteSpace & Overflow", "TextAlign · TextOverflow · WhiteSpace · OverflowWrap",
		term.Box.Style(demoutil.RowStyle,
			term.Span(term.SpanProps{ID: "width-label", Style: demoutil.LabelStyle}, kx.Textf("Demo width: %d cells", demoWidth())),
			term.Box.Style(demoutil.RowStyle, widthButtons...),
		),
		term.Box.Style(demoutil.StageStyle,
			term.Span.Style(demoutil.LabelStyle, kx.Text("TextAlign (Left / Center / Right)")),
			box("align-left", st.S().TextAlign(st.TextAlignLeft), "Left aligned"),
			box("align-center", st.S().TextAlign(st.TextAlignCenter), "Centered text"),
			box("align-right", st.S().TextAlign(st.TextAlignRight), "Right aligned"),
		),
		term.Box.Style(demoutil.StageStyle,
			term.Span.Style(demoutil.LabelStyle, kx.Text("TextOverflow (Ellipsis vs Clip)")),
			labeledBox("TextOverflowEllipsis + WhiteSpaceNoWrap", "overflow-ellipsis",
				st.S().WhiteSpace(st.WhiteSpaceNoWrap).TextOverflow(st.TextOverflowEllipsis).OverflowX(st.OverflowClip),
				"Single-line terminal text truncates cleanly with an ellipsis when constrained."),
			labeledBox("TextOverflowClip + WhiteSpaceNoWrap", "overflow-clip",
				st.S().WhiteSpace(st.WhiteSpaceNoWrap).TextOverflow(st.TextOverflowClip).OverflowX(st.OverflowClip),
				"Single-line terminal text clips sharply at the box edge without an ellipsis."),
		),
		term.Box.Style(demoutil.StageStyle,
			term.Span.Style(demoutil.LabelStyle, kx.Text("WhiteSpace (Normal / NoWrap / Pre / PreWrap)")),
			labeledBox("WhiteSpaceNormal (collapses spaces, wraps)", "ws-normal",
				st.S().WhiteSpace(st.WhiteSpaceNormal),
				"  Collapsed    spaces   wrap   at   the   box   edge."),
			labeledBox("WhiteSpaceNoWrap (collapses spaces, no soft wrap)", "ws-nowrap",
				st.S().WhiteSpace(st.WhiteSpaceNoWrap).OverflowX(st.OverflowClip),
				"  Collapsed    spaces   stay   on   one   single   line."),
			labeledBox("WhiteSpacePre (preserves spaces & \\n, no soft wrap)", "ws-pre",
				st.S().WhiteSpace(st.WhiteSpacePre).OverflowX(st.OverflowClip),
				"  Kept    spaces\n  &  manual  break."),
			labeledBox("WhiteSpacePreWrap (preserves spaces & wraps)", "ws-prewrap",
				st.S().WhiteSpace(st.WhiteSpacePreWrap),
				"  Kept    spaces   with   automatic   soft   wrapping."),
		),
		term.Box.Style(demoutil.StageStyle,
			term.Span.Style(demoutil.LabelStyle, kx.Text("WordBreak & OverflowWrap (Long Tokens / CJK)")),
			labeledBox("OverflowWrapNormal + WordBreakNormal (clips long URL)", "wrap-normal",
				st.S().OverflowWrap(st.OverflowWrapNormal).WordBreak(st.WordBreakNormal).OverflowX(st.OverflowClip),
				"https://kite.dev/terminal/inline/unbreakable-long-identifier"),
			labeledBox("OverflowWrapBreakWord (breaks long URL cleanly)", "wrap-breakword",
				st.S().OverflowWrap(st.OverflowWrapBreakWord).WordBreak(st.WordBreakNormal),
				"https://kite.dev/terminal/inline/unbreakable-long-identifier"),
			labeledBox("OverflowWrapAnywhere + WordBreakBreakAll", "wrap-anywhere",
				st.S().OverflowWrap(st.OverflowWrapAnywhere).WordBreak(st.WordBreakBreakAll),
				"https://kite.dev/terminal/inline/unbreakable-long-identifier"),
			labeledBox("CJK cluster wrap (WordBreakKeepAll / BreakAnywhere)", "wrap-cjk",
				st.S().WordBreak(st.WordBreakKeepAll),
				"日本語の長い文章もボックス幅に合わせて折り返されます。"),
		),
	)
})

var SandboxSection = kx.FC("SandboxSection", func(kx.NoProps) kx.Node {
	inputVal, setInputVal := kx.UseState(initialInputText)
	areaVal, setAreaVal := kx.UseState(initialAreaText)

	inRunes, inBytes, inGraphemes, inWidth := textStats(inputVal())
	arRunes, arBytes, arGraphemes, _ := textStats(areaVal())
	arLines := strings.Count(areaVal(), "\n") + 1

	reset := func() {
		setInputVal(initialInputText)
		setAreaVal(initialAreaText)
	}

	return demoutil.SectionCard("section-sandbox", "4. Interactive Text Sandbox", "Input · TextArea",
		term.Box.Style(demoutil.RowStyle,
			term.Span.Style(demoutil.HintStyle.Margin(0, 0, 0, 0), kx.Text("Test caret stepping, selection, and editing across ASCII, CJK, combining marks, and emoji.")),
			term.Button(term.ButtonProps{ID: "sandbox-reset", Style: demoutil.BtnStyle, OnPress: reset}, kx.Text("Reset sample")),
		),
		term.Box.Style(demoutil.StageStyle,
			term.Label(term.LabelProps{For: "sandbox-input", Style: demoutil.LabelStyle}, kx.Text("Single-line Input")),
			term.Input(term.InputProps{
				ID:            "sandbox-input",
				Value:         inputVal(),
				Placeholder:   "Type mixed ASCII, CJK, or emoji...",
				Style:         demoutil.InputStyle,
				OnValueChange: setInputVal,
			}),
			term.Box(term.BoxProps{ID: "sandbox-input-stats", Style: demoutil.HintStyle.Margin(0, 0, 0, 0)},
				kx.Textf("Input: %d runes · %d bytes · %d graphemes · %d cells", inRunes, inBytes, inGraphemes, inWidth)),
			term.Label(term.LabelProps{For: "sandbox-textarea", Style: demoutil.LabelStyle.Margin(1, 0, 0, 0)}, kx.Text("Multi-line TextArea")),
			term.TextArea(term.TextAreaProps{
				ID:            "sandbox-textarea",
				Value:         areaVal(),
				Placeholder:   "Type multiple lines...",
				Style:         areaStyle,
				OnValueChange: setAreaVal,
			}),
			term.Box(term.BoxProps{ID: "sandbox-textarea-stats", Style: demoutil.HintStyle.Margin(0, 0, 0, 0)},
				kx.Textf("TextArea: %d runes · %d bytes · %d graphemes · %d lines", arRunes, arBytes, arGraphemes, arLines)),
		),
	)
})

var App = kx.FC("TextShowcase", func(kx.NoProps) kx.Node {
	return demoutil.Showcase(demoutil.ShowcaseProps{
		IDPrefix: "text",
		Title:    "Terminal Text & Unicode Showcase",
		Subtitle: "Cell attributes · uniseg graphemes · wrapping & overflow · interactive sandbox",
		Badge:    "KITE / TERM",
		NoScroll: true,
	},
		term.Box(term.BoxProps{ID: "main-scroll", Style: demoutil.ScrollBodyStyle.Gap(1, 0).Padding(1, 2)},
			AttributesSection(),
			UnicodeSection(),
			LayoutSection(),
			SandboxSection(),
		),
	)
})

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
