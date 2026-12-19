package element_test

import (
	"testing"

	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/style"
)

func TestTextNodeSharesParentComputedStyle(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: 200, Height: 100},
	})
	text := element.NewTextNode(env.Window.Document(), "hello")
	box := element.Box(text)
	env.Window.Body().AppendChild(box)
	env.Flush()

	host := gfx.HostOf(text)
	if host == nil {
		t.Fatal("missing GFX host")
	}

	want := style.RGB(200, 10, 10)
	for _, tc := range []struct {
		name      string
		edit      func()
		connected bool
	}{
		{name: "initial", connected: true},
		{name: "restyled", connected: true, edit: func() {
			box.SetStyle(style.S().Color(want))
		}},
		{name: "detached", edit: func() {
			env.Window.Body().RemoveChild(box)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.edit != nil {
				tc.edit()
			}

			parent, parentOK := host.GetComputedStyle(box)
			child, childOK := host.GetComputedStyle(text)
			if parentOK != tc.connected || childOK != tc.connected || parent != child {
				t.Fatalf("parent ok=%v, child ok=%v, equal=%v", parentOK, childOK, parent == child)
			}
			if tc.name == "restyled" && parent.Color != want {
				t.Fatalf("parent color = %v, want %v", parent.Color, want)
			}

			child.Color.R ^= 1
			again, ok := env.GetComputedStyle(text)
			if ok != childOK || again != parent || again == child {
				t.Fatal("changing the copy affected the text style")
			}
		})
	}
}
