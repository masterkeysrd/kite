package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/examples/demoutil"
	"github.com/masterkeysrd/kite/ports/tui"
	"github.com/masterkeysrd/kite/ports/tui/backend/uv"
	el "github.com/masterkeysrd/kite/ports/tui/element"
	st "github.com/masterkeysrd/kite/ports/tui/style"
)

type Styles struct {
	Root          st.Style
	Spacer        st.Style
	FooterRow     st.Style
	Title         st.Style
	TopSeparator  st.Style
	Label         st.Style
	Input         st.Style
	Placeholder   st.Style
	Card          st.Style
	Hint          st.Style
	UsernameValue st.Style
}

var styles = Styles{
	Root: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		JustifyContent(st.JustifyCenter).
		AlignItems(st.AlignCenter).
		Width(st.Percent(100)).
		Height(st.Percent(100)).
		Background(st.RGB(18, 18, 23)),

	Spacer: st.S().
		Height(st.Cells(1)),

	FooterRow: st.S().
		Margin(1, 0, 0, 0),

	Title: st.S().
		Padding(0, 2).
		Width(st.Percent(100)).
		Margin(0, 0, 1, 0).
		Foreground(st.RGB(200, 210, 255)).
		Bold(true).
		TextAlign(st.TextAlignCenter),

	TopSeparator: st.S().
		Width(st.Percent(100)).
		Height(st.Cells(1)).
		Margin(0, 0, 1, 0).
		Background(st.RGB(45, 48, 65)),

	Label: st.S().
		Foreground(st.RGB(160, 165, 200)),

	Input: st.S().
		Width(st.Cells(30)).
		Padding(0, 1).
		Border(st.SingleBorder().
			Color(st.RGB(60, 65, 90))).
		Background(st.RGB(22, 24, 35)).
		Foreground(st.RGB(220, 225, 255)),

	Placeholder: st.S().
		Foreground(st.RGB(120, 100, 150)).
		Italic(true),

	Card: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		Width(st.Cells(36)).
		Padding(1, 2).
		Border(st.SingleBorder().
			Color(st.RGB(60, 65, 90))).
		Background(st.RGB(28, 30, 40)),

	Hint: st.S().
		Foreground(st.RGB(80, 85, 110)),

	UsernameValue: st.S().
		Foreground(st.RGB(100, 200, 130)).
		Bold(true),
}

func App() dom.Element {
	var (
		form        *el.FormElement
		usernameInp *el.InputElement
		echo        *el.SpanElement
		feedback    *el.BoxElement
	)

	root := el.Box(styles.Root,
		el.Form(styles.Card,
			el.Box(styles.Title, "Sign In"),
			el.Box(styles.TopSeparator),
			el.Label(styles.Label, "Username").For("username"),
			el.Input("").
				WithID("username").
				WithName("username").
				WithPlaceholder("Type username...").
				Style(styles.Input).
				Ref(&usernameInp),
			el.Box(styles.Spacer),
			el.Label(styles.Label, "Password").For("password"),
			el.Input("").
				WithID("password").
				WithName("password").
				WithPassword(true).
				WithPlaceholder("Type password...").
				WithPlaceholderStyle(styles.Placeholder).
				Style(styles.Input),
			el.Button("Sign In").Type("submit"),
			el.Box(styles.FooterRow,
				el.Span(styles.Hint, "Username value: "),
				el.Span(styles.UsernameValue, "(empty)").Ref(&echo),
			),
			el.Box().Ref(&feedback),
		).Ref(&form),
	)

	usernameInp.OnChange(func(v string) {
		if v == "" {
			echo.SetText("(empty)")
			return
		}
		echo.SetText(v)
	})

	form.AddEventListener(event.EventSubmit, func(e event.Event) {
		values := e.(*event.SubmitEvent).FormData
		if values["username"] == "" || values["password"] == "" {
			feedback.SetText("Enter a username and password.")
			return
		}
		feedback.SetTextf("Form submitted for %s.", values["username"])
	})

	return root
}

func main() {
	defer demoutil.SetupLogging()()

	b, err := uv.New()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}

	eng := tui.New(b)
	eng.Mount(demoutil.WithExitBar(App(),
		demoutil.H("Tab", "next field"),
		demoutil.H("Shift+Tab", "previous field"),
		demoutil.H("Ctrl+C", "quit"),
	))

	ctx, cancel := demoutil.ExitContext(context.Background(), eng)
	defer cancel()

	if _, err := devtools.Install(eng, devtools.Options{}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}

	if err := eng.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		fmt.Fprintln(os.Stderr, err)
	}
}
