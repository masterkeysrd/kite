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
	initialAreaText  = "Type CJK, accented, RTL, or emoji here:\nこんにちは世界 · 你好世界 · 안녕하세요\nمرحبا بالعالم · שלום עולם · 🚀 ✨ 🎨\n∑ ∫ √ ∞ ≠ ≤ ≥ → ← ↑ ↓"
)

var (
	ink      = demoutil.Ink
	muted    = demoutil.Muted
	teal     = demoutil.Accent
	sky      = demoutil.Sky
	border   = demoutil.Line
	darkLine = demoutil.DarkLine
	cardBg   = demoutil.SurfaceBg

	focusRing = demoutil.FocusRing
	inputFoc  = style.S().Background(cardBg).Border(style.BorderRounded(1, teal, 8)).Media(demoutil.DarkQuery, style.S().Background(demoutil.DarkSurfaceBg).Border(style.BorderRounded(1, sky, 8)))

	pageStyle = demoutil.ShellPageStyle.FlexDirection(style.FlexColumn)

	headerStyle = style.S().
			Display(style.DisplayFlex).
			JustifyContent(style.JustifyBetween).
			AlignItems(style.AlignCenter).
			Padding(16, 24).
			Background(demoutil.SidebarBg).
			Border(style.Border{Widths: style.Edges{Bottom: 1}, Color: demoutil.SidebarBorder}).
			Color(demoutil.White)

	headerTitle = style.S().FontSize(22).FontWeight(style.FontWeightBold).Color(demoutil.White)
	headerSub   = style.S().FontSize(13).Color(demoutil.DarkMuted).MarginTop(2)
	headerBadge = style.S().
			FontFamily("monospace").
			FontSize(11).
			Color(sky).
			Background(demoutil.SkySoft).
			Padding(4, 10).
			Border(style.BorderRounded(1, style.RGBA(56, 189, 248, 72), 999))

	scrollStyle = style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			RowGap(16).
			Flex(1, 1, style.Px(0)).
			Padding(18, 24).
			OverflowY(style.OverflowAuto).
			OverflowX(style.OverflowHidden)

	cardStyle = demoutil.CardStyle.Padding(18)

	cardHeaderStyle = demoutil.CardHeaderStyle
	cardTitleStyle  = demoutil.CardTitleStyle
	cardTagStyle    = demoutil.TagStyle.Padding(2, 8)
	stageStyle      = demoutil.StageStyle.
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			RowGap(8).
			Padding(14).
			Border(style.BorderRounded(1, border, 10)).
			Media(demoutil.DarkQuery, style.S().
				Background(demoutil.DarkSubtleBg).
				Border(style.BorderRounded(1, darkLine, 10)))

	rowStyle     = demoutil.RowStyle.ColumnGap(10)
	wrapRowStyle = style.S().Display(style.DisplayFlex).FlexWrap(style.FlexWrapOn).AlignItems(style.AlignCenter).Gap(8, 14)

	scriptTagStyle = demoutil.TagStyle.
			FontWeight(style.FontWeightBold).
			Width(style.Px(46)).
			TextAlign(style.TextAlignCenter).
			Padding(2, 4).
			Border(style.BorderRounded(0, style.Transparent, 5))

	codePillStyle = style.S().
			FontFamily("monospace").
			FontSize(13).
			Color(demoutil.AccentHover).
			Background(demoutil.PageBg).
			Padding(2, 6).
			Border(style.BorderRounded(1, border, 5)).
			Media(demoutil.DarkQuery, style.S().
				Color(style.Hex("#7dd3fc")).
				Background(demoutil.DarkSubtleBg).
				Border(style.BorderRounded(1, darkLine, 5)))

	hintStyle = demoutil.HintStyle

	inputStyle = style.S().
			Width(style.Pct(100)).
			FontSize(15).
			Focus(&inputFoc)

	areaStyle = style.S().
			Width(style.Pct(100)).
			Height(style.Px(112)).
			FontSize(14).
			LineHeight(22).
			Focus(&inputFoc)

	resetBtnStyle = demoutil.QuietButtonStyle.FontSize(12).Padding(5, 10)
)

type scriptSample struct {
	Code string
	Name string
	Text string
}

