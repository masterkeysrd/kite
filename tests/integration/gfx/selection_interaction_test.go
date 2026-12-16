package gfx_test

import (
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/offscreen"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/style"
)

// Regression tests for GFX text selection — covers click caret placement
// in text inputs, drag selection over static text, highlight painting, and
// highlight tracking of scroll offsets.

const highlightAlpha = 110.0 / 255.0

func highlightQuads(quads []backend.Rect) []backend.Rect {
	var out []backend.Rect
	for _, q := range quads {
		if q.Background.A > highlightAlpha-0.01 && q.Background.A < highlightAlpha+0.01 &&
			q.Background.B > q.Background.R {
			out = append(out, q)
		}
	}
	return out
}

func drag(env *gfxtest.Environment, x, y, x2, y2 float32) {
	env.Window.SendMouse(x, y, event.ButtonLeft, false, false)
	env.Flush()
	env.Window.SendMouse(x2, y2, event.ButtonLeft, false, true)
	env.Flush()
	env.Window.SendMouse(x2, y2, event.ButtonLeft, true, false)
	env.Flush()
}

func TestGfxDragSelection(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 400, Height: 120},
	})
	env.Window.Body().AppendChild(element.Box(element.Text("Hello World")))
	env.Flush()

	drag(env, 5, 5, 40, 5)

	sel := env.Window.Document().Selection()
	if sel.RangeCount() != 1 {
		t.Fatalf("range count = %d, want 1", sel.RangeCount())
	}
	if got := sel.String(); got != "Hello " {
		t.Errorf("selection = %q, want %q", got, "Hello ")
	}
	if n := len(highlightQuads(env.LastScene().Rects)); n != 1 {
		t.Errorf("highlight quads = %d, want 1", n)
	}
}

func TestGfxDragSelectionReverse(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 400, Height: 120},
	})
	env.Window.Body().AppendChild(element.Box(element.Text("Hello World")))
	env.Flush()

	drag(env, 40, 5, 5, 5)

	sel := env.Window.Document().Selection()
	if sel.RangeCount() != 1 {
		t.Fatalf("range count = %d, want 1", sel.RangeCount())
	}
	if got := sel.String(); got != "Hello " {
		t.Errorf("reverse selection = %q, want %q", got, "Hello ")
	}
}

func TestGfxClickClearsSelection(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 400, Height: 120},
	})
	env.Window.Body().AppendChild(element.Box(element.Text("Hello World")))
	env.Flush()

	drag(env, 5, 5, 40, 5)
	if env.Window.Document().Selection().RangeCount() != 1 {
		t.Fatal("drag produced no selection")
	}
	env.Click(60, 5)
	if got := env.Window.Document().Selection().RangeCount(); got != 0 {
		t.Errorf("range count after click = %d, want 0 (collapsed drag removed)", got)
	}
}

func TestGfxInputCaretAtClick(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 400, Height: 120},
	})
	field := element.TextInput("blue sky")
	env.Window.Body().AppendChild(element.Box(field))
	env.Flush()

	env.Click(30, 10)
	if got := field.CaretOffset(); got <= 0 || got > 5 {
		t.Errorf("caret offset = %d, want inside 'blue'", got)
	}
}

func TestGfxInputDragSelection(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 400, Height: 120},
	})
	field := element.TextInput("blue sky")
	env.Window.Body().AppendChild(element.Box(field))
	env.Flush()

	drag(env, 8, 10, 24, 10)

	start, end := field.SelectionRange()
	if start >= end {
		t.Fatalf("selection range = (%d, %d), want a forward range", start, end)
	}
	if got := field.SelectedText(); !strings.Contains("blue", got) || got == "" {
		t.Errorf("selected text = %q, want a prefix of 'blue'", got)
	}
	if n := len(highlightQuads(env.LastScene().Rects)); n == 0 {
		t.Error("no highlight quad for input selection")
	}
}

func TestGfxInputCopyDragSelection(t *testing.T) {
	clip := new(textClipboard)
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{
			Width:     400,
			Height:    120,
			Clipboard: clip,
		},
	})
	field := element.TextInput("blue sky")
	env.Window.Body().AppendChild(element.Box(field))
	env.Flush()

	drag(env, 8, 10, 24, 10)
	env.Play("<Cmd+c>")
	if clip.text == "" {
		t.Fatal("copy after drag selection wrote nothing to the clipboard")
	}
}

func TestGfxScrolledSelectionFollowsScroll(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 200, Height: 100},
	})
	list := element.Box(
		element.Box(element.Text("first line")),
		element.Box(element.Text("second line")),
		element.Box(element.Text("third line")),
		element.Box(element.Text("fourth line")),
		element.Box(element.Text("fifth line")),
	).Style(style.S().Height(style.Px(60)).OverflowY(style.OverflowScroll))
	env.Window.Body().AppendChild(list)
	env.Flush()

	drag(env, 5, 40, 60, 40)
	sel := env.Window.Document().Selection()
	if sel.RangeCount() != 1 || sel.String() == "" {
		t.Fatalf("drag produced selection %d/%q", sel.RangeCount(), sel.String())
	}
	before := highlightQuads(env.LastScene().Rects)
	if len(before) == 0 {
		t.Fatal("no highlight quad before scroll")
	}

	list.ScrollBy(0, 20)
	env.Flush()
	after := highlightQuads(env.LastScene().Rects)
	if len(after) == 0 {
		t.Fatal("no highlight quad after scroll")
	}
	if got := before[0].Bounds.Origin.Y - after[0].Bounds.Origin.Y; got < 19 || got > 21 {
		t.Errorf("highlight moved by %.1f px, want ~20 with the scroll", got)
	}
}

func TestGfxSelectionRuleColors(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 400, Height: 120},
	})
	inner := element.Box(element.Text("Hello World"))
	selRule := style.S().Background(style.RGB(12, 34, 56))
	root := element.Box(inner).Style(
		style.S().Selection(&selRule),
	)
	env.Window.Body().AppendChild(root)
	env.Flush()

	drag(env, 5, 5, 40, 5)
	if env.Window.Document().Selection().RangeCount() != 1 {
		t.Fatal("drag produced no selection")
	}

	var found bool
	for _, q := range env.LastScene().Rects {
		if q.Background.A > 0.3 && q.Background.R < 0.1 && q.Background.B > q.Background.R {
			if q.Background.R < 0.06 && q.Background.G < 0.15 && q.Background.B > 0.15 {
				found = true
			}
		}
	}
	if !found {
		t.Errorf("no highlight quad with the custom RGB(12,34,56) selection color")
	}
}
