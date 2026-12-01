package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/masterkeysrd/kite/backend/uv"
	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/element"
	"github.com/masterkeysrd/kite/engine"
	"github.com/masterkeysrd/kite/examples/demoutil"

	"time"

	"github.com/masterkeysrd/kite/event"
	"github.com/masterkeysrd/kite/extras/kitex"
	"github.com/masterkeysrd/kite/extras/kitex/kitexdt"
	"github.com/masterkeysrd/kite/style"
	"github.com/masterkeysrd/kite/terminal"
)

var (
	// Base container style.
	containerStyle = style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			JustifyContent(style.JustifyCenter).
			AlignItems(style.AlignCenter).
			Width(style.Percent(100)).
			Height(style.Percent(100)).
			Background(style.RGB(20, 20, 255)). // Blue background on small screen
		// Conditional media query style using the new static media rules system:
		Media(style.Query().MinWidth(80), style.S().
			Background(style.RGB(20, 255, 20))) // Green background on wide screen

	cardStyle = style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			Padding(1).
			Border(style.SingleBorder().Color(style.RGB(255, 255, 255))).
			Background(style.RGB(30, 30, 30))

	titleStyle = style.S().
			Foreground(style.RGB(255, 255, 255)).
			Bold(true)

	rootStyle = style.S().
			Width(style.Percent(100)).
			Height(style.Percent(100))
)

func makeApp() kitex.Node {
	return kitex.FC("App", func(_ kitex.NoProps) kitex.Node {
		// Use the new UseViewportSize reactive hook
		viewport := kitex.UseViewportSize()

		// Use the new UseTitle and UseBell hooks
		_, setTitle := kitex.UseTitle("Kite Responsive Demo")
		ringBell := kitex.UseBell()

		// Use the new UseWindowFocus hook
		windowFocused := kitex.UseWindowFocus()

		// Use the new UseProgressBar hook
		updateProgress := kitex.UseProgressBar()
		progressVal, setProgressVal := kitex.UseState(0)

		// Increment progress bar automatically
		kitex.UseInterval(func() {
			nextVal := progressVal() + 2
			if nextVal > 100 {
				nextVal = 0
			}
			setProgressVal(nextVal)
			updateProgress(terminal.ProgressBarIndeterminate, nextVal)
		}, 100*time.Millisecond, progressVal())

		// Global keyboard listener to allow exiting the app
		kitex.UseKeyboard(func(e event.KeyEvent) {
			if e.MatchString("q", "ctrl+c", "esc") {
				// Clear the progress bar before exiting
				updateProgress(terminal.ProgressBarHide, 0)
			}
		})

		// Decide what layout to show based on the viewport width.
		var infoText string
		if viewport.Width >= 80 {
			infoText = fmt.Sprintf("🖥️ WIDE SCREEN DETECTED (%d cells wide) - Background is GREEN", viewport.Width)
		} else {
			infoText = fmt.Sprintf("📱 SMALL SCREEN DETECTED (%d cells wide) - Background is BLUE", viewport.Width)
		}

		// Update title dynamically whenever the viewport size changes
		setTitle(fmt.Sprintf("Responsive: %d x %d", viewport.Width, viewport.Height))

		var focusText string
		if windowFocused {
			focusText = "🟢 Active (Focused)"
		} else {
			focusText = "🔴 Inactive (Blurred)"
		}

		return kitex.Box.Style(
			containerStyle,
			kitex.Box.Style(
				cardStyle,
				kitex.Span.Style(titleStyle, kitex.Text("⚡ Responsive Styling & Hook Demo ⚡")),
				kitex.Text(""),
				kitex.Text(infoText),
				kitex.Text(fmt.Sprintf("Current viewport dimensions: %d x %d", viewport.Width, viewport.Height)),
				kitex.Text(fmt.Sprintf("Terminal window focus: %s", focusText)),
				kitex.Text(fmt.Sprintf("Dock/Tab progress bar: %d%%", progressVal())),
				kitex.Text(""),
				kitex.Button(kitex.ButtonProps{
					OnClick: func(ev *event.MouseEvent) {
						ringBell()
					},
					Style: style.S().
						Padding(0, 1).
						Border(style.SingleBorder().Color(style.RGB(255, 255, 255))).
						Background(style.RGB(50, 50, 50)),
				}, kitex.Text("🔔 Ring Terminal Bell")),
				kitex.Text(""),
				kitex.Text("Resize your terminal to see the background color, text, and window title change!"),
				kitex.Text("Unfocus the terminal window (switch window) to see the focus status change."),
				kitex.Text("Look at your terminal tab/dock header to see the native progress bar updating!"),
				demoutil.KitexExitBar(
					demoutil.H("q / Esc / Ctrl+C", "quit"),
				),
			),
		)
	})()
}

func main() {
	defer demoutil.SetupLogging()()

	b, err := uv.New()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}

	eng := engine.New(b, engine.Options{})

	kitex.EnableDevMode = true
	container := element.Box().Style(rootStyle)
	eng.Mount(container)
	kitex.Render(makeApp(), container)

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
