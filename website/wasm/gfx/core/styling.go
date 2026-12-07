package core

import (
	"time"

	"github.com/masterkeysrd/kite/core/animation"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/website/wasm/gfx/demo"
)

func init() {
	demo.Register(demo.Spec{
		Name:   "doc-styling",
		Width:  320,
		Height: 104,
		Node:   func() kitex.Node { return frameNode(SaveButtonDemo()) },
	})
	demo.Register(demo.Spec{
		Name:   "doc-styling-when",
		Width:  320,
		Height: 104,
		Node:   func() kitex.Node { return frameNode(ConditionalStyleDemo()) },
	})
	demo.Register(demo.Spec{
		Name:   "doc-styling-decoration",
		Width:  432,
		Height: 108,
		Node:   func() kitex.Node { return frameNode(DecorationCardsDemo()) },
	})
	demo.Register(demo.Spec{
		Name:   "doc-styling-animation",
		Width:  320,
		Height: 108,
		Node:   func() kitex.Node { return frameNode(DeclarativeAnimationDemo()) },
	})
	demo.Register(demo.Spec{
		Name:   "doc-styling-scheme",
		Width:  320,
		Height: 136,
		Node:   func() kitex.Node { return frameNode(ColorSchemePanelDemo()) },
	})
}

var stylingStyles = struct {
	Column       style.Style
	Row          style.Style
	CardsRow     style.Style
	Button       style.Style
	ActiveButton style.Style
	Muted        style.Style
}{
	Column: style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		AlignItems(style.AlignStart).
		RowGap(10),
	Row: style.S().
		Display(style.DisplayFlex).
		AlignItems(style.AlignCenter).
		ColumnGap(8),
	CardsRow: style.S().
		Display(style.DisplayFlex).
		AlignItems(style.AlignCenter).
		ColumnGap(12).
		MarginTop(6),
	Button:       demo.Default.Button,
	ActiveButton: demo.Default.ActiveButton,
	Muted:        style.S().Color(demo.Default.Colors.Muted),
}

//snippet:start doc-styling-reactive
var (
	saveHover    = style.S().Background(style.Hex("#0a5559"))
	saveActive   = style.S().Background(style.Hex("#073d40"))
	saveFocus    = style.S().Outline(style.Outline{Width: 2, Offset: 2, Color: style.Hex("#f1ae58")})
	saveDisabled = style.S().Opacity(0.45).Cursor(style.CursorNotAllowed)

	saveButtonStyle = style.S().
			Padding(7, 16).
			Background(style.Hex("#116f73")).
			Color(style.White).
			FontWeight(style.FontWeightBold).
			Border(style.BorderRounded(1, style.Hex("#116f73"), 6)).
			Cursor(style.CursorPointer).
			Hover(&saveHover).
			FocusVisible(&saveFocus).
			Active(&saveActive).
			Disabled(&saveDisabled)
)

var SaveButtonDemo = kitex.FC("SaveButtonDemo", func(kitex.NoProps) kitex.Node {
	saves, setSaves := kitex.UseState(0)
	locked, setLocked := kitex.UseState(false)

	toggleLabel := "Disable"
	if locked() {
		toggleLabel = "Enable"
	}

	handleSave := func() {
		setSaves.Update(func(n int) int { return n + 1 })
	}
	handleToggle := func() {
		setLocked.Update(func(v bool) bool { return !v })
	}

	return gfx.View.Style(stylingStyles.Column,
		gfx.View.Style(stylingStyles.Row,
			gfx.Button(gfx.ButtonProps{
				Style:    saveButtonStyle,
				Disabled: locked(),
				OnPress:  handleSave,
			}, kitex.Text("Save")),
			gfx.Button(gfx.ButtonProps{
				Style:   stylingStyles.Button,
				OnPress: handleToggle,
			}, kitex.Text(toggleLabel)),
		),
		gfx.Text.Style(stylingStyles.Muted,
			kitex.Textf("Saved %d times", saves()),
		),
	)
})

//snippet:end

