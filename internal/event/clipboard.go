package event

import (
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/key"
)

// ClipboardActionForKey maps a platform clipboard shortcut to the action it
// requests. primaryMeta selects the macOS convention, where Cmd is the
// primary modifier; otherwise Ctrl is, and the Insert and Delete forms apply.
// Hosts call it for an unprevented, non-composing keydown, then run the action
// before the matching keyup.
func ClipboardActionForKey(k key.Key, primaryMeta bool) (event.EventType, bool) {
	switch {
	case primaryMeta:
		return primaryClipboardAction(k, "cmd")
	case k.MatchString("ctrl+insert"):
		return event.EventCopy, true
	case k.MatchString("shift+delete"):
		return event.EventCut, true
	case k.MatchString("shift+insert"):
		return event.EventPaste, true
	}

	return primaryClipboardAction(k, "ctrl")
}

// primaryClipboardAction maps modifier+c, +x and +v to copy, cut and paste.
func primaryClipboardAction(k key.Key, modifier string) (event.EventType, bool) {
	switch {
	case k.MatchString(modifier + "+c"):
		return event.EventCopy, true
	case k.MatchString(modifier + "+x"):
		return event.EventCut, true
	case k.MatchString(modifier + "+v"):
		return event.EventPaste, true
	}

	return "", false
}
