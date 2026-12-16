package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/term/termtest"
)

func TestApp(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 100, Height: 30})
	defer env.Close()
	env.Mount(App())
	for _, width := range []int{100, 64} {
		if width != 100 {
			env.Resize(width, 30)
		}
		env.Flush()
		text := env.DumpText()
		t.Logf("%d × 30:\n%s", width, text)
		if !strings.Contains(text, "▂") || !strings.Contains(text, "▄") ||
			!strings.ContainsFunc(text, func(r rune) bool { return r >= '⠁' && r <= '⣿' }) {
			t.Errorf("missing plot at width %d", width)
		}
		env.MouseMove(6, 8)
		env.Flush()
		want := fmt.Sprintf("x 8 y 4 / %d × 32 units", (width-4)*2)
		if !strings.Contains(env.DumpText(), want) {
			t.Errorf("missing Braille coordinates: %s", env.DumpText())
		}
	}
}
