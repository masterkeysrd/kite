package main

import (
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/ports/tui/element"
	"github.com/masterkeysrd/kite/ports/tui/tuitest"
)

func TestClipboardListenersFollowApp(t *testing.T) {
	env := tuitest.New(t, 80, 24)
	defer env.Close()

	root := App()
	shell := element.Box(root)
	env.Mount(shell)
	status := env.GetByText(t, "Ready. Try selecting text and pressing Ctrl+C.")

	copyEvent := event.NewClipboardEvent(event.EventCopy, event.ClipboardCopy)
	copyEvent.SetText("hello")
	shell.DispatchEvent(copyEvent)
	tuitest.Expect(t, status).ToHaveTextContent(`Copied: "hello"`)

	pasteEvent := event.NewClipboardEvent(event.EventPaste, event.ClipboardPaste)
	pasteEvent.SetText("world")
	shell.DispatchEvent(pasteEvent)
	tuitest.Expect(t, status).ToHaveTextContent(`Pasted Text: "world"`)

	shell.RemoveChild(root)
	shell.DispatchEvent(copyEvent)
	tuitest.Expect(t, status).ToHaveTextContent(`Pasted Text: "world"`)
	pasteEvent.SetText("detached")
	shell.DispatchEvent(pasteEvent)
	tuitest.Expect(t, status).ToHaveTextContent(`Pasted Text: "world"`)

	shell.AppendChild(root)
	shell.DispatchEvent(pasteEvent)
	tuitest.Expect(t, status).ToHaveTextContent(`Pasted Text: "detached"`)
}
