package main

import (
	"fmt"
	"unicode/utf8"

	"github.com/masterkeysrd/kite/examples/gfx/demoutil"
	"github.com/masterkeysrd/kite/examples/gfx/internal/preview"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/kitex"
)

const (
	initialInputText = "Hello 世界 🚀 مرحبا"
	initialAreaText  = "Type CJK, accented, RTL, or emoji here:\n" +
		"こんにちは世界 · 你好世界 · 안녕하세요\n" +
		"مرحبا بالعالم · שלום עולם · 🚀 ✨ 🎨\n" +
		"∑ ∫ √ ∞ ≠ ≤ ≥ → ← ↑ ↓"
)

var (
	ink      = demoutil.Ink
	teal     = demoutil.Accent
	sky      = demoutil.Sky
	border   = demoutil.Line
	darkLine = demoutil.DarkLine

	inkText = style.S().Color(ink).
		Media(demoutil.DarkQuery, style.S().Color(demoutil.DarkInk))

	accentText = style.S().Color(teal).
			Media(demoutil.DarkQuery, style.S().Color(sky))

	mutedText = demoutil.MutedStyle

	stageStyle = demoutil.StageStyle.
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			RowGap(8).
			Padding(14).
			Border(style.BorderRounded(1, border, 10)).
			Media(demoutil.DarkQuery, style.S().
				Background(demoutil.DarkSubtleBg).
				Border(style.BorderRounded(1, darkLine, 10)))

	rowStyle = demoutil.RowStyle.ColumnGap(10)

	scriptTagStyle = demoutil.TagStyle.
			FontWeight(style.FontWeightBold).
			Width(style.Px(46)).
			TextAlign(style.TextAlignCenter).
			Padding(2, 4).
			Border(style.BorderRounded(0, style.Transparent, 5))
)

// TypographyStyle holds the styles of App.
type TypographyStyle struct {
	Page, Scroll style.Style
}

var typographyStyle = TypographyStyle{
	Page: demoutil.ShellPageStyle.FlexDirection(style.FlexColumn),

	Scroll: style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		RowGap(16).
		Flex(1, 1, style.Px(0)).
		Padding(18, 24).
		OverflowY(style.OverflowAuto).
		OverflowX(style.OverflowHidden),
}

// App is a typography showcase: scripts, color emoji, weights and an IME sandbox.
var App = kitex.FC("TypographyShowcase", func(kitex.NoProps) kitex.Node {
	s := typographyStyle

	return gfx.View(gfx.ViewProps{ID: "typography-page", Style: s.Page},
		Banner(),
		gfx.View(gfx.ViewProps{ID: "content-scroll", Style: s.Scroll},
			SandboxSection(),
			ScriptsSection(),
			EmojiSection(),
			WeightsSection(),
		),
	)
})

// BannerStyle holds the styles of Banner.
type BannerStyle struct {
	Header, Heading, Title, Sub, Badge style.Style
}

var bannerStyle = BannerStyle{
	Header: style.S().
		Display(style.DisplayFlex).
		JustifyContent(style.JustifyBetween).
		AlignItems(style.AlignCenter).
		Padding(16, 24).
		Background(demoutil.SidebarBg).
		Border(style.Border{Widths: style.Edges{Bottom: 1}, Color: demoutil.SidebarBorder}).
		Color(demoutil.White),

	Heading: style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		RowGap(4),

	Title: style.S().
		FontSize(22).
		FontWeight(style.FontWeightBold).
		Color(demoutil.White),

	Sub: style.S().
		FontSize(13).
		Color(demoutil.DarkMuted).
		MarginTop(2),

	Badge: style.S().
		FontFamily("monospace").
		FontSize(11).
		Color(sky).
		Background(demoutil.SkySoft).
		Padding(4, 10).
		Border(style.BorderRounded(1, style.RGBA(56, 189, 248, 72), 999)),
}

// Banner is the dark header bar with the title and the port badge.
var Banner = kitex.FC("Banner", func(kitex.NoProps) kitex.Node {
	s := bannerStyle

	return gfx.View.Style(s.Header,
		gfx.View.Style(s.Heading,
			gfx.Text.Style(s.Title,
				kitex.Text("Typography & i18n Showcase"),
			),
			gfx.Text.Style(s.Sub,
				kitex.Text("Per-rune font fallback · BiDi shaping · RGBA8 color emoji · "+
					"Variable weights · IME sandbox"),
			),
		),
		gfx.Text.Style(s.Badge,
			kitex.Text("KITE GFX"),
		),
	)
})