//snippet:start doc-styling-imperative
func NewSaveButtonDemo() *element.ViewElement {
	var (
		save   *element.ButtonElement
		toggle *element.ButtonElement
		status *element.TextElement
	)

	hover := style.S().Background(style.Hex("#0a5559"))
	active := style.S().Background(style.Hex("#073d40"))
	focus := style.S().Outline(style.Outline{Width: 2, Offset: 2, Color: style.Hex("#f1ae58")})
	disabled := style.S().Opacity(0.45).Cursor(style.CursorNotAllowed)

	saveStyle := style.S().
		Padding(7, 16).
		Background(style.Hex("#116f73")).
		Color(style.White).
		FontWeight(style.FontWeightBold).
		Border(style.BorderRounded(1, style.Hex("#116f73"), 6)).
		Cursor(style.CursorPointer).
		Hover(&hover).
		FocusVisible(&focus).
		Active(&active).
		Disabled(&disabled)

	root := element.View(stylingStyles.Column,
		element.View(stylingStyles.Row,
			element.Button(saveStyle, "Save").
				Ref(&save),
			element.Button(stylingStyles.Button, "Disable").
				Ref(&toggle),
		),
		element.Text(stylingStyles.Muted, "Saved 0 times").
			Ref(&status),
	)

	saves := 0
	locked := false

	save.OnPress(func() {
		saves++
		status.SetTextf("Saved %d times", saves)
	})

	toggle.OnPress(func() {
		locked = !locked
		save.SetDisabled(locked)
		if locked {
			toggle.SetText("Enable")
		} else {
			toggle.SetText("Disable")
		}
	})

	return root
}

//snippet:end

//snippet:start doc-styling-when-reactive
var (
	badgeBase = style.S().
			Display(style.DisplayInlineBlock).
			Padding(5, 12).
			FontWeight(style.FontWeightBold).
			Background(style.Hex("#e6f6f2")).
			Color(style.Hex("#0f766e")).
			Border(style.BorderRounded(1, style.Hex("#0f766e"), 999))

	badgeWarning = style.S().
			Background(style.Hex("#fef3c7")).
			Color(style.Hex("#b45309")).
			Border(style.BorderRounded(1, style.Hex("#d97706"), 999))
)

var ConditionalStyleDemo = kitex.FC("ConditionalStyleDemo", func(kitex.NoProps) kitex.Node {
	failed, setFailed := kitex.UseState(false)

	badgeStyle := badgeBase
	label := "Build passing"
	if failed() {
		badgeStyle = badgeBase.Merge(badgeWarning)
		label = "Build failed"
	}

	handleToggle := func() {
		setFailed.Update(func(v bool) bool { return !v })
	}

	return gfx.View.Style(stylingStyles.Column,
		gfx.View.Style(badgeStyle, kitex.Text(label)),
		gfx.Button(gfx.ButtonProps{
			Style:   stylingStyles.Button,
			OnPress: handleToggle,
		}, kitex.Text("Toggle failure")),
	)
})

//snippet:end

//snippet:start doc-styling-when-imperative
func NewConditionalStyleDemo() *element.ViewElement {
	var (
		badge  *element.ViewElement
		toggle *element.ButtonElement
	)

	base := style.S().
		Display(style.DisplayInlineBlock).
		Padding(5, 12).
		FontWeight(style.FontWeightBold).
		Background(style.Hex("#e6f6f2")).
		Color(style.Hex("#0f766e")).
		Border(style.BorderRounded(1, style.Hex("#0f766e"), 999))

	warning := style.S().
		Background(style.Hex("#fef3c7")).
		Color(style.Hex("#b45309")).
		Border(style.BorderRounded(1, style.Hex("#d97706"), 999))

	root := element.View(stylingStyles.Column,
		element.View(base, "Build passing").
			Ref(&badge),
		element.Button(stylingStyles.Button, "Toggle failure").
			Ref(&toggle),
	)

	failed := false
	toggle.OnPress(func() {
		failed = !failed
		if failed {
			badge.SetStyle(base.Merge(warning))
			badge.SetText("Build failed")
		} else {
			badge.SetStyle(base)
			badge.SetText("Build passing")
		}
	})

	return root
}

//snippet:end

//snippet:start doc-styling-decoration-reactive
var (
	decorCard = style.S().
			Padding(12, 14).
			Background(style.White).
			Color(style.Hex("#142e37")).
			FontWeight(style.FontWeightMedium).
			Border(style.BorderRounded(1, style.Hex("#c9d9df"), 10))

	shadowCard = decorCard.BoxShadow(style.BoxShadow{
		OffsetY: 5,
		Blur:    12,
		Color:   style.RGBA(20, 46, 55, 55),
	})

	outlineCard = decorCard.Outline(style.Outline{
		Width:  2,
		Offset: 2,
		Color:  style.Hex("#f1ae58"),
	})

	fadedCard = decorCard.Opacity(0.55)

	liftedCard = decorCard.
			Transform(style.TranslateY(style.Px(-4))).
			BoxShadow(style.BoxShadow{
			OffsetY: 6,
			Blur:    14,
			Color:   style.RGBA(17, 111, 115, 60),
		})
)

var DecorationCardsDemo = kitex.FC("DecorationCardsDemo", func(kitex.NoProps) kitex.Node {
	return gfx.View.Style(stylingStyles.CardsRow,
		gfx.View.Style(shadowCard, kitex.Text("Shadow")),
		gfx.View.Style(outlineCard, kitex.Text("Outline")),
		gfx.View.Style(fadedCard, kitex.Text("Opacity")),
		gfx.View.Style(liftedCard, kitex.Text("Lifted")),
	)
})

