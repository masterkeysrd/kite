package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/masterkeysrd/kite/backend/uv"
	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/dom"
	"github.com/masterkeysrd/kite/element"
	"github.com/masterkeysrd/kite/engine"
	"github.com/masterkeysrd/kite/event"
	"github.com/masterkeysrd/kite/examples/demoutil"
	"github.com/masterkeysrd/kite/extras/clipboard"
	"github.com/masterkeysrd/kite/style"
)

var (
	sourceBoxStyle = style.S().
			Width(style.Percent(100)).
			Height(style.Cells(8)).
			Margin(0, 0, 1, 0).
			Padding(1, 2).
			Border(style.SingleBorder().Color(style.RGB(100, 100, 255))).
			Background(style.RGB(30, 30, 40))

	inputStyle = style.S().
			Display(style.DisplayBlock).
			Width(style.Auto).
			Padding(0, 1).
			Border(style.SingleBorder().Color(style.RGB(100, 200, 100))).
			Background(style.RGB(20, 20, 25))

	titleStyle = style.S().
			Margin(0, 0, 1, 0).
			Bold(true).
			TextAlign(style.TextAlignCenter)

	labelStyle = style.S().Bold(true)

	labelWithMarginStyle = style.S().
				Margin(1, 0, 0, 0).
				Bold(true)

	spacerStyle      = style.S().Flex(1)
	statusLabelStyle = style.S().Foreground(style.RGB(150, 150, 150))

	statusValueStyle = style.S().
				Foreground(style.RGB(255, 200, 0)).
				Bold(true)

	statusContainerStyle = style.S().
				Padding(1).
				Border(style.SingleBorder().Top(true)).
				Background(style.RGB(25, 25, 30))

	rootStyle = style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			AlignItems(style.AlignStretch).
			Width(style.Percent(100)).
			Height(style.Percent(100)).
			Padding(1, 2).
			Background(style.RGB(15, 15, 20))
)

func main() {
	defer demoutil.SetupLogging()()

	b, err := uv.New()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}

	eng := engine.New(b, engine.Options{
		Clipboard: clipboard.New(),
	})
	eng.Mount(build(eng.Document()))
	ctx, cancel := demoutil.ExitContext(context.Background(), eng, "q")
	defer cancel()

	if _, err := devtools.Install(eng, devtools.Options{}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}

	if err := eng.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		fmt.Fprintln(os.Stderr, err)
	}
}

func build(doc dom.Document) dom.Element {
	// 2. UI Components
	statusText := element.Text("Ready. Try selecting text and pressing Ctrl+C.")

	// A static box with selectable text
	sourceText := element.Box(
		"Kite System Clipboard Demo\n\n" +
			"This text is in a standard Box element. " +
			"You can click and drag to select parts of this text, " +
			"then press Ctrl+C to copy it to your system clipboard.",
	).Style(sourceBoxStyle)

	// An input field to paste into
	pasteInput := element.Input("")
	pasteInput.Style(inputStyle)

	// 3. Layout
	root := element.Box(
		element.Box("📋 Clipboard Integration Showcase").Style(titleStyle),

		element.Box("Source Text (Selectable):").Style(labelStyle),
		sourceText,

		element.Box("Paste Target (Input):").Style(labelWithMarginStyle),
		pasteInput,

		element.Box("").Style(spacerStyle), // Spacer

		element.Box(
			element.Span("Status: ").Style(statusLabelStyle),
			element.Span(statusText).Style(statusValueStyle),
		).Style(statusContainerStyle),

		demoutil.ExitBar(
			demoutil.H("Ctrl+C", "copy"),
			demoutil.H("Ctrl+V", "paste"),
			demoutil.H("q", "quit"),
		),
	).Style(rootStyle)

	// 4. Document-level Event Listeners for feedback
	doc.AddEventListener(event.EventCopy, func(e event.Event) {
		ce := e.(*event.ClipboardEvent)
		text := ce.Text()
		if text != "" {
			statusText.SetData(fmt.Sprintf("Copied: %q", truncate(text, 30)))
		} else {
			statusText.SetData("Copy failed: nothing selected")
		}
		doc.Terminal().Window().RequestFrame()
	})

	doc.AddEventListener(event.EventPaste, func(e event.Event) {
		ce := e.(*event.ClipboardEvent)
		text := ce.Text()

		hasImage := false
		imgType := ""
		for mime := range ce.Items {
			if strings.HasPrefix(mime, "image/") {
				hasImage = true
				imgType = mime
				break
			}
		}

		if hasImage {
			statusText.SetData(fmt.Sprintf("IMAGE DATA RECEIVED (%s): %d bytes", imgType, len(ce.Items[imgType])))
		} else {
			// Check if the text looks like an image path (from drag and drop)
			lower := strings.ToLower(text)
			isImagePath := strings.HasSuffix(lower, ".png") ||
				strings.HasSuffix(lower, ".jpg") ||
				strings.HasSuffix(lower, ".jpeg") ||
				strings.HasSuffix(lower, ".gif")

			if isImagePath {
				statusText.SetData(fmt.Sprintf("IMAGE PATH DETECTED: %q", truncate(text, 50)))
			} else {
				statusText.SetData(fmt.Sprintf("Pasted Text: %q", truncate(text, 50)))
			}
		}
		doc.Terminal().Window().RequestFrame()
	})

	// 5. Run App
	return root
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n-3] + "..."
}
