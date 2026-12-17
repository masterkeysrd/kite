package gfx_test

import (
	"testing"

	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/offscreen"

	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/style"
)

// rings counts the unfilled quads in the last frame whose border is the given
// color: that is how outlines are painted. A zero color matches any border.
func rings(env *gfxtest.Environment, color backend.Color) int {
	n := 0
	for _, q := range env.LastScene().Rects {
		if q.Background.A == 0 && q.BorderColor.A > 0 && (color == (backend.Color{}) || q.BorderColor == color) {
			n++
		}
	}
	return n
}

var red = backend.Color{R: 1, A: 1}

// Regression: focus rings showed after a mouse click because styles could only
// key on "focused". FocusVisible styles must apply to keyboard focus only, as
// CSS :focus-visible does, while Focus styles keep applying to every focus.
func TestFocusVisibleStyleAppliesToKeyboardFocusOnly(t *testing.T) {
	ring := style.S().Outline(style.Outline{Width: 2, Offset: 1, Color: style.Hex("#ff0000")})
	build := func(s style.Style) (*gfxtest.Environment, element.Element, element.Element) {
		first := element.Button("First").Style(s)
		second := element.Button("Second").Style(s)
		env := gfxtest.New(t, gfxtest.Config{
			Offscreen: offscreen.Config{Width: 400, Height: 200},
		})
		env.Window.Body().AppendChild(element.Box(first, second))
		env.Flush()
		return env, first, second
	}

	tests := []struct {
		name    string
		style   style.Style
		act     func(t *testing.T, env *gfxtest.Environment, first, second element.Element)
		wantAny bool
	}{
		{"unfocused", style.S().FocusVisible(&ring), func(*testing.T, *gfxtest.Environment, element.Element, element.Element) {}, false},
		{"tab shows ring", style.S().FocusVisible(&ring), func(_ *testing.T, env *gfxtest.Environment, _, _ element.Element) {
			env.Play("<Tab>")
		}, true},
		{"click hides ring", style.S().FocusVisible(&ring), func(t *testing.T, env *gfxtest.Environment, first, _ element.Element) {
			env.User().Click(first)
		}, false},
		{"programmatic focus hides ring", style.S().FocusVisible(&ring), func(_ *testing.T, env *gfxtest.Environment, first, _ element.Element) {
			first.Focus()
		}, false},
		{"click then tab shows ring", style.S().FocusVisible(&ring), func(t *testing.T, env *gfxtest.Environment, first, _ element.Element) {
			env.User().Click(first)
			env.Play("<Tab>")
		}, true},
		{"tab then click on same element hides ring", style.S().FocusVisible(&ring), func(t *testing.T, env *gfxtest.Environment, first, _ element.Element) {
			env.Play("<Tab>")
			env.User().Click(first)
		}, false},
		{"focus style still shows on click", style.S().Focus(&ring), func(t *testing.T, env *gfxtest.Environment, first, _ element.Element) {
			env.User().Click(first)
		}, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			env, first, second := build(tc.style)
			tc.act(t, env, first, second)
			env.Flush()
			want := 0
			if tc.wantAny {
				want = 1
			}
			if got := rings(env, red); got != want {
				t.Errorf("rings = %d, want %d", got, want)
			}
		})
	}
}

// The built-in checkbox and radio rings are keyboard-only.
func TestCheckboxRingIsKeyboardOnly(t *testing.T) {
	box := element.Checkbox(false)
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 300, Height: 100},
	})
	env.Window.Body().AppendChild(element.Box(box))
	env.Flush()

	env.User().Click(box)
	env.Flush()
	if got := rings(env, backend.Color{}); got != 0 {
		t.Fatalf("rings after click = %d, want 0", got)
	}

	box.Blur()
	env.Flush()
	env.Play("<Tab>")
	env.Flush()
	if got := rings(env, backend.Color{}); got != 1 {
		t.Fatalf("rings after Tab = %d, want 1", got)
	}
}
