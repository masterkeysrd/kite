package main

import (
	"fmt"
	"unicode/utf8"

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
	ink       = style.Hex("#14262e")
	muted     = style.Hex("#4c6772")
	teal      = style.Hex("#0e6b70")
	tealSoft  = style.Hex("#e3f1f2")
	border    = style.Hex("#cddbe0")
	canvasBg  = style.Hex("#edf3f5")
	cardBg    = style.Hex("#ffffff")
	surfaceBg = style.Hex("#f6fafb")
	codeBg    = style.Hex("#eaf1f4")
	darkBg    = style.Hex("#0f2830")
	amber     = style.Hex("#f1ae58")

	focusRing = style.S().Outline(style.Outline{Width: 2, Offset: 1, Color: amber})
	inputFoc  = style.S().Background(cardBg).Border(style.BorderRounded(1, teal, 8))
	btnHover  = style.S().Background(style.Hex("#e2ecef"))

	pageStyle = style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			Width(style.Percent(100)).
			Height(style.Percent(100)).
			Background(canvasBg).
			Color(ink)

	headerStyle = style.S().
			Display(style.DisplayFlex).
			JustifyContent(style.JustifyBetween).
			AlignItems(style.AlignCenter).
			Padding(style.EdgesXY(24, 16)).
			Background(darkBg).
			Color(style.Hex("#ffffff"))

	headerTitle = style.S().FontSize(22).FontWeight(style.FontWeightBold).Color(style.Hex("#ffffff"))
	headerSub   = style.S().FontSize(13).Color(style.Hex("#b7cfd6")).Margin(style.EdgesTRBL(2, 0, 0, 0))
	headerBadge = style.S().
			FontFamily("monospace").
			FontSize(11).
			Color(amber).
			Background(style.Hex("#193b45")).
			Padding(style.EdgesXY(10, 4)).
			Border(style.BorderRounded(1, style.Hex("#285461"), 999))

	scrollStyle = style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			Gap(style.Gap{Row: 16}).
			Flex(style.FlexItem{Grow: 1, Shrink: 1, Basis: style.Px(0)}).
			Padding(style.EdgesXY(24, 18)).
			OverflowY(style.OverflowAuto).
			OverflowX(style.OverflowHidden)

	cardStyle = style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			Gap(style.Gap{Row: 10}).
			Padding(style.EdgesAll(18)).
			Background(cardBg).
			Border(style.BorderRounded(1, border, 14)).
			BoxShadow(style.BoxShadow{OffsetY: 2, Blur: 10, Color: style.RGBA(20, 44, 54, 24)})

	cardHeaderStyle = style.S().
			Display(style.DisplayFlex).
			JustifyContent(style.JustifyBetween).
			AlignItems(style.AlignCenter)

	cardTitleStyle = style.S().FontSize(16).FontWeight(style.FontWeightBold).Color(ink)
	cardTagStyle   = style.S().
			FontFamily("monospace").
			FontSize(11).
			Color(teal).
			Background(tealSoft).
			Padding(style.EdgesXY(8, 2)).
			Border(style.BorderRounded(0, style.Transparent, 6))

	stageStyle = style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			Gap(style.Gap{Row: 8}).
			Padding(style.EdgesAll(14)).
			Background(surfaceBg).
			Border(style.BorderRounded(1, border, 10))

	rowStyle = style.S().
			Display(style.DisplayFlex).
			AlignItems(style.AlignCenter).
			Gap(style.Gap{Column: 10})

	wrapRowStyle = style.S().
			Display(style.DisplayFlex).
			FlexWrap(style.FlexWrapOn).
			AlignItems(style.AlignCenter).
			Gap(style.Gap{Row: 8, Column: 14})

	scriptTagStyle = style.S().
			FontFamily("monospace").
			FontSize(11).
			FontWeight(style.FontWeightBold).
			Color(teal).
			Background(tealSoft).
			Width(style.Px(46)).
			TextAlign(style.TextAlignCenter).
			Padding(style.EdgesXY(4, 2)).
			Border(style.BorderRounded(0, style.Transparent, 5))

	codePillStyle = style.S().
			FontFamily("monospace").
			FontSize(13).
			Color(style.Hex("#0d4f54")).
			Background(codeBg).
			Padding(style.EdgesXY(6, 2)).
			Border(style.BorderRounded(1, border, 5))

	hintStyle = style.S().FontSize(12).Color(muted)

	inputStyle = style.S().
			Width(style.Percent(100)).
			FontSize(15).
			Background(cardBg).
			Border(style.BorderRounded(1, style.Hex("#9db7c0"), 8)).
			Focus(&inputFoc)

	areaStyle = style.S().
			Width(style.Percent(100)).
			Height(style.Px(112)).
			FontSize(14).
			LineHeight(22).
			Background(cardBg).
			Border(style.BorderRounded(1, style.Hex("#9db7c0"), 8)).
			Focus(&inputFoc)

	resetBtnStyle = style.S().
			FontSize(12).
			Color(ink).
			Background(surfaceBg).
			Padding(style.EdgesXY(10, 5)).
			Border(style.BorderRounded(1, border, 7)).
			Hover(&btnHover).
			FocusVisible(&focusRing)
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
			gfx.Label(gfx.LabelProps{For: "ime-textarea", Style: style.S().FontSize(13).FontWeight(style.FontWeightSemiBold).Margin(style.EdgesTRBL(6, 0, 0, 0))},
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
			gfx.View(gfx.ViewProps{Style: style.S().Display(style.DisplayFlex).FlexDirection(style.FlexColumn).Gap(style.Gap{Row: 4})},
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
