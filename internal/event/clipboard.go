package event

import (
	"unicode"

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

// ClipboardActionForTerminalKey maps a terminal clipboard shortcut to the
// action it requests. Terminals accept the Ctrl forms and Cmd where the
// terminal reports it, and also Ctrl+Shift+C, +X and +V, the convention of
// terminal emulators. Hosts apply the same unprevented, non-composing keydown
// rule as for [ClipboardActionForKey].
func ClipboardActionForTerminalKey(k key.Key) (event.EventType, bool) {
	if action, ok := ClipboardActionForKey(k, false); ok {
		return action, true
	}

	k.Code = unicode.ToLower(k.Code)

	for _, modifier := range []string{"ctrl+shift", "cmd"} {
		if action, ok := primaryClipboardAction(k, modifier); ok {
			return action, true
		}
	}

	return "", false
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
