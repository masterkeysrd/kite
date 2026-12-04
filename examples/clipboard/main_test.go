package main

import (
	"testing"

	"github.com/masterkeysrd/kite/element"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/testenv"
)

func TestClipboardListenersFollowApp(t *testing.T) {
	env := testenv.New(t, 80, 24)
	defer env.Close()

	root := App()
	shell := element.Box(root)
	env.Mount(shell)
	status := env.GetByText(t, "Ready. Try selecting text and pressing Ctrl+C.")

	copyEvent := event.NewClipboardEvent(event.EventCopy, event.ClipboardCopy)
	copyEvent.SetText("hello")
	shell.DispatchEvent(copyEvent)
	testenv.Expect(t, status).ToHaveTextContent(`Copied: "hello"`)

	pasteEvent := event.NewClipboardEvent(event.EventPaste, event.ClipboardPaste)
	pasteEvent.SetText("world")
	shell.DispatchEvent(pasteEvent)
	testenv.Expect(t, status).ToHaveTextContent(`Pasted Text: "world"`)

	shell.RemoveChild(root)
	shell.DispatchEvent(copyEvent)
	testenv.Expect(t, status).ToHaveTextContent(`Pasted Text: "world"`)
	pasteEvent.SetText("detached")
	shell.DispatchEvent(pasteEvent)
	testenv.Expect(t, status).ToHaveTextContent(`Pasted Text: "world"`)

	shell.AppendChild(root)
	shell.DispatchEvent(pasteEvent)
	testenv.Expect(t, status).ToHaveTextContent(`Pasted Text: "detached"`)
}
