package regressions

import (
	"testing"

	"github.com/masterkeysrd/kite/internal/tui"

	"github.com/masterkeysrd/kite/ports/tui/backend/mock"
	"github.com/masterkeysrd/kite/ports/tui/element"
	"github.com/masterkeysrd/kite/ports/tui/engine"
	"github.com/masterkeysrd/kite/ports/tui/style"
)

func TestRegression_DynamicListStyleUpdate(t *testing.T) {
	be := mock.New(80, 24)
	eng := engine.New(be, engine.Options{})
	doc := eng.Document()

	ul := element.NewUnorderedList(doc)
	li := element.NewListItem(doc)
	ul.AppendChild(li)
	doc.AppendChild(ul)

	// First frame: should be Disc (default)
	eng.Frame()
	if tui.ComputedStyle(eng.RenderObject(li)).ListStyleType != style.ListStyleDisc {
		t.Fatalf("expected initial Disc, got %v", tui.ComputedStyle(eng.RenderObject(li)).ListStyleType)
	}

	// Update UL style
	ul.Style(style.S().ListStyleType(style.ListStyleSquare))

	// Second frame: should resolve to Square
	eng.Frame()
	if tui.ComputedStyle(eng.RenderObject(li)).ListStyleType != style.ListStyleSquare {
		t.Fatalf("expected updated Square, got %v", tui.ComputedStyle(eng.RenderObject(li)).ListStyleType)
	}
}
