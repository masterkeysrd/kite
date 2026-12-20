// Package regressions – focus-wiring regression tests for click and first-key focus.
package regressions

import (
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/term/termtest"
)

func newAppWithTwoInputs(t *testing.T) (
	*termtest.Environment,
	*element.InputElement,
	*element.InputElement,
) {
	t.Helper()
	env := termtest.New(t, termtest.Config{})
	username := element.NewInput(env.Document(), "")
	password := element.NewInput(env.Document(), "")
	env.Mount(element.Box(username, password))
	env.Flush()

	return env, username, password
}

func TestRegression_MousedownFocusesInput(t *testing.T) {
	env, username, password := newAppWithTwoInputs(t)
	user := env.User()
	username.Blur()
	user.Click(username)
	if env.ActiveElement() != username {
		t.Fatalf("after click: focused = %v, want username", env.ActiveElement())
	}
	user.Keyboard("u")
	if username.Value() != "u" || password.Value() != "" {
		t.Errorf("after u: username = %q, password = %q", username.Value(), password.Value())
	}

	user.Click(password)
	if env.ActiveElement() != password {
		t.Fatalf("after click: focused = %v, want password", env.ActiveElement())
	}
	user.Keyboard("p")
	if password.Value() != "p" || username.Value() != "u" {
		t.Errorf("after p: username = %q, password = %q", username.Value(), password.Value())
	}
}

func TestRegression_FocusReasonIsPointerAfterMousedown(t *testing.T) {
	env := termtest.New(t, termtest.Config{})
	ring := style.S().Border(style.SingleBorder())
	button := element.Button("Save").Style(style.S().Border(false).FocusVisible(ring))
	env.Mount(button)
	env.Flush()
	user := env.User()
	user.Click(button)
	if !env.HasFocus(button) || strings.Contains(env.DumpText(), "┌") {
		t.Fatalf("pointer focus should have no ring:\n%s", env.DumpText())
	}
	user.Tab()
	if !env.HasFocus(button) || !strings.Contains(env.DumpText(), "┌") {
		t.Fatalf("keyboard focus should show the ring:\n%s", env.DumpText())
	}
	user.Click(button)
	if !env.HasFocus(button) || strings.Contains(env.DumpText(), "┌") {
		t.Fatalf("click should remove the keyboard ring:\n%s", env.DumpText())
	}
}

func TestRegression_TabSwitchesFocusAfterMousedown(t *testing.T) {
	env, username, password := newAppWithTwoInputs(t)
	user := env.User()
	user.Click(password)
	user.Click(username)
	if env.ActiveElement() != username {
		t.Fatal("click did not focus username")
	}
	user.Tab()
	if env.ActiveElement() != password {
		t.Errorf("after Tab from username: focused = %v, want password", env.ActiveElement())
	}
	user.Keyboard("x")
	if password.Value() != "x" || username.Value() != "" {
		t.Errorf("after Tab+x: username = %q, password = %q", username.Value(), password.Value())
	}
}

func TestRegression_FirstKeyFocusesFirstInput(t *testing.T) {
	env, username, password := newAppWithTwoInputs(t)
	if env.ActiveElement() != username {
		t.Fatalf("first frame: focused = %v, want username", env.ActiveElement())
	}
	username.Blur()
	if body := env.Document().Body(); env.ActiveElement() != body || env.HasFocus(body) {
		t.Fatal("expected no focus before the first key")
	}
	env.User().Keyboard("h")
	if env.ActiveElement() != username || username.Value() != "h" || password.Value() != "" {
		t.Errorf("first key: username = %q, password = %q", username.Value(), password.Value())
	}
}

func TestRegression_FirstKeyFocusesFirst_NotSecond(t *testing.T) {
	env, username, password := newAppWithTwoInputs(t)
	if env.ActiveElement() == password {
		t.Error("auto-focus landed on the second input")
	}
	if env.ActiveElement() != username {
		t.Errorf("auto-focus: got %v, want username", env.ActiveElement())
	}
}

func TestRegression_SecondKeyStillGoesToSameInput(t *testing.T) {
	env, username, password := newAppWithTwoInputs(t)
	if env.ActiveElement() != username {
		t.Fatalf("setup: autofocus did not land on username, got %v", env.ActiveElement())
	}
	env.User().Keyboard("ab")
	if username.Value() != "ab" || password.Value() != "" {
		t.Errorf("two keys: username = %q, password = %q", username.Value(), password.Value())
	}
	if env.ActiveElement() != username {
		t.Errorf("after two keys: focused = %v, want username", env.ActiveElement())
	}
}

func TestRegression_NoFocusable_KeyGoesToDocument(t *testing.T) {
	env := termtest.New(t, termtest.Config{})
	env.Mount(element.Box("hello"))
	env.Flush()
	doc := env.Document()
	var docReceived bool
	doc.AddEventListener(event.EventKeyDown, func(e event.Event) {
		docReceived = e.Target() == doc
	})
	env.User().Keyboard("q")
	if !docReceived {
		t.Error("no-focusable fallback: document did not receive key as target")
	}
}
