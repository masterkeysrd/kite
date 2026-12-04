package main

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"os"

	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/examples/term/demoutil"
	kx "github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitexdt"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/backend/uv"
	st "github.com/masterkeysrd/kite/term/style"
)

type Styles struct {
	Btn          st.Style
	AppContainer st.Style
	AppTitle     st.Style
	ButtonRow    st.Style
	ProviderBox  st.Style
}

var styles = Styles{
	Btn: st.S().
		Margin(0, 1).
		Padding(0, 1).
		Background(st.RGB(70, 70, 90)).
		Foreground(color.White),

	AppContainer: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		Padding(1, 2).
		Background(st.RGB(15, 15, 20)),

	AppTitle: st.S().
		Margin(0, 0, 1, 0).
		Foreground(st.RGB(255, 200, 50)).
		Bold(true),

	ButtonRow: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		Margin(0, 0, 1, 0),

	ProviderBox: st.S().
		Margin(1, 0).
		Padding(1, 1).
		Border(st.SingleBorder()),
}

func getThemeStyle(theme Theme) st.Style {
	var bg, fg color.Color
	switch theme {
	case ThemeDark:
		bg = st.RGB(25, 25, 30)
		fg = st.RGB(240, 240, 245)
	case ThemeBlue:
		bg = st.RGB(15, 35, 75)
		fg = st.RGB(210, 230, 255)
	default: // ThemeLight
		bg = st.RGB(245, 245, 245)
		fg = st.RGB(30, 30, 35)
	}

	return st.S().
		Margin(1, 0).
		Padding(1, 2).
		Border(st.SingleBorder()).
		Background(bg).
		Foreground(fg)
}

type Theme string

const (
	ThemeLight Theme = "light"
	ThemeDark  Theme = "dark"
	ThemeBlue  Theme = "blue"
)

var ThemeContext = kx.CreateContext(ThemeLight)

var ConsumerComponent = kx.FC("ConsumerComponent", func(_ kx.NoProps) kx.Node {
	theme := kx.UseContext(ThemeContext)
	themeStyle := getThemeStyle(theme)

	return term.Box.Style(themeStyle,
		kx.Textf("Consumer (Current Theme: %s)", theme),
	)
})

var DefaultConsumer = kx.FC("DefaultConsumer", func(_ kx.NoProps) kx.Node {
	theme := kx.UseContext(ThemeContext)
	themeStyle := getThemeStyle(theme)

	themeStyle = themeStyle.Border(st.DoubleBorder())

	return term.Box.Style(themeStyle,
		kx.Textf("Default Consumer - Outside Provider (Theme: %s)", theme),
	)
})

var App = kx.FC("App", func(_ kx.NoProps) kx.Node {
	outerTheme, setOuterTheme := kx.UseState(ThemeDark)
	innerTheme, setInnerTheme := kx.UseState(ThemeBlue)

	toggleOuter := func() {
		switch outerTheme() {
		case ThemeLight:
			setOuterTheme(ThemeDark)
		case ThemeDark:
			setOuterTheme(ThemeBlue)
		case ThemeBlue:
			setOuterTheme(ThemeLight)
		}
	}

	toggleInner := func() {
		switch innerTheme() {
		case ThemeLight:
			setInnerTheme(ThemeDark)
		case ThemeDark:
			setInnerTheme(ThemeBlue)
		case ThemeBlue:
			setInnerTheme(ThemeLight)
		}
	}

	return term.Box.Style(styles.AppContainer,

		term.Box.Style(styles.AppTitle, kx.Text("⚛️ Kitex Context System Demo")),

		term.Box.Style(styles.ButtonRow,
			term.Button(term.ButtonProps{
				OnPress: toggleOuter,
				Style:   styles.Btn,
			}, kx.Text("Toggle Outer Theme")),

			term.Button(term.ButtonProps{
				OnPress: toggleInner,
				Style:   styles.Btn,
			}, kx.Text("Toggle Inner Theme")),
		),

		DefaultConsumer(),

		ThemeContext.Provider(outerTheme(),
			term.Box.Style(styles.ProviderBox,
				kx.Textf("Outer Provider (Providing: %s)", outerTheme()),

				ConsumerComponent(),

				ThemeContext.Provider(innerTheme(),
					term.Box.Style(styles.ProviderBox,
						kx.Textf(
							"Nested Inner Provider (Providing: %s)",
							innerTheme(),
						),

						ConsumerComponent(),
					),
				),
			),
		),
	)
})

func main() {
	defer demoutil.SetupLogging()()

	b, err := uv.New()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}

	eng := term.New(b)

	kx.EnableDevMode = true
	root := term.CreateRoot(eng)
	defer root.Unmount()
	root.Render(demoutil.KitexWithExitBar(App(),
		demoutil.H("q / Ctrl+C", "quit"),
	))

	ctx, cancel := demoutil.ExitContext(context.Background(), eng, "q", "ctrl+c")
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
