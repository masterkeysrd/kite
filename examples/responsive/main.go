package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/examples/demoutil"
	kx "github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitexdt"
	"github.com/masterkeysrd/kite/ports/tui"
	"github.com/masterkeysrd/kite/ports/tui/backend/uv"
	el "github.com/masterkeysrd/kite/ports/tui/element"
	st "github.com/masterkeysrd/kite/ports/tui/style"
	"github.com/masterkeysrd/kite/ports/tui/terminal"
)

type Styles struct {
	Container  st.Style
	Card       st.Style
	Title      st.Style
	BellButton st.Style
	Root       st.Style
	AppMount   st.Style
}

var styles = Styles{
	Container: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		JustifyContent(st.JustifyCenter).
		AlignItems(st.AlignCenter).
		Width(st.Percent(100)).
		Height(st.Percent(100)).
		Background(st.RGB(20, 20, 255)).
		Media(
			st.Query().MinWidth(80),
			st.S().Background(st.RGB(20, 255, 20)),
		),

	Card: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		Padding(1).
		Border(st.SingleBorder().Color(st.RGB(255, 255, 255))).
		Background(st.RGB(30, 30, 30)),

	Title: st.S().
		Foreground(st.RGB(255, 255, 255)).
		Bold(true),

	BellButton: st.S().
		Padding(0, 1).
		Border(st.SingleBorder().Color(st.RGB(255, 255, 255))).
		Background(st.RGB(50, 50, 50)),

	Root: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		AlignItems(st.AlignCenter).
		Width(st.Percent(100)).
		Height(st.Percent(100)),

	AppMount: st.S().
		Flex(1).
		Width(st.Percent(100)),
}

// App is the portable Kitex root component for the responsive hooks demo.
var App = kx.FC("App", func(_ kx.NoProps) kx.Node {
	viewport := tui.UseViewportSize()

	_, setTitle := tui.UseTitle("Kite Responsive Demo")
	ringBell := tui.UseBell()
	windowFocused := tui.UseWindowFocus()

	updateProgress := tui.UseProgressBar()
	progressVal, setProgressVal := kx.UseState(0)

	kx.UseInterval(func() {
		nextVal := progressVal() + 2
		if nextVal > 100 {
			nextVal = 0
		}
		setProgressVal(nextVal)
		updateProgress(terminal.ProgressBarIndeterminate, nextVal)
	}, 100*time.Millisecond, progressVal())

	tui.UseKeyboard(func(e event.KeyEvent) {
		if e.MatchString("q", "ctrl+c", "esc") {
			updateProgress(terminal.ProgressBarHide, 0)
		}
	})

	var infoText string
	if viewport.Width >= 80 {
		infoText = fmt.Sprintf(
			"🖥️ WIDE SCREEN DETECTED (%v cells wide) - Background is GREEN",
			viewport.Width,
		)
	} else {
		infoText = fmt.Sprintf(
			"📱 SMALL SCREEN DETECTED (%v cells wide) - Background is BLUE",
			viewport.Width,
		)
	}

	setTitle(fmt.Sprintf("Responsive: %v x %v", viewport.Width, viewport.Height))

	focusText := "🔴 Inactive (Blurred)"
	if windowFocused {
		focusText = "🟢 Active (Focused)"
	}

	return tui.Box.Style(styles.Container,
		tui.Box.Style(styles.Card,
			tui.Span.Style(styles.Title,
				kx.Text("⚡ Responsive Styling & Hook Demo ⚡"),
			),
			kx.Text(""),
			kx.Text(infoText),
			kx.Textf("Current viewport dimensions: %v x %v", viewport.Width, viewport.Height),
			kx.Textf("Terminal window focus: %s", focusText),
			kx.Textf("Dock/Tab progress bar: %d%%", progressVal()),
			kx.Text(""),
			tui.Button(tui.ButtonProps{
				OnClick: func(*event.MouseEvent) {
					ringBell()
				},
				Style: styles.BellButton,
			}, kx.Text("🔔 Ring Terminal Bell")),
			kx.Text(""),
			kx.Text(
				"Resize your terminal to see the background color, "+
					"text, and window title change!",
			),
			kx.Text(
				"Unfocus the terminal window (switch window) "+
					"to see the focus status change.",
			),
			kx.Text(
				"Look at your terminal tab/dock header "+
					"to see the native progress bar updating!",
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

	eng := tui.New(b)
	kx.EnableDevMode = true

	appMount := el.Box().Style(styles.AppMount)
	root := el.Box(
		appMount,
		demoutil.ExitBar(
			demoutil.H("q / Esc / Ctrl+C", "quit"),
		),
	).Style(styles.Root)

	eng.Mount(root)
	tui.Render(App(), appMount)

	ctx, cancel := demoutil.ExitContext(
		context.Background(),
		eng,
		"q",
		"ctrl+c",
		"esc",
	)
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