// ScriptsSectionStyle holds the styles of ScriptsSection.
type ScriptsSectionStyle struct {
	Stage, Paragraph style.Style
}

var scriptsSectionStyle = ScriptsSectionStyle{
	Stage:     stageStyle,
	Paragraph: inkText.FontSize(15).LineHeight(24),
}

// ScriptsSection shows a mixed-script paragraph and one row per script.
var ScriptsSection = kitex.FC("ScriptsSection", func(kitex.NoProps) kitex.Node {
	s := scriptsSectionStyle

	return SectionCard.Props(SectionCardProps{
		ID:    "section-scripts",
		Title: "Multi-Script & BiDi Fallback",
		Tag:   "Lazy OS Fallback Chain",
	},
		gfx.View.Style(s.Stage,
			gfx.Text(gfx.TextProps{ID: "mixed-paragraph", Style: s.Paragraph},
				kitex.Text(mixedParagraph),
			),
			kitex.Map(scriptSamples, func(sample scriptSample, _ int) kitex.Node {
				return ScriptRow.Props(ScriptRowProps{Key: sample.Code, Sample: sample})
			}),
		),
	)
})

// EmojiSectionStyle holds the styles of EmojiSection.
type EmojiSectionStyle struct {
	Stage style.Style
}

var emojiSectionStyle = EmojiSectionStyle{Stage: stageStyle}

// EmojiSection shows the color emoji sample at several sizes.
var EmojiSection = kitex.FC("EmojiSection", func(kitex.NoProps) kitex.Node {
	s := emojiSectionStyle

	return SectionCard.Props(SectionCardProps{
		ID:    "section-emoji",
		Title: "Color Emoji & Inline Mixing",
		Tag:   "FormatRGBA8 Atlas",
	},
		gfx.View.Style(s.Stage,
			kitex.Map(emojiSizes, func(size float32, _ int) kitex.Node {
				return EmojiRow.Props(EmojiRowProps{
					Key:  fmt.Sprintf("emoji-%g", size),
					Size: size,
				})
			}),
		),
	)
})

// WeightsSectionStyle holds the styles of WeightsSection.
type WeightsSectionStyle struct {
	Stage, WrapRow, Italic, BoldItalic, InlineLabel, CodePill style.Style
}

var weightsSectionStyle = WeightsSectionStyle{
	Stage: stageStyle,

	WrapRow: style.S().
		Display(style.DisplayFlex).
		FlexWrap(style.FlexWrapOn).
		AlignItems(style.AlignCenter).
		Gap(8, 14),

	Italic: inkText.
		FontSize(15).
		FontStyle(style.FontStyleItalic),

	BoldItalic: accentText.
		FontSize(15).
		FontWeight(style.FontWeightBold).
		FontStyle(style.FontStyleItalic),

	InlineLabel: inkText.FontSize(14),

	CodePill: style.S().
		FontFamily("monospace").
		FontSize(13).
		Color(demoutil.AccentHover).
		Background(demoutil.PageBg).
		Padding(2, 6).
		Border(style.BorderRounded(1, border, 5)).
		Media(demoutil.DarkQuery, style.S().
			Color(style.Hex("#7dd3fc")).
			Background(demoutil.DarkSubtleBg).
			Border(style.BorderRounded(1, darkLine, 5))),
}

// WeightsSection shows the weight ramp, italics and inline code.
var WeightsSection = kitex.FC("WeightsSection", func(kitex.NoProps) kitex.Node {
	s := weightsSectionStyle

	return SectionCard.Props(SectionCardProps{
		ID:    "section-weights",
		Title: "Weight, Style & Monospace Ramp",
		Tag:   "300..900 · Italic · Code",
	},
		gfx.View.Style(s.Stage,
			kitex.Map(weightSamples, func(sample weightSample, _ int) kitex.Node {
				return WeightRow.Props(WeightRowProps{Key: sample.Label, Sample: sample})
			}),
		),
		gfx.View.Style(s.Stage,
			gfx.View.Style(s.WrapRow,
				gfx.Text.Style(s.Italic,
					kitex.Text("Italic typography — graceful slant across runs."),
				),
				gfx.Text.Style(s.BoldItalic,
					kitex.Text("Bold Italic emphasis."),
				),
			),
			gfx.View.Style(s.WrapRow,
				gfx.Text.Style(s.InlineLabel,
					kitex.Text("Inline code:"),
				),
				kitex.Map(codeSnippets, func(code string, _ int) kitex.Node {
					return gfx.Text(gfx.TextProps{Key: code, Style: s.CodePill},
						kitex.Text(code),
					)
				}),
			),
		),
	)
})

