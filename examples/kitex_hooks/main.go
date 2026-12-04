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
	kx "github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitexdt"
	"github.com/masterkeysrd/kite/ports/tui"
	"github.com/masterkeysrd/kite/ports/tui/backend/uv"
	st "github.com/masterkeysrd/kite/ports/tui/style"
)

type Styles struct {
	AppContainer st.Style
	Card         st.Style
	Title        st.Style
	LastKeyBox   st.Style
}

var styles = Styles{
	AppContainer: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		JustifyContent(st.JustifyCenter).
		AlignItems(st.AlignCenter).
		Width(st.Percent(100)).
		Height(st.Percent(100)).
		Background(st.RGB(20, 20, 20)),

	Card: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		AlignItems(st.AlignCenter).
		Gap(1),

	Title: st.S().
		Foreground(st.RGB(90, 140, 255)).
		Bold(true),

	LastKeyBox: st.S().
		Margin(1, 0).
		Padding(0, 1).
		Border(st.SingleBorder()).
		Background(st.RGB(30, 30, 40)),
}

var App = kx.FC("App", func(_ kx.NoProps) kx.Node {
	buttonRef := kx.UseRef[dom.Element](nil)
	isFocused := tui.UseFocus(buttonRef)
	getLastKey, setLastKey := kx.UseState("None")

	tui.UseKeyboard(func(e event.KeyEvent) {
		setLastKey(e.Text)
	})

	borderColor := st.RGB(0, 255, 0)
	if isFocused {
		borderColor = st.RGB(255, 0, 0)
	}

	return tui.Box.Style(
		styles.AppContainer,
		tui.Box.Style(styles.Card,
			tui.Span.Style(styles.Title,
				kx.Text("⚡ Kitex Convenience Hooks Demo ⚡"),
			),
			kx.Text("Press any key to update · [Tab] toggles focus."),

			tui.Box.Style(styles.LastKeyBox,
				kx.Textf("Last key: %s", getLastKey()),
			),

			tui.Button(tui.ButtonProps{
				Ref: buttonRef,
				Style: st.S().
					Width(st.Cells(25)).
					Height(st.Cells(3)).
					Padding(0, 1).
					Border(st.SingleBorder().Color(borderColor)).
					Background(st.RGB(40, 40, 40)),
			}, kx.Textf("Focused: %v", isFocused)),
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

	eng := tui.New(b)

	kx.EnableDevMode = true
	root := tui.CreateRoot(eng)
	defer root.Unmount()
	root.Render(demoutil.KitexWithExitBar(App(),
		demoutil.H("Tab", "focus"),
		demoutil.H("q / Esc / Ctrl+C", "quit"),
	))

	ctx, cancel := demoutil.ExitContext(context.Background(), eng, "q", "ctrl+c", "esc")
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