var scriptSamples = []scriptSample{
	{"JA", "Japanese", "こんにちは世界 — ひらがな・カタカナ・漢字"},
	{"ZH", "Chinese", "你好世界 — 简体中文排版与字体回退"},
	{"KO", "Korean", "안녕하세요 — 한글 유니코드 렌더링"},
	{"AR", "Arabic", "مرحبا بالعالم — النص العربي من اليمين إلى اليسار"},
	{"HE", "Hebrew", "שלום עולם — טקסט עברי מימין לשמאל"},
	{"EL", "Greek", "Γειά σου Κόσμε — Αλφάβητο και τυπογραφία"},
	{"RU", "Cyrillic", "Привет, мир — кириллица и типографика"},
	{"MATH", "Symbols", "∑ ∫ √ ∞ ≠ ≤ ≥ → ← ↑ ↓ ± × ÷ ∈ ∉ ∀ ∃"},
}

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

func sectionCard(id, title, tag string, body ...kitex.Node) kitex.Node {
	children := make([]kitex.Node, 0, len(body)+1)
	children = append(children, gfx.View(gfx.ViewProps{Style: cardHeaderStyle},
		gfx.Text(gfx.TextProps{Style: cardTitleStyle}, kitex.Text(title)),
		gfx.Text(gfx.TextProps{Style: cardTagStyle}, kitex.Text(tag)),
	))
	children = append(children, body...)
	return gfx.View(gfx.ViewProps{ID: id, Style: cardStyle}, children...)
}

var SandboxSection = kitex.FC("SandboxSection", func(kitex.NoProps) kitex.Node {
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

	return sectionCard("section-sandbox", "Interactive IME & BiDi Sandbox", "TextInput · TextArea",
		gfx.Text(gfx.TextProps{Style: hintStyle},
			kitex.Text("Focused on launch — type CJK, accented characters, RTL scripts, or color emoji to test IME candidates, caret movement, selection, and wrapping.")),
		gfx.View(gfx.ViewProps{Style: stageStyle},
			gfx.View(gfx.ViewProps{Style: cardHeaderStyle},
				gfx.Label(gfx.LabelProps{For: "ime-input", Style: style.S().FontSize(13).FontWeight(style.FontWeightSemiBold)},
					kitex.Text("Single-line IME input")),
				gfx.Button(gfx.ButtonProps{ID: "sandbox-reset", Style: resetBtnStyle, OnPress: reset},
					kitex.Text("Reset sample")),
			),
			gfx.TextInput(gfx.TextInputProps{
				ID:              "ime-input",
				Ref:             inputRef,
				Value:           inputVal(),
				Placeholder:     "Type mixed scripts or emoji...",
				AccessibleLabel: "Interactive IME input",
				Style:           inputStyle,
				OnChange:        setInputVal,
			}),
			gfx.Text(gfx.TextProps{ID: "ime-input-stats", Style: hintStyle},
				kitex.Textf("Input: %d runes · %d UTF-8 bytes", utf8.RuneCountInString(inputVal()), len(inputVal()))),
			gfx.Label(gfx.LabelProps{For: "ime-textarea", Style: style.S().FontSize(13).FontWeight(style.FontWeightSemiBold).MarginTop(6)},
				kitex.Text("Multi-line wrapping & BiDi editor")),
			gfx.TextArea(gfx.TextAreaProps{
				ID:              "ime-textarea",
				Value:           areaVal(),
				Placeholder:     "Multi-line mixed script text...",
				AccessibleLabel: "Interactive multi-line BiDi editor",
				Style:           areaStyle,
				OnChange:        setAreaVal,
			}),
			gfx.Text(gfx.TextProps{ID: "ime-area-stats", Style: hintStyle},
				kitex.Textf("Editor: %d runes · %d UTF-8 bytes", utf8.RuneCountInString(areaVal()), len(areaVal()))),
		),
	)
})