// SandboxSectionStyle holds the styles of SandboxSection.
type SandboxSectionStyle struct {
	Hint, Stage style.Style
}

var sandboxSectionStyle = SandboxSectionStyle{
	Hint:  demoutil.HintStyle,
	Stage: stageStyle,
}

// SandboxSection is an interactive input and editor for trying IME and BiDi text.
var SandboxSection = kitex.FC("SandboxSection", func(kitex.NoProps) kitex.Node {
	s := sandboxSectionStyle
	inputVal, setInputVal := kitex.UseState(initialInputText)
	areaVal, setAreaVal := kitex.UseState(initialAreaText)
	inputRef := kitex.UseRef[*element.TextInputElement](nil)

	kitex.UseLayoutEffect(func() {
		if el := inputRef.Current; el != nil {
			el.Focus()
		}
	})

	reset := func() {
		setInputVal(initialInputText)
		setAreaVal(initialAreaText)
		if el := inputRef.Current; el != nil {
			el.SetValue(initialInputText)
			el.Focus()
		}
	}

	return SectionCard.Props(SectionCardProps{
		ID:    "section-sandbox",
		Title: "Interactive IME & BiDi Sandbox",
		Tag:   "TextInput · TextArea",
	},
		gfx.Text.Style(s.Hint,
			kitex.Text("Focused on launch — type CJK, accented characters, RTL scripts, "+
				"or color emoji to test IME candidates, caret movement, selection, "+
				"and wrapping."),
		),
		gfx.View.Style(s.Stage,
			InputEditor.Props(InputEditorProps{
				Value:    inputVal(),
				Ref:      inputRef,
				OnChange: setInputVal,
				OnReset:  reset,
			}),
			AreaEditor.Props(AreaEditorProps{
				Value:    areaVal(),
				OnChange: setAreaVal,
			}),
		),
	)
})

var sandboxFieldFocus = style.S().
	Background(demoutil.SurfaceBg).
	Border(style.BorderRounded(1, teal, 8)).
	Media(demoutil.DarkQuery, style.S().
		Background(demoutil.DarkSurfaceBg).
		Border(style.BorderRounded(1, sky, 8)))

// InputEditorStyle holds the styles of InputEditor.
type InputEditorStyle struct {
	Header, Label, Reset, Input, Stats style.Style
}

var inputEditorStyle = InputEditorStyle{
	Header: demoutil.CardHeaderStyle,
	Label:  style.S().FontSize(13).FontWeight(style.FontWeightSemiBold),
	Reset:  demoutil.QuietButtonStyle.FontSize(12).Padding(5, 10),
	Input: style.S().
		Width(style.Pct(100)).
		FontSize(15).
		Focus(&sandboxFieldFocus),
	Stats: demoutil.HintStyle,
}

// InputEditorProps configures an InputEditor.
type InputEditorProps struct {
	Value    string
	Ref      kitex.Ref[*element.TextInputElement]
	OnChange func(value string)
	OnReset  func()
}

// InputEditor is the single-line IME input with its reset button and stats.
var InputEditor = kitex.FC("InputEditor", func(p InputEditorProps) kitex.Node {
	s := inputEditorStyle

	return kitex.Fragment(
		gfx.View.Style(s.Header,
			gfx.Label(gfx.LabelProps{For: "ime-input", Style: s.Label},
				kitex.Text("Single-line IME input"),
			),
			gfx.Button(gfx.ButtonProps{
				ID:      "sandbox-reset",
				Style:   s.Reset,
				OnPress: p.OnReset,
			},
				kitex.Text("Reset sample"),
			),
		),
		gfx.TextInput(gfx.TextInputProps{
			ID:              "ime-input",
			Ref:             p.Ref,
			Value:           p.Value,
			Placeholder:     "Type mixed scripts or emoji...",
			AccessibleLabel: "Interactive IME input",
			Style:           s.Input,
			OnChange:        p.OnChange,
		}),
		gfx.Text(gfx.TextProps{ID: "ime-input-stats", Style: s.Stats},
			kitex.Textf(
				"Input: %d runes · %d UTF-8 bytes",
				utf8.RuneCountInString(p.Value), len(p.Value),
			),
		),
	)
})

