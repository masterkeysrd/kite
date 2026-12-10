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
			GridTemplateColumns(Cells(10), Fr(1), Auto).
			GridTemplateRows(Pct(50)).
			BackdropFilter(BF().Brightness(0.8)).
			Apply(DefaultStyle())
	}
	a, b := build(), build()
	if a != b {
		t.Fatal("Computed values built from equal styles must compare equal")
	}
	other := S().GridTemplateColumns(Cells(10), Fr(2), Auto).Apply(DefaultStyle())
	if a == other {
		t.Fatal("Computed values with different tracks must not compare equal")
	}
}

func TestGridTracksRoundTrip(t *testing.T) {
	want := []GridTrackSize{Cells(12), Pct(37.5), Fr(1.5), Auto, Content, MaxContent}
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

func TestComputedJSONUnchangedByInterning(t *testing.T) {
	unset, err := json.Marshal(DefaultStyle())
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(unset, &m); err != nil {
		t.Fatal(err)
	}
	if v, ok := m["gridTemplateColumns"]; !ok || v != nil {
		t.Fatalf("unset gridTemplateColumns = %v, want null", v)
	}
	if v, ok := m["backdropFilter"]; !ok || v != nil {
		t.Fatalf("unset backdropFilter = %v, want null", v)
	}

	c := S().
		GridTemplateColumns(Cells(2), Auto).
		BackdropFilter(BF().Brightness(0.8)).
		Apply(DefaultStyle())
	raw, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	m = nil
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	if got, ok := m["backdropFilter"].(string); !ok || got != "brightness(0.8)" {
		t.Fatalf("backdropFilter = %v, want brightness(0.8)", m["backdropFilter"])
	}
	if cols, ok := m["gridTemplateColumns"].([]any); !ok || len(cols) != 2 {
		t.Fatalf("gridTemplateColumns = %v, want 2 tracks", m["gridTemplateColumns"])
	}
}
