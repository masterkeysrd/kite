// Package main demonstrates the TextAreaElement component introduced in TSK-025.
//
// It renders a multi-line text editor with a status bar. The demo shows:
//
//   - Multi-line editing with Enter, Backspace, and Delete
//   - 2D navigation using Arrow keys (Up/Down/Left/Right)
//   - Intrinsic soft-wrapping via white-space: pre-wrap
//   - Emergency breaking via overflow-wrap: break-word
//   - Programmatic scrolling to keep the cursor in view
//   - Real-time line and column count in the footer
//   - Ctrl+C exits the application
package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/masterkeysrd/kite/backend"
	"github.com/masterkeysrd/kite/backend/mock"
	"github.com/masterkeysrd/kite/backend/uv"
	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/element"
	"github.com/masterkeysrd/kite/engine"
	"github.com/masterkeysrd/kite/event"
	"github.com/masterkeysrd/kite/examples/demoutil"
	"github.com/masterkeysrd/kite/style"
)

var (
	statusRowStyle = style.S().Margin(1, 0, 0, 0)
)

// ── palette ──────────────────────────────────────────────────────────────────

var (
	colBG     = style.RGB(18, 18, 23)    // app background
	colCard   = style.RGB(28, 30, 40)    // editor surface
	colBorder = style.RGB(60, 65, 90)    // editor border
	colTitle  = style.RGB(200, 210, 255) // title text
	colStatus = style.RGB(100, 200, 130) // status text
	colHint   = style.RGB(80, 85, 110)   // hint text
)

// ── main ──────────────────────────────────────────────────────────────────────

func main() {
	defer demoutil.SetupLogging()()

	var b backend.Backend
	if os.Getenv("USE_MOCK_BACKEND") == "1" {
		b = mock.New(80, 24)
	} else {
		var err error
		b, err = uv.New()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return
		}
	}

	eng := engine.New(b, engine.Options{})
	// ── textarea ─────────────────────────────────────────────────────────────
	txa := element.NewTextArea(eng.Document(), "").WithPlaceholder("Type your message here...")
	txa.Style(
		style.S().
			Width(style.Cells(50)).
			Height(style.Cells(10)).
			Padding(0, 1).
			Border(style.SingleBorder().Color(colBorder)).
			Background(colCard).
			Foreground(style.RGB(220, 225, 255)),
	)

	// ── status bar ───────────────────────────────────────────────────────────
	statusText := element.Text("Pos: (0, 0)")

	updateStatus := func() {
		state := txa.CaretPosition()
		statusText.SetData(fmt.Sprintf("Pos: (%d, %d)", state.X, state.Y))
		eng.RequestFrame()
	}

	txa.AddEventListener(event.EventKeyDown, func(e event.Event) {
		updateStatus()
	})

	// ── UI tree ──────────────────────────────────────────────────────────────
	root := element.Box(
		element.Box(
			// Title
			element.Box("  Kite Text Editor  ").Style(
				style.S().
					Margin(0, 0, 1, 0).
					Foreground(colTitle).
					Bold(true),
			),

			// Editor
			txa,

			// Status Bar
			element.Box(
				element.Span("Status: ").Style(style.S().Foreground(colHint)),
				element.Span(statusText).Style(
					style.S().
						Foreground(colStatus).
						Bold(true),
				),
			).Style(statusRowStyle),

			// Help Hints
			demoutil.ExitBar(
				demoutil.H("Arrows", "navigate"),
				demoutil.H("Enter", "newline"),
				demoutil.H("Ctrl+C", "quit"),
			),
		).Style(
			style.S().
				Display(style.DisplayFlex).
				FlexDirection(style.FlexColumn).
				AlignItems(style.AlignStart).
				Padding(1, 2).
				Background(colBG),
		),
	)

	// ── engine run ───────────────────────────────────────────────────────────
	eng.Mount(root)
	updateStatus() // Initial status

	root.AddEventListener(event.EventKeyDown, func(e event.Event) {
		ke := e.(*event.KeyEvent)

		if ke.MatchString("ctrl+p") {
			_ = eng.Dump("kite-dump.json")
			b.DumpState()
		}
	})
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
