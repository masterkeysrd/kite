package regressions

import (
	"testing"

	tuicore "github.com/masterkeysrd/kite/internal/term"

	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/backend/headless"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
)

func TestRegression_DynamicListStyleUpdate(t *testing.T) {
	be := headless.New(80, 24)
	eng := term.New(be)
	doc := eng.Document()

	ul := element.NewUnorderedList(doc)
	li := element.NewListItem(doc)
	ul.AppendChild(li)
	doc.AppendChild(ul)

	// First frame: should be Disc (default)
	eng.Frame()
	if tuicore.ComputedStyle(eng.RenderObject(li)).ListStyleType != style.ListStyleDisc {
		t.Fatalf("expected initial Disc, got %v", tuicore.ComputedStyle(eng.RenderObject(li)).ListStyleType)
	}

	// Update UL style
	ul.Style(style.S().ListStyleType(style.ListStyleSquare))

	// Second frame: should resolve to Square
	eng.Frame()
	if tuicore.ComputedStyle(eng.RenderObject(li)).ListStyleType != style.ListStyleSquare {
		t.Fatalf("expected updated Square, got %v", tuicore.ComputedStyle(eng.RenderObject(li)).ListStyleType)
	}
}
