package main

import (
	"context"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	coreclip "github.com/masterkeysrd/kite/core/clipboard"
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
	StatusLine      st.Style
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

	StatusLine: st.S().
		Display(st.DisplayBlock),
}

const (
	readyStatus    = "Ready. Try selecting text and pressing Ctrl+C."
	noChangeStatus = "Waiting for a clipboardchange event."

	// changeIDPreviewBytes is how many leading bytes of a change ID the
	// status line shows.
	changeIDPreviewBytes = 4
)

// App builds the clipboard showcase.
func App() dom.Element {
	s := appStyle

	var status, change *el.SpanElement

	root := el.Box(s.Root,
		el.Box(s.Title, "📋 Clipboard Integration Showcase"),
		el.Box(s.Label, "Source Text (Selectable):"),
		el.Box(s.SourceBox,
			"Kite System Clipboard Demo\n\n"+
				"This text is in a standard Box element. "+
				"You can click and drag to select parts of this text, "+
				"then press Ctrl+C to copy it or Ctrl+X to cut it.",
		),
		el.Box(s.LabelWithMargin, "Paste Target (Input):"),
		el.Input("").Style(s.Input),
		el.Box(s.Spacer),
		el.Box(s.StatusContainer,
			el.Box(s.StatusLine,
				el.Span(s.StatusLabel, "Status: "),
				el.Span(s.StatusValue, readyStatus).Ref(&status),
			),
			el.Box(s.StatusLine,
				el.Span(s.StatusLabel, "Change: "),
				el.Span(s.StatusValue, noChangeStatus).Ref(&change),
			),
			el.Box(s.StatusLine,
				el.Span(s.StatusLabel, "Supports: "),
				el.Span(s.StatusValue, supportSummary()),
			),
		),
	)

	var subs []event.Subscription
	root.OnConnect(func() {
		doc := root.OwnerDocument()
		subs = append(subs,
			doc.AddEventListener(event.EventCopy, func(e event.Event) {
				handleCopy(doc, e.(*event.ClipboardEvent), "Copied", status)
			}),
			doc.AddEventListener(event.EventCut, func(e event.Event) {
				handleCopy(doc, e.(*event.ClipboardEvent), "Cut", status)
			}),
			doc.AddEventListener(event.EventPaste, func(e event.Event) {
				handlePaste(e.(*event.ClipboardEvent), status)
			}),
		)

		if board := hostClipboard(doc); board != nil {
			var last changeState
			subs = append(subs,
				board.AddEventListener(event.EventClipboardChange, func(e event.Event) {
					if text, fresh := last.next(e.(*event.ClipboardChangeEvent)); fresh {
						change.SetText(text)
					}
				}),
			)
		}
	})
	root.OnDisconnect(func() {
		for _, sub := range subs {
			sub.Cancel()
		}

		subs = nil
	})

	return root
}

// hostClipboard returns the W3C clipboard of the terminal that shows doc.
func hostClipboard(doc dom.Document) term.Clipboard {
	host := term.TerminalFrom(doc)
	if host == nil {
		return nil
	}

	return host.Clipboard()
}

// handleCopy reports a copy or cut and the formats its ClipboardData carries.
func handleCopy(doc dom.Document, e *event.ClipboardEvent, verb string, status *el.SpanElement) {
	data := e.ClipboardData()

	text := data.GetData("text/plain")
	if text == "" {
		text = doc.Selection().String()
	}

	if text == "" {
		status.SetTextf("%s failed: nothing selected", verb)

		return
	}

	status.SetTextf("%s: %q [%s]", verb, truncate(text, 30), formatTypes(data.Types()))
}

func handlePaste(e *event.ClipboardEvent, status *el.SpanElement) {
	data := e.ClipboardData()
	for _, file := range data.Files() {
		if !strings.HasPrefix(file.Type(), "image/") {
			continue
		}

		e.PreventDefault()
		status.SetTextf("IMAGE DATA RECEIVED (%s): %d bytes", file.Type(), file.Size())

		return
	}

	status.SetText(pasteStatus(data.GetData("text/plain")))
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

// supportSummary lists which formats a clipboard item can carry. Types the
// clipboard does not know travel as "web " custom formats.
func supportSummary() string {
	formats := []string{"text/html", "image/png", "application/json"}
	parts := make([]string, 0, len(formats))

	for _, mime := range formats {
		name := mime
		if !coreclip.Supports(name) {
			name = coreclip.CustomType(mime)
		}

		parts = append(parts, fmt.Sprintf("%s → %q", mime, name))
	}

	return strings.Join(parts, ", ")
}

// formatTypes joins types for display, naming "web " custom formats by their
// MIME type.
func formatTypes(types []string) string {
	if len(types) == 0 {
		return "no formats"
	}

	names := make([]string, len(types))
	for i, typ := range types {
		names[i] = typ

		if mime, custom := coreclip.ParseCustomType(typ); custom {
			names[i] = mime + " (custom)"
		}
	}

	return strings.Join(names, ", ")
}

// changeState remembers the last clipboardchange the status line showed.
type changeState struct {
	seen  bool
	id    [16]byte
	count int
}

// next folds e into the state. It reports false for a change ID that was
// already shown, such as a repeat delivery of the same change.
func (c *changeState) next(e *event.ClipboardChangeEvent) (string, bool) {
	id := e.ChangeIDBytes()
	if c.seen && c.id == id {
		return "", false
	}

	c.seen = true
	c.id = id
	c.count++

	text := fmt.Sprintf(
		"#%d %s… [%s]",
		c.count, hex.EncodeToString(id[:changeIDPreviewBytes]), formatTypes(e.Types()),
	)

	return text, true
}

func truncate(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[:n-3]) + "..."
}

func main() {
	strictClipboard := flag.Bool(
		"strict-clipboard", false,
		"enforce the W3C clipboard policy: focus, 5s user activation and HTML sanitizing",
	)
	flag.Parse()

	defer demoutil.SetupLogging()()

	b, err := uv.New()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}

	eng := term.New(
		b,
		term.WithClipboard(clipboard.New()),
		term.WithStrictClipboard(*strictClipboard),
	)
	eng.Mount(demoutil.WithExitBar(App(),
		demoutil.H("Ctrl+C", "copy"),
		demoutil.H("Ctrl+X", "cut"),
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
