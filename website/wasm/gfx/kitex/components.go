package kitex

import (
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/website/wasm/gfx/demo"
)

func init() {
	demo.Register(demo.Spec{
		Name:   "doc-kitex-card",
		Width:  220,
		Height: 168,
		Node:   CardDemo,
	})
	demo.Register(demo.Spec{
		Name:   "doc-kitex-error-boundary",
		Width:  320,
		Height: 168,
		Node: func() kitex.Node {
			return gfx.View.Style(demo.Default.Container, ErrorBoundaryDemo())
		},
	})
}

func ActionButton(label string, press func()) kitex.Node {
	return gfx.Button(gfx.ButtonProps{
		Style:   demo.Default.Button,
		OnPress: press,
	}, kitex.Text(label))
}

var cardStyles = struct {
	Heading style.Style
	Column  style.Style
}{
	Heading: demo.Default.SectionLabel.Margin(0),
	Column:  demo.Default.Column(),
}

//snippet:start doc-kitex-card
type CardProps struct {
	Title string
}

var Card = kitex.FCC("Card", func(p CardProps, children ...kitex.Node) kitex.Node {
	return gfx.View.Style(cardStyles.Column,
		gfx.View.Style(cardStyles.Heading, kitex.Text(p.Title)),
		kitex.Fragment(children...),
	)
})

var CardDemo = kitex.FC("CardDemo", func(kitex.NoProps) kitex.Node {
	items, setItems := kitex.UseState([]string{"Build", "Test", "Ship"})

	handleReorder := func() {
		current := items()
		last := len(current) - 1
		setItems(append([]string{current[last]}, current[:last]...))
	}

	return Card.Props(CardProps{Title: "Tasks"},
		kitex.Map(items(), func(item string, _ int) kitex.Node {
			return gfx.View(gfx.ViewProps{Key: item}, kitex.Text(item))
		}),
		ActionButton("Reorder", handleReorder),
	)
})

//snippet:end

var boundaryStyles = func() struct {
	Root        style.Style
	Toolbar     style.Style
	Tab         style.Style
	TabActive   style.Style
	Card        style.Style
	ErrorCard   style.Style
	Title       style.Style
	ErrorText   style.Style
	CrashButton style.Style
	RetryButton style.Style
	Muted       style.Style
} {
	focusRing := style.S().Outline(style.Outline{
		Width:  2,
		Offset: 1,
		Color:  style.Hex("#f1ae58"),
	})

	tabHover := style.S().Background(style.Hex("#e6eff2"))
	tabPress := style.S().Background(style.Hex("#dff2f2")).Color(style.Hex("#116f73"))

	tabActiveHover := style.S().Background(style.Hex("#cde8e8"))
	tabActivePress := style.S().Background(style.Hex("#bce0e0"))

	crashHover := style.S().Background(style.Hex("#fecaca"))
	crashPress := style.S().Background(style.Hex("#fca5a5"))

	retryHover := style.S().Background(style.Hex("#0a5559"))
	retryPress := style.S().Background(style.Hex("#084447"))

	return struct {
		Root        style.Style
		Toolbar     style.Style
		Tab         style.Style
		TabActive   style.Style
		Card        style.Style
		ErrorCard   style.Style
		Title       style.Style
		ErrorText   style.Style
		CrashButton style.Style
		RetryButton style.Style
		Muted       style.Style
	}{
		Root: style.S().
			Width(style.Percent(100)).
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			AlignItems(style.AlignStart).
			RowGap(8),
		Toolbar: style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexRow).
			AlignItems(style.AlignCenter).
			ColumnGap(8),
		Tab: style.S().
			Display(style.DisplayInlineBlock).
			Padding(4, 10).
			FontSize(13).
			FontWeight(style.FontWeightMedium).
			Color(style.Hex("#142e37")).
			Background(style.Hex("#f6fafb")).
			Border(style.BorderRounded(1, style.Hex("#c9d9df"), 6)).
			Cursor(style.CursorPointer).
			Hover(&tabHover).
			FocusVisible(&focusRing).
			Active(&tabPress),
		TabActive: style.S().
			Display(style.DisplayInlineBlock).
			Padding(4, 10).
			FontSize(13).
			FontWeight(style.FontWeightBold).
			Color(style.Hex("#116f73")).
			Background(style.Hex("#dff2f2")).
			Border(style.BorderRounded(1, style.Hex("#116f73"), 6)).
			Cursor(style.CursorPointer).
			Hover(&tabActiveHover).
			FocusVisible(&focusRing).
			Active(&tabActivePress),
		Card: style.S().
			Width(style.Percent(100)).
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			AlignItems(style.AlignStart).
			RowGap(6).
			Padding(8, 12).
			Background(style.Hex("#ffffff")).
			Border(style.BorderRounded(1, style.Hex("#c9d9df"), 8)),
		ErrorCard: style.S().
			Width(style.Percent(100)).
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			AlignItems(style.AlignStart).
			RowGap(6).
			Padding(8, 12).
			Background(style.Hex("#fef2f2")).
			Border(style.BorderRounded(1, style.Hex("#dc2626"), 8)),
		Title: style.S().
			FontSize(13).
			FontWeight(style.FontWeightMedium).
			Color(style.Hex("#142e37")),
		ErrorText: style.S().
			FontSize(13).
			FontWeight(style.FontWeightBold).
			Color(style.Hex("#b91c1c")),
		CrashButton: style.S().
			Display(style.DisplayInlineBlock).
			Padding(5, 11).
			FontSize(13).
			FontWeight(style.FontWeightBold).
			Color(style.Hex("#b91c1c")).
			Background(style.Hex("#fee2e2")).
			Border(style.BorderRounded(1, style.Hex("#f87171"), 6)).
			Cursor(style.CursorPointer).
			Hover(&crashHover).
			FocusVisible(&focusRing).
			Active(&crashPress),
		RetryButton: style.S().
			Display(style.DisplayInlineBlock).
			Padding(5, 11).
			FontSize(13).
			FontWeight(style.FontWeightBold).
			Color(style.Hex("#ffffff")).
			Background(style.Hex("#116f73")).
			Border(style.BorderRounded(1, style.Hex("#116f73"), 6)).
			Cursor(style.CursorPointer).
			Hover(&retryHover).
			FocusVisible(&focusRing).
			Active(&retryPress),
		Muted: style.S().
			FontSize(12).
			Color(style.Hex("#486670")),
	}
}()

