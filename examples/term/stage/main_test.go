package main

import (
	"testing"

	"github.com/masterkeysrd/kite/term/termtest"
)

func TestStagePanelJunctions(t *testing.T) {
	h := termtest.Render(t, App(), termtest.WithSize(140, 65))
	h.ExpectScreen().
		CellAt(34, 1).ToHaveContent("├").
		CellAt(34, 46).ToHaveContent("├").
		CellAt(87, 46).ToHaveContent("┬")
}
