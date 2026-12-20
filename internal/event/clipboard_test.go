package event_test

import (
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/key"
	internal "github.com/masterkeysrd/kite/internal/event"
)

func ctrlKey(code rune) key.Key  { return key.Key{Code: code, Mod: key.ModCtrl} }
func cmdKey(code rune) key.Key   { return key.Key{Code: code, Mod: key.ModSuper} }
func altKey(code rune) key.Key   { return key.Key{Code: code, Mod: key.ModAlt} }
func shiftKey(code rune) key.Key { return key.Key{Code: code, Mod: key.ModShift} }

func ctrlShiftKey(code rune) key.Key {
	return key.Key{Code: code, Mod: key.ModCtrl | key.ModShift}
}

func TestClipboardActionForTerminalKey(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name string
		key  key.Key
		want event.EventType
	}{
		{name: "ctrl+c", key: ctrlKey('c'), want: event.EventCopy},
		{name: "ctrl+x", key: ctrlKey('x'), want: event.EventCut},
		{name: "ctrl+v", key: ctrlKey('v'), want: event.EventPaste},
		{name: "ctrl+shift+c", key: ctrlShiftKey('c'), want: event.EventCopy},
		{name: "ctrl+shift+x", key: ctrlShiftKey('x'), want: event.EventCut},
		{name: "ctrl+shift+v", key: ctrlShiftKey('v'), want: event.EventPaste},
		{name: "ctrl+shift+C uppercase", key: ctrlShiftKey('C'), want: event.EventCopy},
		{name: "cmd+c", key: cmdKey('c'), want: event.EventCopy},
		{name: "cmd+x", key: cmdKey('x'), want: event.EventCut},
		{name: "cmd+v", key: cmdKey('v'), want: event.EventPaste},
		{name: "ctrl+insert", key: ctrlKey(key.KeyInsert), want: event.EventCopy},
		{name: "shift+delete", key: shiftKey(key.KeyDelete), want: event.EventCut},
		{name: "shift+insert", key: shiftKey(key.KeyInsert), want: event.EventPaste},
		{name: "alt+c", key: altKey('c')},
		{name: "shift+c", key: shiftKey('c')},
		{name: "plain c", key: key.Key{Code: 'c'}},
		{name: "ctrl+alt+c", key: key.Key{Code: 'c', Mod: key.ModCtrl | key.ModAlt}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, ok := internal.ClipboardActionForTerminalKey(tc.key)
			if got != tc.want || ok != (tc.want != "") {
				t.Errorf("ClipboardActionForTerminalKey() = %q, %v; want %q", got, ok, tc.want)
			}
		})
	}
}

func TestClipboardActionForKey(t *testing.T) {
	t.Parallel()

	const (
		copyAction  = event.EventCopy
		cutAction   = event.EventCut
		pasteAction = event.EventPaste
	)

	for _, tc := range []struct {
		name        string
		key         key.Key
		primaryMeta bool
		want        event.EventType
	}{
		{name: "cmd+c with primary meta", key: cmdKey('c'), primaryMeta: true, want: copyAction},
		{name: "cmd+x with primary meta", key: cmdKey('x'), primaryMeta: true, want: cutAction},
		{name: "cmd+v with primary meta", key: cmdKey('v'), primaryMeta: true, want: pasteAction},
		{name: "ctrl+c with primary meta", key: ctrlKey('c'), primaryMeta: true},
		{name: "ctrl+c", key: ctrlKey('c'), want: copyAction},
		{name: "ctrl+x", key: ctrlKey('x'), want: cutAction},
		{name: "ctrl+v", key: ctrlKey('v'), want: pasteAction},
		{name: "ctrl+insert", key: ctrlKey(key.KeyInsert), want: copyAction},
		{name: "shift+delete", key: shiftKey(key.KeyDelete), want: cutAction},
		{name: "shift+insert", key: shiftKey(key.KeyInsert), want: pasteAction},
		{name: "ctrl+insert with primary meta", key: ctrlKey(key.KeyInsert), primaryMeta: true},
		{name: "cmd+c without primary meta", key: cmdKey('c')},
		{name: "alt+c", key: altKey('c')},
		{name: "alt+x", key: altKey('x')},
		{name: "alt+v", key: altKey('v')},
		{name: "plain c", key: key.Key{Code: 'c'}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, ok := internal.ClipboardActionForKey(tc.key, tc.primaryMeta)
			if got != tc.want || ok != (tc.want != "") {
				t.Errorf("ClipboardActionForKey() = %q, %v; want %q", got, ok, tc.want)
			}
		})
	}
}