//snippet:end

//snippet:start doc-styling-decoration-imperative
func NewDecorationCardsDemo() *element.ViewElement {
	card := style.S().
		Padding(12, 14).
		Background(style.White).
		Color(style.Hex("#142e37")).
		FontWeight(style.FontWeightMedium).
		Border(style.BorderRounded(1, style.Hex("#c9d9df"), 10))

	shadow := card.BoxShadow(style.BoxShadow{
		OffsetY: 5,
		Blur:    12,
		Color:   style.RGBA(20, 46, 55, 55),
	})
	ring := card.Outline(style.Outline{
		Width:  2,
		Offset: 2,
		Color:  style.Hex("#f1ae58"),
	})
	faded := card.Opacity(0.55)
	lifted := card.
		Transform(style.TranslateY(style.Px(-4))).
		BoxShadow(style.BoxShadow{
			OffsetY: 6,
			Blur:    14,
			Color:   style.RGBA(17, 111, 115, 60),
		})

	return element.View(stylingStyles.CardsRow,
		element.View(shadow, "Shadow"),
		element.View(ring, "Outline"),
		element.View(faded, "Opacity"),
		element.View(lifted, "Lifted"),
	)
}

//snippet:end

//snippet:start doc-styling-animation-reactive
var (
	sweepAnim = &style.Animation{
		From:      style.S().Transform(style.TranslateX(style.Percent(0))),
		To:        style.S().Transform(style.TranslateX(style.Percent(150))),
		Duration:  900 * time.Millisecond,
		Ease:      animation.EaseInOutCubic,
		Direction: style.AnimationAlternate,
		Infinite:  true,
	}

	sweepTrackStyle = style.S().
			Width(style.Px(260)).
			Height(style.Px(10)).
			Background(style.Hex("#d5e5e8")).
			Border(style.BorderRounded(0, style.Transparent, 5)).
			OverflowX(style.OverflowClip).
			OverflowY(style.OverflowClip)

	sweepBarIdle = style.S().
			Width(style.Percent(40)).
			Height(style.Percent(100)).
			Background(style.Hex("#116f73")).
			Border(style.BorderRounded(0, style.Transparent, 5))

	sweepBarActive = sweepBarIdle.Animation(sweepAnim)
)

var DeclarativeAnimationDemo = kitex.FC("DeclarativeAnimationDemo", func(kitex.NoProps) kitex.Node {
	running, setRunning := kitex.UseState(true)

	barStyle := sweepBarIdle
	toggleLabel := "Resume"
	statusLabel := "Paused"
	if running() {
		barStyle = sweepBarActive
		toggleLabel = "Pause"
		statusLabel = "Running (paint-only)"
	}

	handleToggle := func() {
		setRunning.Update(func(v bool) bool { return !v })
	}

	return gfx.View.Style(stylingStyles.Column,
		gfx.View.Style(sweepTrackStyle,
			gfx.View(gfx.ViewProps{ID: "sweep-bar", Style: barStyle}),
		),
		gfx.View.Style(stylingStyles.Row,
			gfx.Button(gfx.ButtonProps{
				Style:   stylingStyles.Button,
				OnPress: handleToggle,
			}, kitex.Text(toggleLabel)),
			gfx.Text.Style(stylingStyles.Muted, kitex.Text(statusLabel)),
		),
	)
})

//snippet:end

//snippet:start doc-styling-animation-imperative
func NewDeclarativeAnimationDemo() *element.ViewElement {
	var (
		bar    *element.ViewElement
		toggle *element.ButtonElement
		status *element.TextElement
	)

	sweep := &style.Animation{
		From:      style.S().Transform(style.TranslateX(style.Percent(0))),
		To:        style.S().Transform(style.TranslateX(style.Percent(150))),
		Duration:  900 * time.Millisecond,
		Ease:      animation.EaseInOutCubic,
		Direction: style.AnimationAlternate,
		Infinite:  true,
	}

	track := style.S().
		Width(style.Px(260)).
		Height(style.Px(10)).
		Background(style.Hex("#d5e5e8")).
		Border(style.BorderRounded(0, style.Transparent, 5)).
		OverflowX(style.OverflowClip).
		OverflowY(style.OverflowClip)

	barIdle := style.S().
		Width(style.Percent(40)).
		Height(style.Percent(100)).
		Background(style.Hex("#116f73")).
		Border(style.BorderRounded(0, style.Transparent, 5))

	barActive := barIdle.Animation(sweep)

	root := element.View(stylingStyles.Column,
		element.View(track,
			element.View(barActive).
				WithID("sweep-bar").
				Ref(&bar),
		),
		element.View(stylingStyles.Row,
			element.Button(stylingStyles.Button, "Pause").
				Ref(&toggle),
			element.Text(stylingStyles.Muted, "Running (paint-only)").
				Ref(&status),
		),
	)

	running := true
	toggle.OnPress(func() {
		running = !running
		if running {
			bar.SetStyle(barActive)
			toggle.SetText("Pause")
			status.SetText("Running (paint-only)")
		} else {
			bar.SetStyle(barIdle)
			toggle.SetText("Resume")
			status.SetText("Paused")
		}
	})

	return root
}