var App = kitex.FC("TypographyShowcase", func(kitex.NoProps) kitex.Node {
	scriptRows := make([]kitex.Node, 0, len(scriptSamples)+1)
	scriptRows = append(scriptRows,
		gfx.Text(gfx.TextProps{
			ID:    "mixed-paragraph",
			Style: style.S().FontSize(15).LineHeight(24).Color(ink),
		}, kitex.Text("Mixed paragraph: Latin text flows inline with 日本語 (こんにちは世界), 中文 (你好世界), 한국어 (안녕하세요), العربية (مرحبا بالعالم), עברית (שלום עולם), Ελληνικά (Γειά σου Κόσμε), Русский (Привет, мир), and math ∑ ∫ √ ∞ ≠ ≤ ≥ → ← ↑ ↓.")),
	)
	for _, s := range scriptSamples {
		scriptRows = append(scriptRows, gfx.View(gfx.ViewProps{Key: s.Code, Style: rowStyle},
			gfx.Text(gfx.TextProps{Style: scriptTagStyle}, kitex.Text(s.Code)),
			gfx.Text(gfx.TextProps{Style: style.S().FontSize(14).LineHeight(22).Color(ink)}, kitex.Text(s.Text)),
		))
	}

	emojiSizes := []float32{12, 16, 22, 32}
	emojiRows := make([]kitex.Node, 0, len(emojiSizes))
	for _, sz := range emojiSizes {
		emojiRows = append(emojiRows, gfx.View(gfx.ViewProps{Key: fmt.Sprintf("emoji-%g", sz), Style: rowStyle},
			gfx.Text(gfx.TextProps{Style: scriptTagStyle}, kitex.Textf("%.0fpx", sz)),
			gfx.Text(gfx.TextProps{
				Style: style.S().FontSize(sz).LineHeight(sz * 1.45).Color(ink),
			}, kitex.Text("Launch 🚀 🎨 ✨ 🔥 ✅ 🌍 🎉 🧭 inline!")),
		))
	}

	weightNodes := make([]kitex.Node, 0, len(weightSamples))
	for _, w := range weightSamples {
		weightNodes = append(weightNodes, gfx.View(gfx.ViewProps{Key: w.Label, Style: rowStyle},
			gfx.Text(gfx.TextProps{Style: style.S().FontFamily("monospace").FontSize(11).Color(muted).Width(style.Px(96))},
				kitex.Text(w.Label)),
			gfx.Text(gfx.TextProps{Style: style.S().FontSize(15).FontWeight(w.Weight).Color(ink)},
				kitex.Text("Sphinx of black quartz, judge my vow — 0123456789")),
		))
	}

	return gfx.View(gfx.ViewProps{ID: "typography-page", Style: pageStyle},
		gfx.View(gfx.ViewProps{Style: headerStyle},
			gfx.View(gfx.ViewProps{Style: style.S().Display(style.DisplayFlex).FlexDirection(style.FlexColumn).RowGap(4)},
				gfx.Text(gfx.TextProps{Style: headerTitle}, kitex.Text("Typography & i18n Showcase")),
				gfx.Text(gfx.TextProps{Style: headerSub},
					kitex.Text("Per-rune font fallback · BiDi shaping · RGBA8 color emoji · Variable weights · IME sandbox")),
			),
			gfx.Text(gfx.TextProps{Style: headerBadge}, kitex.Text("KITE GFX")),
		),
		gfx.View(gfx.ViewProps{ID: "content-scroll", Style: scrollStyle},
			SandboxSection(),
			sectionCard("section-scripts", "Multi-Script & BiDi Fallback", "Lazy OS Fallback Chain",
				gfx.View(gfx.ViewProps{Style: stageStyle}, scriptRows...),
			),
			sectionCard("section-emoji", "Color Emoji & Inline Mixing", "FormatRGBA8 Atlas",
				gfx.View(gfx.ViewProps{Style: stageStyle}, emojiRows...),
			),
			sectionCard("section-weights", "Weight, Style & Monospace Ramp", "300..900 · Italic · Code",
				gfx.View(gfx.ViewProps{Style: stageStyle}, weightNodes...),
				gfx.View(gfx.ViewProps{Style: stageStyle},
					gfx.View(gfx.ViewProps{Style: wrapRowStyle},
						gfx.Text(gfx.TextProps{Style: style.S().FontSize(15).FontStyle(style.FontStyleItalic).Color(ink)},
							kitex.Text("Italic typography — graceful slant across runs.")),
						gfx.Text(gfx.TextProps{Style: style.S().FontSize(15).FontWeight(style.FontWeightBold).FontStyle(style.FontStyleItalic).Color(teal)},
							kitex.Text("Bold Italic emphasis.")),
					),
					gfx.View(gfx.ViewProps{Style: wrapRowStyle},
						gfx.Text(gfx.TextProps{Style: style.S().FontSize(14).Color(ink)}, kitex.Text("Inline code:")),
						gfx.Text(gfx.TextProps{Style: codePillStyle}, kitex.Text(`fmt.Println("こんにちは 🚀")`)),
						gfx.Text(gfx.TextProps{Style: codePillStyle}, kitex.Text(`gpu.FormatRGBA8`)),
						gfx.Text(gfx.TextProps{Style: codePillStyle}, kitex.Text(`shaping.Fontmap`)),
					),
				),
			),
		),
	)
})

func main() {
	preview.Run("Typography & Text", 920, 700, App())
}
