package desktop_test

import (
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/desktop/desktoptest"
	"github.com/masterkeysrd/kite/desktop/element"
	internalDOM "github.com/masterkeysrd/kite/internal/dom"
)

func TestTextInputEditing(t *testing.T) {
	env := desktoptest.New(t, 300, 150)
	input := element.TextInput("").Placeholder("Hint").Password(true)
	env.Mount(input)
	if input.FirstChild() != nil {
		t.Fatal("public traversal exposed UA content")
	}
	content := func() string {
		for child := range internalDOM.LayoutChildren(input) {
			return child.TextContent()
		}
		return ""
	}
	if got := content(); got != "Hint" {
		t.Fatalf("placeholder = %q", got)
	}
	input.Focus()
	env.Play("aé", "<Shift+Left>")
	start, end := input.SelectionRange()
	if start == end || content() != "••" {
		t.Errorf("selection = (%d,%d), display = %q", start, end, content())
	}
	env.Play("b")
	desktoptest.Expect(t, input).ToHaveValue("ab")
}

func TestButtonActivation(t *testing.T) {
	for _, tc := range []struct {
		name     string
		disabled bool
		want     int
	}{
		{"enabled", false, 3},
		{"disabled", true, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := desktoptest.New(t, 200, 100)
			clicks := 0
			button := element.Button("Press").
				Disabled(tc.disabled).
				OnClick(func(*event.MouseEvent) {
					clicks++
				})
			env.Mount(button)
			env.Click(2, 2)
			env.Play("<Enter>", " ")
			if clicks != tc.want {
				t.Errorf("clicks = %d, want %d", clicks, tc.want)
			}
		})
	}
}
