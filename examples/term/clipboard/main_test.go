package main

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/core/event"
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
	status := env.GetByText(t, "Ready. Try selecting text and pressing Ctrl+C.")

	copyEvent := newClipboardEvent(event.EventCopy, "hello")
	shell.DispatchEvent(copyEvent)
	domtest.Expect(t, status).ToHaveExactTextContent(`Copied: "hello"`)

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