//snippet:start doc-kitex-error-boundary
type PreviewProps struct {
	DocID string
}

var Preview = kitex.FC("Preview", func(p PreviewProps) kitex.Node {
	failed, setFailed := kitex.UseState(false)
	if failed() {
		panic("cannot render " + p.DocID)
	}

	handleCrash := func() { setFailed(true) }

	return gfx.View.Style(
		boundaryStyles.Card,
		gfx.Text.Style(boundaryStyles.Title, kitex.Textf("Preview: %s", p.DocID)),
		gfx.Button(gfx.ButtonProps{
			Style:   boundaryStyles.CrashButton,
			OnPress: handleCrash,
		}, kitex.Text("Crash preview")),
	)
})

var ErrorBoundaryDemo = kitex.FC("ErrorBoundaryDemo", func(kitex.NoProps) kitex.Node {
	docID, setDocID := kitex.UseState("Doc A")
	errors, setErrors := kitex.UseState(0)

	handleDocA := func() { setDocID("Doc A") }
	handleDocB := func() { setDocID("Doc B") }
	handleError := func(any, []byte) {
		setErrors.Update(func(n int) int { return n + 1 })
	}
	renderFallback := func(err any, reset func()) kitex.Node {
		return gfx.View.Style(
			boundaryStyles.ErrorCard,
			gfx.Text.Style(boundaryStyles.ErrorText, kitex.Textf("Crashed: %v", err)),
			gfx.Button(gfx.ButtonProps{
				Style:   boundaryStyles.RetryButton,
				OnPress: reset,
			}, kitex.Text("Retry preview")),
		)
	}

	docAStyle := boundaryStyles.Tab
	docBStyle := boundaryStyles.Tab
	if docID() == "Doc A" {
		docAStyle = boundaryStyles.TabActive
	} else {
		docBStyle = boundaryStyles.TabActive
	}

	return gfx.View.Style(
		boundaryStyles.Root,
		gfx.View.Style(
			boundaryStyles.Toolbar,
			gfx.Button(gfx.ButtonProps{
				Style:   docAStyle,
				OnPress: handleDocA,
			}, kitex.Text("Doc A")),
			gfx.Button(gfx.ButtonProps{
				Style:   docBStyle,
				OnPress: handleDocB,
			}, kitex.Text("Doc B")),
		),
		kitex.ErrorBoundary(kitex.ErrorBoundaryProps{
			Key:       "preview",
			ResetKeys: []any{docID()},
			OnError:   handleError,
			Fallback:  renderFallback,
		}, Preview.Props(PreviewProps{DocID: docID()})),
		gfx.Text.Style(
			boundaryStyles.Muted,
			kitex.Textf("Errors caught: %d", errors()),
		),
	)
})

//snippet:end