// AreaEditorStyle holds the styles of AreaEditor.
type AreaEditorStyle struct {
	Label, Area, Stats style.Style
}

var areaEditorStyle = AreaEditorStyle{
	Label: style.S().FontSize(13).FontWeight(style.FontWeightSemiBold).MarginTop(6),
	Area: style.S().
		Width(style.Pct(100)).
		Height(style.Px(112)).
		FontSize(14).
		LineHeight(22).
		Focus(&sandboxFieldFocus),
	Stats: demoutil.HintStyle,
}

// AreaEditorProps configures an AreaEditor.
type AreaEditorProps struct {
	Value    string
	OnChange func(value string)
}

// AreaEditor is the multi-line wrapping and BiDi editor with its stats.
var AreaEditor = kitex.FC("AreaEditor", func(p AreaEditorProps) kitex.Node {
	s := areaEditorStyle

	return kitex.Fragment(
		gfx.Label(gfx.LabelProps{For: "ime-textarea", Style: s.Label},
			kitex.Text("Multi-line wrapping & BiDi editor"),
		),
		gfx.TextArea(gfx.TextAreaProps{
			ID:              "ime-textarea",
			Value:           p.Value,
			Placeholder:     "Multi-line mixed script text...",
			AccessibleLabel: "Interactive multi-line BiDi editor",
			Style:           s.Area,
			OnChange:        p.OnChange,
		}),
		gfx.Text(gfx.TextProps{ID: "ime-area-stats", Style: s.Stats},
			kitex.Textf(
				"Editor: %d runes · %d UTF-8 bytes",
				utf8.RuneCountInString(p.Value), len(p.Value),
			),
		),
	)
})

// SectionCardStyle holds the styles of SectionCard.
type SectionCardStyle struct {
	Card, Header, Title, Tag style.Style
}

var sectionCardStyle = SectionCardStyle{
	Card:   demoutil.CardStyle.Padding(18),
	Header: demoutil.CardHeaderStyle,
	Title:  demoutil.CardTitleStyle,
	Tag:    demoutil.TagStyle.Padding(2, 8),
}

// SectionCardProps configures a SectionCard.
type SectionCardProps struct {
	ID    string
	Title string
	Tag   string
}

// SectionCard is a titled card that wraps one showcase section.
var SectionCard = kitex.FCC("SectionCard",
	func(p SectionCardProps, body ...kitex.Node) kitex.Node {
		s := sectionCardStyle

		return gfx.View(gfx.ViewProps{ID: p.ID, Style: s.Card},
			gfx.View.Style(s.Header,
				gfx.Text.Style(s.Title,
					kitex.Text(p.Title),
				),
				gfx.Text.Style(s.Tag,
					kitex.Text(p.Tag),
				),
			),
			kitex.Fragment(body...),
		)
	})

// ScriptRowStyle holds the styles of ScriptRow.
type ScriptRowStyle struct {
	Row, Tag, Text style.Style
}

var scriptRowStyle = ScriptRowStyle{
	Row:  rowStyle,
	Tag:  scriptTagStyle,
	Text: inkText.FontSize(14).LineHeight(22),
}

// ScriptRowProps configures a ScriptRow.
type ScriptRowProps struct {
	Key    string
	Sample scriptSample
}

// ScriptRow shows one script sample next to its language code.
var ScriptRow = kitex.FC("ScriptRow", func(p ScriptRowProps) kitex.Node {
	s := scriptRowStyle

	return gfx.View.Style(s.Row,
		gfx.Text.Style(s.Tag,
			kitex.Text(p.Sample.Code),
		),
		gfx.Text.Style(s.Text,
			kitex.Text(p.Sample.Text),
		),
	)
})

