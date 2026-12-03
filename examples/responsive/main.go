package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/masterkeysrd/kite/backend/uv"
	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/element"
	"github.com/masterkeysrd/kite/engine"
	"github.com/masterkeysrd/kite/event"
	"github.com/masterkeysrd/kite/examples/demoutil"
	"github.com/masterkeysrd/kite/extras/kitex"
	"github.com/masterkeysrd/kite/extras/kitex/kitexdt"
	"github.com/masterkeysrd/kite/style"
	"github.com/masterkeysrd/kite/terminal"
)

var (
	// Blue background on small screen; green background on wide screen (>= 80).
	containerStyle = style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			JustifyContent(style.JustifyCenter).
			AlignItems(style.AlignCenter).
			Width(style.Percent(100)).
			Height(style.Percent(100)).
			Background(style.RGB(20, 20, 255)).
			Media(
			style.Query().MinWidth(80),
			style.S().Background(style.RGB(20, 255, 20)),
		)

	cardStyle = style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			Padding(1).
			Border(style.SingleBorder().Color(style.RGB(255, 255, 255))).
			Background(style.RGB(30, 30, 30))

	titleStyle = style.S().
			Foreground(style.RGB(255, 255, 255)).
			Bold(true)

	bellButtonStyle = style.S().
			Padding(0, 1).
			Border(style.SingleBorder().Color(style.RGB(255, 255, 255))).
			Background(style.RGB(50, 50, 50))

	rootStyle = style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			AlignItems(style.AlignCenter).
			Width(style.Percent(100)).
			Height(style.Percent(100))
)

// App is the portable Kitex root component for the responsive hooks demo.
var App = kitex.FC("App", func(_ kitex.NoProps) kitex.Node {
	viewport := kitex.UseViewportSize()

	_, setTitle := kitex.UseTitle("Kite Responsive Demo")
	ringBell := kitex.UseBell()
	windowFocused := kitex.UseWindowFocus()

	updateProgress := kitex.UseProgressBar()
	progressVal, setProgressVal := kitex.UseState(0)

	kitex.UseInterval(func() {
		nextVal := progressVal() + 2
		if nextVal > 100 {
			nextVal = 0
		}
		setProgressVal(nextVal)
		updateProgress(terminal.ProgressBarIndeterminate, nextVal)
	}, 100*time.Millisecond, progressVal())

	kitex.UseKeyboard(func(e event.KeyEvent) {
		if e.MatchString("q", "ctrl+c", "esc") {
			updateProgress(terminal.ProgressBarHide, 0)
		}
	})

	var infoText string
	if viewport.Width >= 80 {
		infoText = fmt.Sprintf(
			"🖥️ WIDE SCREEN DETECTED (%d cells wide) - Background is GREEN",
			viewport.Width,
		)
	} else {
		infoText = fmt.Sprintf(
			"📱 SMALL SCREEN DETECTED (%d cells wide) - Background is BLUE",
			viewport.Width,
		)
	}

	setTitle(fmt.Sprintf("Responsive: %d x %d", viewport.Width, viewport.Height))

	focusText := "🔴 Inactive (Blurred)"
	if windowFocused {
		focusText = "🟢 Active (Focused)"
	}

	return kitex.Box.Style(
		containerStyle,
		kitex.Box.Style(
			cardStyle,
			kitex.Span.Style(
				titleStyle,
				kitex.Text("⚡ Responsive Styling & Hook Demo ⚡"),
			),
			kitex.Text(""),
			kitex.Text(infoText),
			kitex.Textf(
				"Current viewport dimensions: %d x %d",
				viewport.Width,
				viewport.Height,
			),
			kitex.Textf("Terminal window focus: %s", focusText),
			kitex.Textf("Dock/Tab progress bar: %d%%", progressVal()),
			kitex.Text(""),
			kitex.Button(kitex.ButtonProps{
				OnClick: func(*event.MouseEvent) {
					ringBell()
				},
				Style: bellButtonStyle,
			}, kitex.Text("🔔 Ring Terminal Bell")),
			kitex.Text(""),
			kitex.Text(
				"Resize your terminal to see the background color, "+
					"text, and window title change!",
			),
			kitex.Text(
				"Unfocus the terminal window (switch window) "+
					"to see the focus status change.",
			),
			kitex.Text(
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

	eng := engine.New(b, engine.Options{})
	kitex.EnableDevMode = true

	appMount := element.Box().Style(style.S().Flex(1).Width(style.Percent(100)))
	root := element.Box(
		appMount,
		demoutil.ExitBar(
			demoutil.H("q / Esc / Ctrl+C", "quit"),
		),
	).Style(rootStyle)

	eng.Mount(root)
	kitex.Render(App(), appMount)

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
