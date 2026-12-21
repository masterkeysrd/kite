package regressions

import (
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/termtest"
)

// TestDialogInteraction ensures that the dialog correctly handles focus and
// closing events (Enter/Esc).
func TestDialogInteraction(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 80, Height: 24})

	var activeDialog *element.DialogElement

	// Setup a simple app that opens a dialog on 'd'
	env.App.Document().AddEventListener(event.EventKeyDown, func(e event.Event) {
		ke := e.(*event.KeyEvent)

		if activeDialog != nil {
			if ke.MatchString("enter") || ke.MatchString("escape") {
				env.App.Document().RemoveChild(activeDialog)
				activeDialog = nil
				e.StopPropagation()
				return
			}
		}

		if ke.MatchString("d") && activeDialog == nil {
			activeDialog = element.Dialog(element.Box("Modal Content")).ZIndex(100)
			env.App.Document().AppendChild(activeDialog)
			if err := activeDialog.ShowModal(); err != nil {
				t.Errorf("ShowModal = %v", err)
			}
		}
	})

	env.Flush()

	// 1. Initially, no dialog
	if activeDialog != nil {
		t.Fatal("expected no active dialog initially")
	}

	// 2. Press 'd' to open
	env.SendKey(key.Key{Code: 'd'})
	env.Flush()

	if activeDialog == nil {
		t.Fatal("expected dialog to be open after pressing 'd'")
	}

	// 3. Verify dialog is focused (because we added IsFocusable and Autofocus)
	focused := env.App.Document().ActiveElement()
	if focused != activeDialog {
		t.Errorf("expected dialog to be focused, got %T", focused)
	}

	// 4. Press 'Enter' to close
	env.SendKey(key.Key{Code: 13}) // Enter
	env.Flush()

	if activeDialog != nil {
		t.Fatal("expected dialog to be closed after pressing 'Enter'")
	}

	// 5. Open again and press 'Esc' to close
	env.SendKey(key.Key{Code: 'd'})
	env.Flush()
	if activeDialog == nil {
		t.Fatal("expected dialog to be open again")
	}

	env.SendKey(key.Key{Code: 27}) // Escape
	env.Flush()

	if activeDialog != nil {
		t.Fatal("expected dialog to be closed after pressing 'Esc'")
	}
}
