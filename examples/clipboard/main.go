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
	"github.com/masterkeysrd/kite/examples/demoutil"
	"github.com/masterkeysrd/kite/ports/tui"
	"github.com/masterkeysrd/kite/ports/tui/backend/uv"
	el "github.com/masterkeysrd/kite/ports/tui/element"
	st "github.com/masterkeysrd/kite/ports/tui/style"
	"github.com/masterkeysrd/kite/x/clipboard"
)

type Styles struct {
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

var styles = Styles{
	Root: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		AlignItems(st.AlignStretch).
		Width(st.Percent(100)).
		Height(st.Percent(100)).
		Padding(1, 2).
		Background(st.RGB(15, 15, 20)),

	SourceBox: st.S().
		Width(st.Percent(100)).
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

func App() dom.Element {
	var (
		status *el.SpanElement
	)

	root := el.Box(styles.Root,
		el.Box(styles.Title, "📋 Clipboard Integration Showcase"),
		el.Box(styles.Label, "Source Text (Selectable):"),
		el.Box(styles.SourceBox,
			"Kite System Clipboard Demo\n\n"+
				"This text is in a standard Box element. "+
				"You can click and drag to select parts of this text, "+
				"then press Ctrl+C to copy it to your system clipboard.",
		),
		el.Box(styles.LabelWithMargin, "Paste Target (Input):"),
		el.Input("").Style(styles.Input),
		el.Box(styles.Spacer),
		el.Box(styles.StatusContainer,
			el.Span(styles.StatusLabel, "Status: "),
			el.Span(styles.StatusValue, "Ready. Try selecting text and pressing Ctrl+C.").Ref(&status),
		),
	)

	var copySub, pasteSub event.Subscription
	root.OnConnect(func() {
		doc := root.OwnerDocument()
		copySub = doc.AddEventListener(event.EventCopy, func(e event.Event) {
			text := e.(*event.ClipboardEvent).Text()
			if text == "" {
				status.SetText("Copy failed: nothing selected")
				return
			}
			status.SetTextf("Copied: %q", truncate(text, 30))
		})
		pasteSub = doc.AddEventListener(event.EventPaste, func(e event.Event) {
			status.SetText(pasteStatus(e.(*event.ClipboardEvent)))
		})
	})
	root.OnDisconnect(func() {
		copySub.Cancel()
		pasteSub.Cancel()
	})

	return root
}

func pasteStatus(e *event.ClipboardEvent) string {
	for mime, data := range e.Items {
		if strings.HasPrefix(mime, "image/") {
			return fmt.Sprintf("IMAGE DATA RECEIVED (%s): %d bytes", mime, len(data))
		}
	}

	text := e.Text()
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

	eng := tui.New(b, tui.WithClipboard(clipboard.New()))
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
