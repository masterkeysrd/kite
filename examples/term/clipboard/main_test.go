package main

import (
	"maps"
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/termtest"
)

// newClipboardEvent returns an untrusted bubbling event carrying text.
func newClipboardEvent(typ event.EventType, text string) *event.ClipboardEvent {
	ev := event.NewClipboardEvent(typ, event.ClipboardEventInit{Bubbles: true})
	ev.ClipboardData().SetData("text/plain", text)

	return ev
}

func TestClipboardListenersFollowApp(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 80, Height: 24})
	defer env.Close()

	root := App()
	shell := element.Box(root)
	env.Mount(shell)
	status := env.GetByText(t, readyStatus)

	copyEvent := newClipboardEvent(event.EventCopy, "hello")
	shell.DispatchEvent(copyEvent)
	domtest.Expect(t, status).ToHaveExactTextContent(`Copied: "hello" [text/plain]`)

	pasteEvent := newClipboardEvent(event.EventPaste, "world")
	shell.DispatchEvent(pasteEvent)
	domtest.Expect(t, status).ToHaveExactTextContent(`Pasted Text: "world"`)

	shell.RemoveChild(root)
	shell.DispatchEvent(copyEvent)
	domtest.Expect(t, status).ToHaveExactTextContent(`Pasted Text: "world"`)
	shell.DispatchEvent(newClipboardEvent(event.EventPaste, "detached"))
	domtest.Expect(t, status).ToHaveExactTextContent(`Pasted Text: "world"`)

	shell.AppendChild(root)
	shell.DispatchEvent(newClipboardEvent(event.EventPaste, "detached"))
	domtest.Expect(t, status).ToHaveExactTextContent(`Pasted Text: "detached"`)
}

func TestClipboardCopyAndCutShowClipboardData(t *testing.T) {
	tests := []struct {
		name  string
		typ   event.EventType
		types map[string]string
		want  string
	}{
		{
			name:  "copy lists every format",
			typ:   event.EventCopy,
			types: map[string]string{"text/plain": "hello"},
			want:  `Copied: "hello" [text/plain]`,
		},
		{
			name:  "cut reports its own verb",
			typ:   event.EventCut,
			types: map[string]string{"text/plain": "gone"},
			want:  `Cut: "gone" [text/plain]`,
		},
		{
			name:  "custom formats are named by MIME type",
			typ:   event.EventCopy,
			types: map[string]string{"text/plain": "doc", "web application/json": "{}"},
			want:  `Copied: "doc" [text/plain, application/json (custom)]`,
		},
		{
			name: "nothing selected",
			typ:  event.EventCut,
			want: "Cut failed: nothing selected",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			env := termtest.New(t, termtest.Config{Width: 80, Height: 24})
			defer env.Close()

			shell := element.Box(App())
			env.Mount(shell)
			status := env.GetByText(t, readyStatus)

			ev := event.NewClipboardEvent(tc.typ, event.ClipboardEventInit{Bubbles: true})
			for _, typ := range slices.Sorted(maps.Keys(tc.types)) {
				ev.ClipboardData().SetData(typ, tc.types[typ])
			}

			shell.DispatchEvent(ev)
			domtest.Expect(t, status).ToHaveExactTextContent(tc.want)
		})
	}
}

func TestClipboardChangeStatusDeduplicatesChangeID(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 80, Height: 24})
	defer env.Close()

	shell := element.Box(App())
	env.Mount(shell)
	change := env.GetByText(t, noChangeStatus)

	board := term.TerminalFrom(shell.OwnerDocument()).Clipboard()
	first := [16]byte{0xde, 0xad, 0xbe, 0xef}
	second := [16]byte{0xca, 0xfe, 0xba, 0xbe}

	steps := []struct {
		name  string
		types []string
		id    [16]byte
		want  string
	}{
		{
			name:  "first change",
			types: []string{"text/plain", "text/html"},
			id:    first,
			want:  "#1 deadbeef… [text/plain, text/html]",
		},
		{
			name:  "repeat delivery is ignored",
			types: []string{"text/plain", "text/html"},
			id:    first,
			want:  "#1 deadbeef… [text/plain, text/html]",
		},
		{
			name:  "new change ID updates the line",
			types: []string{"web application/json"},
			id:    second,
			want:  "#2 cafebabe… [application/json (custom)]",
		},
	}

	for _, step := range steps {
		board.DispatchEvent(event.NewClipboardChangeEvent(event.ClipboardChangeEventInit{
			Types:    step.types,
			ChangeID: step.id,
		}))
		env.Flush()

		domtest.Expect(t, change).ToHaveExactTextContent(step.want)
	}
}

func TestSupportSummary(t *testing.T) {
	want := `text/html → "text/html", image/png → "image/png", ` +
		`application/json → "web application/json"`

	if got := supportSummary(); got != want {
		t.Errorf("supportSummary() = %q, want %q", got, want)
	}
}
