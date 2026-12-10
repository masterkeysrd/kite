package style

import (
	"encoding/json"
	"reflect"
	"testing"
	"unique"
)

// Computed must stay comparable: the style resolver interns it.
var _ = unique.Make(Computed{})

func TestComputedEqualContentComparesEqual(t *testing.T) {
	build := func() Computed {
		return S().
			GridTemplateColumns(Px(10), Fr(1), Auto).
			GridTemplateRows(Pct(50)).
			BackdropFilter(BackdropBlur(4)).
			Scrollbar(Scrollbar{Radius: Some(float32(6))}).
			Apply(DefaultStyle())
	}
	a, b := build(), build()
	if a != b {
		t.Fatal("Computed values built from equal styles must compare equal")
	}
	other := S().GridTemplateColumns(Px(10), Fr(2), Auto).Apply(DefaultStyle())
	if a == other {
		t.Fatal("Computed values with different tracks must not compare equal")
	}
}

func TestGridTracksRoundTrip(t *testing.T) {
	want := []GridTrackSize{Px(12), Pct(37.5), Fr(1.5), Auto, Content, MaxContent}
	got := NewGridTracks(want)
	if !reflect.DeepEqual(got.Slice(), want) || got.Len() != len(want) {
		t.Fatalf("Slice() = %v, want %v", got.Slice(), want)
	}
	if got != NewGridTracks(append([]GridTrackSize(nil), want...)) {
		t.Fatal("equal track lists must compare equal")
	}
	if NewGridTracks(nil).IsSet() || !NewGridTracks([]GridTrackSize{}).IsSet() {
		t.Fatal("nil must be unset and an empty slice must be set")
	}
}

func TestZeroScrollbarFallsBackToDefaults(t *testing.T) {
	var zero Computed
	if zero.ScrollbarStyle() != defaultScrollbar {
		t.Fatal("a zero Scrollbar must resolve to the default scrollbar")
	}
	var nilComputed *Computed
	if nilComputed.ScrollbarStyle() != defaultScrollbar {
		t.Fatal("a nil Computed must resolve to the default scrollbar")
	}
	def := DefaultStyle()
	if scrollbarPaintDiff(zero.Scrollbar, def.Scrollbar) ||
		scrollbarLayoutDiff(zero.Scrollbar, def.Scrollbar) {
		t.Fatal("zero and default scrollbars must not register as a scrollbar change")
	}
}

func TestComputedJSONUnchangedByInterning(t *testing.T) {
	unset, err := json.Marshal(DefaultStyle())
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(unset, &m); err != nil {
		t.Fatal(err)
	}
	if v, ok := m["GridTemplateColumns"]; !ok || v != nil {
		t.Fatalf("unset GridTemplateColumns = %v, want null", v)
	}
	if v, ok := m["BackdropFilter"]; !ok || v != nil {
		t.Fatalf("unset BackdropFilter = %v, want null", v)
	}

	c := S().
		GridTemplateColumns(Px(2), Auto).
		BackdropFilter(BackdropBlur(4)).
		Apply(DefaultStyle())
	raw, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	m = nil
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	if bf, ok := m["BackdropFilter"].(map[string]any); !ok || bf["BlurRadius"] != float64(4) {
		t.Fatalf("BackdropFilter = %v, want blur radius 4", m["BackdropFilter"])
	}
	if cols, ok := m["GridTemplateColumns"].([]any); !ok || len(cols) != 2 {
		t.Fatalf("GridTemplateColumns = %v, want 2 tracks", m["GridTemplateColumns"])
	}
}
