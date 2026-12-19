package runtime_test

import (
	"testing"

	"github.com/masterkeysrd/kite/internal/term/terminal"
	"github.com/masterkeysrd/kite/term/backend"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/term/termtest"
)

func TestTextControlHardwareCaret(t *testing.T) {
	cases := []struct {
		name    string
		control element.Element
		x, y    int
	}{
		{"empty input", element.Input(""), 0, 0},
		{"input placeholder", element.Input("").WithPlaceholder("hint"), 0, 0},
		{"password glyphs", element.Input("aé🚀").WithPassword(true), 3, 0},
		{"wide mask", element.Input("abc").WithMask('界'), 6, 0},
		{"scrolled input", element.Input("12345678").Style(style.S().Width(style.Cells(5))), 4, 0},
		{"empty textarea", element.TextArea(""), 0, 0},
		{"textarea placeholder", element.TextArea("").WithPlaceholder("hint"), 0, 0},
		{"trailing newline", element.TextArea("a\nb\n"), 0, 2},
		{"wrapped textarea", element.TextArea("abcdef").Style(style.S().Width(style.Cells(4))), 3, 1},
		{"scrolled textarea", element.TextArea("a\nb\nc\nd").Style(style.S().Height(style.Cells(2))), 1, 1},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := termtest.New(t, termtest.Config{Width: 40, Height: 8})
			defer env.Close()

			env.Mount(tc.control)
			env.Flush()

			got := env.Backend.CursorState()
			if !got.Visible {
				t.Fatal("expected focused control to show the cursor")
			}

			if got.X != tc.x || got.Y != tc.y {
				t.Errorf("cursor at (%d,%d), want (%d,%d)", got.X, got.Y, tc.x, tc.y)
			}
		})
	}
}

func TestScrolledPublicSelection(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 30, Height: 5})
	defer env.Close()

	text := element.Text("éabcdef")
	box := element.Box(text).WithTabIndex(0).Style(style.S().
		Width(style.Cells(4)).
		OverflowX(style.OverflowClip).
		WhiteSpace(style.WhiteSpacePre).
		Cursor(style.Cursor{Shape: style.Some(style.CursorUnderline)}))
	env.Mount(box)
	box.Focus()
	env.Flush()

	doc := env.Document()
	r := doc.CreateRange()
	r.SetStart(text, 5)
	r.Collapse(true)
	doc.Selection().RemoveAllRanges()
	doc.Selection().AddRange(r)
	env.Engine.Frame()
	if env.Backend.CursorState().Visible {
		t.Fatal("unscrolled caret should be outside the clip")
	}

	box.ScrollTo(2, 0)
	env.Engine.Frame()
	got := env.Backend.CursorState()
	if !got.Visible {
		t.Fatal("scrolling the caret into view should show it")
	}

	if got.X != 3 || got.Y != 0 {
		t.Fatalf("scrolled caret at (%d,%d), want (3,0)", got.X, got.Y)
	}

	if got.Shape != backend.CursorUnderline {
		t.Fatalf("cursor did not use the focused element's underline style: %v", got.Shape)
	}
}

func TestCursorPrecedence(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 40, Height: 8})
	defer env.Close()

	input := element.Input("abc")
	env.Mount(input)
	env.Flush()

	check := func(x, y int, shape backend.CursorShape) {
		t.Helper()
		got := env.Backend.CursorState()
		if !got.Visible {
			t.Fatal("expected visible cursor")
		}
		if got.X != x || got.Y != y {
			t.Fatalf("cursor at (%d,%d), want (%d,%d)", got.X, got.Y, x, y)
		}
		if got.Shape != shape {
			t.Fatalf("cursor shape %v, want %v", got.Shape, shape)
		}
	}

	check(3, 0, backend.CursorBar)
	cursor := terminal.FromDocument(env.Document()).Cursor()
	terminal.FromDocument(env.Document()).Scheduler().QueueMicrotask(func() {
		cursor.SetPosition(15, 2)
		cursor.SetShape(style.CursorUnderline)
	})
	env.Engine.Frame()
	check(15, 2, backend.CursorUnderline)

	env.Engine.Frame()
	check(3, 0, backend.CursorBar)

	cursor.Hide()
	env.Engine.Frame()
	if env.Backend.CursorState().Visible {
		t.Fatal("Hide did not override the focused input")
	}

	env.Engine.Frame()
	check(3, 0, backend.CursorBar)

	input.SetSelectionRange(0, 2)
	env.Engine.Frame()
	if env.Backend.CursorState().Visible {
		t.Fatal("range selection should hide the cursor")
	}

	input.SetSelectionRange(1, 1)
	input.Blur()
	env.Engine.Frame()
	if env.Backend.CursorState().Visible {
		t.Fatal("unfocused selection should hide the cursor")
	}
}