// EmojiRowStyle holds the styles of EmojiRow.
type EmojiRowStyle struct {
	Row, Tag style.Style
}

var emojiRowStyle = EmojiRowStyle{
	Row: rowStyle,
	Tag: scriptTagStyle,
}

// EmojiRowProps configures an EmojiRow.
type EmojiRowProps struct {
	Key  string
	Size float32
}

// EmojiRow renders the emoji sample at one font size.
var EmojiRow = kitex.FC("EmojiRow", func(p EmojiRowProps) kitex.Node {
	s := emojiRowStyle
	sample := inkText.FontSize(p.Size).LineHeight(p.Size * 1.45)

	return gfx.View.Style(s.Row,
		gfx.Text.Style(s.Tag,
			kitex.Textf("%.0fpx", p.Size),
		),
		gfx.Text.Style(sample,
			kitex.Text("Launch 🚀 🎨 ✨ 🔥 ✅ 🌍 🎉 🧭 inline!"),
		),
	)
})

// WeightRowStyle holds the styles of WeightRow.
type WeightRowStyle struct {
	Row, Label, Text style.Style
}

var weightRowStyle = WeightRowStyle{
	Row: rowStyle,

	Label: mutedText.
		FontFamily("monospace").
		FontSize(11).
		Width(style.Px(96)),

	Text: inkText.FontSize(15),
}

// WeightRowProps configures a WeightRow.
type WeightRowProps struct {
	Key    string
	Sample weightSample
}

// WeightRow renders the pangram at one font weight.
var WeightRow = kitex.FC("WeightRow", func(p WeightRowProps) kitex.Node {
	s := weightRowStyle
	sample := s.Text.FontWeight(p.Sample.Weight)

	return gfx.View.Style(s.Row,
		gfx.Text.Style(s.Label,
			kitex.Text(p.Sample.Label),
		),
		gfx.Text.Style(sample,
			kitex.Text("Sphinx of black quartz, judge my vow — 0123456789"),
		),
	)
})

const mixedParagraph = "Mixed paragraph: Latin text flows inline with " +
	"日本語 (こんにちは世界), " +
	"中文 (你好世界), " +
	"한국어 (안녕하세요), " +
	"العربية (مرحبا بالعالم), " +
	"עברית (שלום עולם), " +
	"Ελληνικά (Γειά σου Κόσμε), Русский (Привет, мир), " +
	"and math ∑ ∫ √ ∞ ≠ ≤ ≥ → ← ↑ ↓."

type scriptSample struct {
	Code string
	Name string
	Text string
}

var scriptSamples = []scriptSample{
	{"JA", "Japanese", "こんにちは世界 — ひらがな・カタカナ・漢字"},
	{"ZH", "Chinese", "你好世界 — 简体中文排版与字体回退"},
	{"KO", "Korean", "안녕하세요 — 한글 유니코드 렌더링"},
	{
		"AR", "Arabic",
		"مرحبا بالعالم — النص العربي من اليمين إلى اليسار",
	},
	{"HE", "Hebrew", "שלום עולם — טקסט עברי מימין לשמאל"},
	{"EL", "Greek", "Γειά σου Κόσμε — Αλφάβητο και τυπογραφία"},
	{"RU", "Cyrillic", "Привет, мир — кириллица и типографика"},
	{"MATH", "Symbols", "∑ ∫ √ ∞ ≠ ≤ ≥ → ← ↑ ↓ ± × ÷ ∈ ∉ ∀ ∃"},
}

var emojiSizes = []float32{12, 16, 22, 32}

type weightSample struct {
	Label  string
	Weight style.FontWeight
}

var weightSamples = []weightSample{
	{"300 Light", style.FontWeightLight},
	{"400 Regular", style.FontWeightNormal},
	{"500 Medium", style.FontWeightMedium},
	{"600 SemiBold", style.FontWeightSemiBold},
	{"700 Bold", style.FontWeightBold},
	{"800 ExtraBold", style.FontWeight(800)},
	{"900 Black", style.FontWeightBlack},
}

var codeSnippets = []string{
	`fmt.Println("こんにちは 🚀")`,
	`backend.FormatRGBA8`,
	`shaping.Fontmap`,
}

func main() {
	preview.Run("Typography & Text", 920, 700, App())
}
