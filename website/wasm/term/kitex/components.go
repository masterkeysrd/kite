package kitex

import (
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/website/wasm/term/demo"
)

func init() {
	demo.Register(demo.Spec{
		Name: "doc-kitex-card",
		Cols: 24,
		Rows: 11,
		Node: CardDemo,
	})
	demo.Register(demo.Spec{
		Name: "doc-kitex-error-boundary",
		Cols: 38,
		Rows: 10,
		Node: ErrorBoundaryDemo,
	})
}

func ActionButton(label string, press func()) kitex.Node {
	return term.Button(term.ButtonProps{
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
	return term.Box.Style(cardStyles.Column,
		term.Box.Style(cardStyles.Heading, kitex.Text(p.Title)),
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
			return term.Box(term.BoxProps{Key: item}, kitex.Text(item))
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
	ErrorText   style.Style
	CrashButton style.Style
	RetryButton style.Style
	Status      style.Style
} {
	tabHover := style.S().
		Background(style.Hex("#24324d")).
		Foreground(style.Hex("#f8fafc")).
		Bold(true).
		Reverse(false)
	tabActivePress := style.S().
		Background(style.Hex("#163a59")).
		Foreground(style.Hex("#38bdf8")).
		Bold(true).
		Reverse(false)

	activeTabTone := style.S().
		Foreground(style.Hex("#38bdf8")).
		Bold(true).
		Reverse(false)
	activeTabHover := activeTabTone.Background(style.Hex("#1c486e"))
	activeTabPress := activeTabTone.Background(style.Hex("#122f49"))

	crashHover := style.S().
		Background(style.Hex("#5c2630")).
		Foreground(style.Hex("#ffffff")).
		Bold(true).
		Reverse(false)
	crashPress := style.S().
		Background(style.Hex("#2f151b")).
		Foreground(style.Hex("#f87171")).
		Bold(true).
		Reverse(false)

	retryHover := style.S().
		Background(style.Hex("#1a476d")).
		Foreground(style.Hex("#ffffff")).
		Bold(true).
		Reverse(false)
	retryFocus := retryHover.Foreground(style.Hex("#38bdf8"))
	retryPress := retryFocus.Background(style.Hex("#0e283e"))

	return struct {
		Root        style.Style
		Toolbar     style.Style
		Tab         style.Style
		TabActive   style.Style
		Card        style.Style
		ErrorCard   style.Style
		ErrorText   style.Style
		CrashButton style.Style
		RetryButton style.Style
		Status      style.Style
	}{
		Root: style.S().
			Width(style.Percent(100)).
			Height(style.Percent(100)).
			Padding(1, 2).
			Background(style.Hex("#0b1120")).
			Foreground(style.Hex("#e2e8f0")).
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			AlignItems(style.AlignStart).
			Gap(1, 0),
		Toolbar: style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexRow).
			AlignItems(style.AlignCenter).
			Gap(0, 1),
		Tab: style.S().
			Border(style.EmptyBorder()).
			Padding(0, 1).
			Background(style.Hex("#182235")).
			Foreground(style.Hex("#e2e8f0")).
			Reverse(false).
			Hover(tabHover).
			Focus(tabHover).
			Active(tabActivePress),
		TabActive: activeTabTone.
			Background(style.Hex("#163a59")).
			Border(style.EmptyBorder()).
			Padding(0, 1).
			Hover(activeTabHover).
			Focus(activeTabHover).
			Active(activeTabPress),
		Card: style.S().
			Width(style.Percent(100)).
			Border(style.RoundedBorder().Color(style.Hex("#334866"))).
			Background(style.Hex("#111a2e")).
			Foreground(style.Hex("#e2e8f0")).
			Padding(0, 1).
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			AlignItems(style.AlignStart),
		ErrorCard: style.S().
			Width(style.Percent(100)).
			Border(style.RoundedBorder().Color(style.Hex("#f87171"))).
			Background(style.Hex("#2b141a")).
			Foreground(style.Hex("#fecaca")).
			Padding(0, 1).
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			AlignItems(style.AlignStart),
		ErrorText: style.S().
			Foreground(style.Hex("#f87171")).
			Bold(true),
		CrashButton: style.S().
			Border(style.EmptyBorder()).
			Padding(0, 1).
			Background(style.Hex("#3f1d24")).
			Foreground(style.Hex("#fca5a5")).
			Bold(true).
			Reverse(false).
			Hover(crashHover).
			Focus(crashHover).
			Active(crashPress),
		RetryButton: style.S().
			Border(style.EmptyBorder()).
			Padding(0, 1).
			Background(style.Hex("#133450")).
			Foreground(style.Hex("#f8fafc")).
			Bold(true).
			Reverse(false).
			Hover(retryHover).
			Focus(retryFocus).
			Active(retryPress),
		Status: style.S().
			Foreground(style.Hex("#8ca0ba")),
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

	return term.Box.Style(
		boundaryStyles.Card,
		kitex.Textf("Preview: %s", p.DocID),
		term.Button(term.ButtonProps{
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
		return term.Box.Style(
			boundaryStyles.ErrorCard,
			term.Box.Style(boundaryStyles.ErrorText, kitex.Textf("Crashed: %v", err)),
			term.Button(term.ButtonProps{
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

	return term.Box.Style(
		boundaryStyles.Root,
		term.Box.Style(
			boundaryStyles.Toolbar,
			term.Button(term.ButtonProps{
				Style:   docAStyle,
				OnPress: handleDocA,
			}, kitex.Text("Doc A")),
			term.Button(term.ButtonProps{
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
		term.Box.Style(
			boundaryStyles.Status,
			kitex.Textf("Errors caught: %d", errors()),
		),
	)
})

//snippet:end