//snippet:end

//snippet:start doc-styling-scheme-reactive
type schemePreset struct {
	Card  style.Style
	Title style.Style
	Body  style.Style
}

var (
	lightPreset = schemePreset{
		Card: style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			RowGap(4).
			Width(style.Px(264)).
			Padding(10, 14).
			Background(style.White).
			Color(style.Hex("#142e37")).
			Border(style.BorderRounded(1, style.Hex("#c9d9df"), 8)),
		Title: style.S().FontWeight(style.FontWeightBold),
		Body:  style.S().Color(style.Hex("#486670")),
	}

	darkPreset = schemePreset{
		Card: style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			RowGap(4).
			Width(style.Px(264)).
			Padding(10, 14).
			Background(style.Hex("#16262d")).
			Color(style.Hex("#e8f1f3")).
			Border(style.BorderRounded(1, style.Hex("#2a4048"), 8)),
		Title: style.S().FontWeight(style.FontWeightBold),
		Body:  style.S().Color(style.Hex("#93aeb6")),
	}
)

var ColorSchemePanelDemo = kitex.FC("ColorSchemePanelDemo", func(kitex.NoProps) kitex.Node {
	scheme, setScheme := kitex.UseState(gfx.ColorSchemeLight)

	preset := lightPreset
	heading := "Light surface"
	darkBtnStyle := stylingStyles.Button
	lightBtnStyle := stylingStyles.ActiveButton
	if scheme() == gfx.ColorSchemeDark {
		preset = darkPreset
		heading = "Dark surface"
		darkBtnStyle = stylingStyles.ActiveButton
		lightBtnStyle = stylingStyles.Button
	}

	handleDark := func() { setScheme(gfx.ColorSchemeDark) }
	handleLight := func() { setScheme(gfx.ColorSchemeLight) }

	return gfx.View.Style(stylingStyles.Column,
		gfx.View.Style(stylingStyles.Row,
			gfx.Button(gfx.ButtonProps{
				Style:   darkBtnStyle,
				OnPress: handleDark,
			}, kitex.Text("Dark")),
			gfx.Button(gfx.ButtonProps{
				Style:   lightBtnStyle,
				OnPress: handleLight,
			}, kitex.Text("Light")),
		),
		gfx.View(gfx.ViewProps{ID: "scheme-card", Style: preset.Card},
			gfx.Text.Style(preset.Title, kitex.Text(heading)),
			gfx.Text.Style(preset.Body, kitex.Text("Selected from a style preset.")),
		),
	)
})

//snippet:end

//snippet:start doc-styling-scheme-imperative
func NewColorSchemePanelDemo() *element.ViewElement {
	var (
		darkBtn  *element.ButtonElement
		lightBtn *element.ButtonElement
		card     *element.ViewElement
		title    *element.TextElement
		body     *element.TextElement
	)

	root := element.View(stylingStyles.Column,
		element.View(stylingStyles.Row,
			element.Button(stylingStyles.Button, "Dark").
				Ref(&darkBtn),
			element.Button(stylingStyles.ActiveButton, "Light").
				Ref(&lightBtn),
		),
		element.View(lightPreset.Card,
			element.Text(lightPreset.Title, "Light surface").
				Ref(&title),
			element.Text(lightPreset.Body, "Selected from a style preset.").
				Ref(&body),
		).
			WithID("scheme-card").
			Ref(&card),
	)

	apply := func(scheme gfx.ColorScheme) {
		if scheme == gfx.ColorSchemeDark {
			card.SetStyle(darkPreset.Card)
			title.SetStyle(darkPreset.Title)
			body.SetStyle(darkPreset.Body)
			title.SetText("Dark surface")
			darkBtn.SetStyle(stylingStyles.ActiveButton)
			lightBtn.SetStyle(stylingStyles.Button)
			return
		}
		card.SetStyle(lightPreset.Card)
		title.SetStyle(lightPreset.Title)
		body.SetStyle(lightPreset.Body)
		title.SetText("Light surface")
		darkBtn.SetStyle(stylingStyles.Button)
		lightBtn.SetStyle(stylingStyles.ActiveButton)
	}

	darkBtn.OnPress(func() { apply(gfx.ColorSchemeDark) })
	lightBtn.OnPress(func() { apply(gfx.ColorSchemeLight) })

	return root
}

//snippet:end
