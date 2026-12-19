package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/examples/term/demoutil"
	"github.com/masterkeysrd/kite/platform/clipboard"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/backend/uv"
	el "github.com/masterkeysrd/kite/term/element"
	st "github.com/masterkeysrd/kite/term/style"
)

// AppStyle holds the styles of the clipboard showcase.
type AppStyle struct {
	Root            st.Style
	SourceBox       st.Style
	Input           st.Style
	Title           st.Style
	Label           st.Style
	LabelWithMargin st.Style
	Spacer          st.Style
	StatusLabel     st.Style
	StatusValue     st.Style
	StatusContainer st.Style
}

var appStyle = AppStyle{
	Root: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		AlignItems(st.AlignStretch).
		Width(st.Pct(100)).
		Height(st.Pct(100)).
		Padding(1, 2).
		Background(st.RGB(15, 15, 20)),

	SourceBox: st.S().
		Width(st.Pct(100)).
		Height(st.Cells(8)).
		Margin(0, 0, 1, 0).
		Padding(1, 2).
		Border(st.SingleBorder().
			Color(st.RGB(100, 100, 255))).
		Background(st.RGB(30, 30, 40)),

	Input: st.S().
		Display(st.DisplayBlock).
		Width(st.Auto).
		Padding(0, 1).
		Border(st.SingleBorder().
			Color(st.RGB(100, 200, 100))).
		Background(st.RGB(20, 20, 25)),

	Title: st.S().
		Margin(0, 0, 1, 0).
		Bold(true).
		TextAlign(st.TextAlignCenter),

	Label: st.S().
		Bold(true),

	LabelWithMargin: st.S().
		Margin(1, 0, 0, 0).
		Bold(true),

	Spacer: st.S().
		Flex(1),

	StatusLabel: st.S().
		Foreground(st.RGB(150, 150, 150)),

	StatusValue: st.S().
		Foreground(st.RGB(255, 200, 0)).
		Bold(true),

	StatusContainer: st.S().
		Padding(1).
		Border(st.SingleBorder().
			Top(true)).
		Background(st.RGB(25, 25, 30)),
}

// App builds the clipboard showcase.
func App() dom.Element {
	s := appStyle
	var status *el.SpanElement

	root := el.Box(s.Root,
		el.Box(s.Title, "📋 Clipboard Integration Showcase"),
		el.Box(s.Label, "Source Text (Selectable):"),
		el.Box(s.SourceBox,
			"Kite System Clipboard Demo\n\n"+
				"This text is in a standard Box element. "+
				"You can click and drag to select parts of this text, "+
				"then press Ctrl+C to copy it to your system clipboard.",
		),
		el.Box(s.LabelWithMargin, "Paste Target (Input):"),
		el.Input("").Style(s.Input),
		el.Box(s.Spacer),
		el.Box(s.StatusContainer,
			el.Span(s.StatusLabel, "Status: "),
			el.Span(s.StatusValue, "Ready. Try selecting text and pressing Ctrl+C.").
				Ref(&status),
		),
	)

	var copySub, pasteSub event.Subscription
	root.OnConnect(func() {
		doc := root.OwnerDocument()
		copySub = doc.AddEventListener(event.EventCopy, func(e event.Event) {
			text := e.(*event.ClipboardEvent).Text()
			if text == "" && !e.DefaultPrevented() {
				text = doc.Selection().String()
			}
			if text == "" {
				status.SetText("Copy failed: nothing selected")
				return
			}
			status.SetTextf("Copied: %q", truncate(text, 30))
		})
		pasteSub = doc.AddEventListener(event.EventPaste, func(e event.Event) {
			handlePaste(e.(*event.ClipboardEvent), status)
		})
	})
	root.OnDisconnect(func() {
		copySub.Cancel()
		pasteSub.Cancel()
	})

	return root
}

func handlePaste(e *event.ClipboardEvent, status *el.SpanElement) {
	for _, mime := range e.Formats() {
		if !strings.HasPrefix(mime, "image/") {
			continue
		}
		e.PreventDefault()
		e.Read(mime).Then(func(data []byte) {
			status.SetTextf("IMAGE DATA RECEIVED (%s): %d bytes", mime, len(data))
		}, func(err error) {
			status.SetTextf("Image read failed: %v", err)
		})

		return
	}
	status.SetText(pasteStatus(e.Text()))
}

func pasteStatus(text string) string {
	lower := strings.ToLower(text)
	for _, ext := range []string{".png", ".jpg", ".jpeg", ".gif"} {
		if strings.HasSuffix(lower, ext) {
			return fmt.Sprintf("IMAGE PATH DETECTED: %q", truncate(text, 50))
		}
	}
	return fmt.Sprintf("Pasted Text: %q", truncate(text, 50))
}

func truncate(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[:n-3]) + "..."
}

func main() {
	defer demoutil.SetupLogging()()

	b, err := uv.New()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}

	eng := term.New(b, term.WithClipboard(clipboard.New()))
	eng.Mount(demoutil.WithExitBar(App(),
		demoutil.H("Ctrl+C", "copy"),
		demoutil.H("Ctrl+V", "paste"),
		demoutil.H("q", "quit"),
	))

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
