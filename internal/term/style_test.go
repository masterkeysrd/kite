package term

import (
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/term/style"
)

// Grid layout resolves track sizes after measuring the available space and
// content. The adapter must preserve each sizing rule and leave absent tracks nil.
func TestLayoutStyleGridTracks(t *testing.T) {
	computed := style.DefaultStyle()
	projected := LayoutStyle(&computed)
	if projected.GridTemplateColumns != nil || projected.GridTemplateRows != nil {
		t.Fatal("a non-grid style should not allocate track lists")
	}

	computed.GridTemplateColumns = style.NewGridTracks([]style.GridTrackSize{
		style.Cells(12), style.Pct(37.5), style.Fr(1.5),
	})
	computed.GridTemplateRows = style.NewGridTracks([]style.GridTrackSize{
		style.Auto, style.Content, style.MaxContent,
	})
	projected = LayoutStyle(&computed)

	columns := []layout.GridTrackSize{layout.Length(12), layout.Percent(37.5), layout.Fr(1.5)}
	if got := projected.GridTemplateColumns; !slices.Equal(got, columns) {
		t.Errorf("columns = %v, want %v", got, columns)
	}
	rows := []layout.GridTrackSize{layout.Auto(), layout.Content(), layout.MaxContent()}
	if got := projected.GridTemplateRows; !slices.Equal(got, rows) {
		t.Errorf("rows = %v, want %v", got, rows)
	}
}

// A single terminal border takes one cell on each edge. With scrollbars enabled,
// scroll reserves space up front; auto reserves it only if content overflows.
func TestLayoutStyleDecorations(t *testing.T) {
	computed := style.DefaultStyle()
	computed.Border = style.SingleBorder()
	computed.OverflowX, computed.OverflowY = style.OverflowScroll, style.OverflowAuto
	computed.Scrollbar.X, computed.Scrollbar.Y = style.Some(true), style.Some(true)
	projected := LayoutStyle(&computed)

	want := layout.Edges{Top: 1, Bottom: 1, Left: 1, Right: 1}
	if projected.BorderWidth != want {
		t.Errorf("border widths = %v, want %v", projected.BorderWidth, want)
	}
	if !projected.ReserveScrollbarX || projected.AutoScrollbarX {
		t.Error("X should reserve scrollbar space unconditionally")
	}
	if projected.ReserveScrollbarY || !projected.AutoScrollbarY {
		t.Error("Y should reserve scrollbar space only on overflow")
	}
}

func TestInteractionCascadeAndLayoutProjection(t *testing.T) {
	parent := style.DefaultStyle()
	parent.Visibility = style.VisibilityHidden
	parent.PointerEvents = style.PointerEventsNone
	parent.UserSelect = style.UserSelectNone

	child := inheritStyle(&parent)

	inherited := child.Visibility == style.VisibilityHidden &&
		child.PointerEvents == style.PointerEventsNone
	if !inherited {
		t.Errorf("child must inherit visibility and pointer-events, got %v/%v",
			child.Visibility, child.PointerEvents)
	}
	if child.UserSelect != style.UserSelectAuto {
		t.Errorf("user-select must not inherit, got %v", child.UserSelect)
	}

	explicit := style.S().
		Visibility(style.VisibilityVisible).
		PointerEvents(style.PointerEventsAuto).
		Apply(child)
	if explicit.Visibility != style.VisibilityVisible ||
		explicit.PointerEvents != style.PointerEventsAuto {
		t.Errorf("descendant overrides were lost: %v/%v",
			explicit.Visibility, explicit.PointerEvents)
	}

	projected := LayoutStyle(&parent)
	if projected.Visibility != layout.VisibilityHidden ||
		projected.PointerEvents != layout.PointerEventsNone ||
		projected.UserSelect != layout.UserSelectNone {
		t.Errorf("layout projection = %v/%v/%v",
			projected.Visibility, projected.PointerEvents, projected.UserSelect)
	}

	if parent.AffectsLayout(&child) || !parent.AffectsPaint(&child) {
		t.Error("interaction changes must be paint-only")
	}
}

func TestProjectInteractionRefreshesOnlyInteractionFields(t *testing.T) {
	computed := style.DefaultStyle()
	computed.Visibility = style.VisibilityHidden
	computed.PointerEvents = style.PointerEventsNone
	computed.UserSelect = style.UserSelectAll
	ls := layout.Style{Display: layout.DisplayFlex}

	ProjectInteraction(&computed, &ls)

	if ls.Display != layout.DisplayFlex {
		t.Error("ProjectInteraction must leave layout fields untouched")
	}
	if ls.Visibility != layout.VisibilityHidden ||
		ls.PointerEvents != layout.PointerEventsNone ||
		ls.UserSelect != layout.UserSelectAll {
		t.Errorf("projection = %v/%v/%v", ls.Visibility, ls.PointerEvents, ls.UserSelect)
	}
}
