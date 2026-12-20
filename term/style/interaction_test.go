package style

import (
	"encoding/json"
	"testing"
)

func TestInteractionEnumStrings(t *testing.T) {
	tests := []struct {
		got  string
		want string
	}{
		{VisibilityVisible.String(), "visible"},
		{VisibilityHidden.String(), "hidden"},
		{PointerEventsAuto.String(), "auto"},
		{PointerEventsNone.String(), "none"},
		{UserSelectAuto.String(), "auto"},
		{UserSelectNone.String(), "none"},
		{UserSelectText.String(), "text"},
		{UserSelectAll.String(), "all"},
	}
	for _, tc := range tests {
		if tc.got != tc.want {
			t.Errorf("String() = %q, want %q", tc.got, tc.want)
		}
	}
}

func TestInteractionZeroValuesAreDefaults(t *testing.T) {
	if VisibilityVisible != 0 || PointerEventsAuto != 0 || UserSelectAuto != 0 {
		t.Fatal("default enum values must be zero")
	}

	s := S()
	if s.VisibilityOpt().IsSet() || s.PointerEventsOpt().IsSet() || s.UserSelectOpt().IsSet() {
		t.Fatal("unset properties must report None")
	}
}

func TestInteractionSettersAndOpt(t *testing.T) {
	s := S().
		Visibility(VisibilityHidden).
		PointerEvents(PointerEventsNone).
		UserSelect(UserSelectAll)

	if got := s.VisibilityOpt(); !got.IsSet() || got.Value() != VisibilityHidden {
		t.Errorf("VisibilityOpt() = %+v", got)
	}
	if got := s.PointerEventsOpt(); !got.IsSet() || got.Value() != PointerEventsNone {
		t.Errorf("PointerEventsOpt() = %+v", got)
	}
	if got := s.UserSelectOpt(); !got.IsSet() || got.Value() != UserSelectAll {
		t.Errorf("UserSelectOpt() = %+v", got)
	}

	explicitDefault := S().Visibility(VisibilityVisible)
	if got := explicitDefault.VisibilityOpt(); !got.IsSet() || got.Value() != VisibilityVisible {
		t.Errorf("explicit zero value must stay set, got %+v", got)
	}
}

func TestInteractionMerge(t *testing.T) {
	base := S().Visibility(VisibilityHidden).UserSelect(UserSelectNone)
	over := S().Visibility(VisibilityVisible).PointerEvents(PointerEventsNone)

	got := base.Merge(over)

	if v := got.VisibilityOpt(); v.Value() != VisibilityVisible {
		t.Errorf("merged visibility = %v, want visible", v.Value())
	}
	if p := got.PointerEventsOpt(); !p.IsSet() || p.Value() != PointerEventsNone {
		t.Errorf("merged pointer-events = %+v", p)
	}
	if u := got.UserSelectOpt(); !u.IsSet() || u.Value() != UserSelectNone {
		t.Errorf("unrelated user-select must survive the merge, got %+v", u)
	}
}

func TestInteractionEqual(t *testing.T) {
	tests := []struct {
		name string
		a, b Style
		want bool
	}{
		{"both unset", S(), S(), true},
		{
			"same values",
			S().Visibility(VisibilityHidden),
			S().Visibility(VisibilityHidden),
			true,
		},
		{
			"different visibility",
			S().Visibility(VisibilityHidden),
			S().Visibility(VisibilityVisible),
			false,
		},
		{
			"different pointer-events",
			S().PointerEvents(PointerEventsNone),
			S().PointerEvents(PointerEventsAuto),
			false,
		},
		{
			"different user-select",
			S().UserSelect(UserSelectText),
			S().UserSelect(UserSelectAll),
			false,
		},
		{
			"set versus unset",
			S().UserSelect(UserSelectAuto),
			S(),
			false,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.a.Equal(tc.b); got != tc.want {
				t.Errorf("Equal() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestInteractionApply(t *testing.T) {
	s := S().
		Visibility(VisibilityHidden).
		PointerEvents(PointerEventsNone).
		UserSelect(UserSelectText)

	got := s.Apply(DefaultStyle())

	if got.Visibility != VisibilityHidden ||
		got.PointerEvents != PointerEventsNone ||
		got.UserSelect != UserSelectText {
		t.Fatalf("Apply() = %v/%v/%v", got.Visibility, got.PointerEvents, got.UserSelect)
	}

	kept := S().Apply(Computed{Visibility: VisibilityHidden})
	if kept.Visibility != VisibilityHidden {
		t.Error("unset visibility must keep the base value")
	}
}

func TestInteractionMarshalJSON(t *testing.T) {
	data, err := S().
		Visibility(VisibilityHidden).
		PointerEvents(PointerEventsNone).
		UserSelect(UserSelectAll).
		MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}

	var got map[string]int
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}

	want := map[string]int{
		"Visibility":    int(VisibilityHidden),
		"PointerEvents": int(PointerEventsNone),
		"UserSelect":    int(UserSelectAll),
	}
	for key, value := range want {
		if got[key] != value {
			t.Errorf("JSON[%s] = %d, want %d", key, got[key], value)
		}
	}

	unset, err := S().MarshalJSON()
	if err != nil || string(unset) != "{}" {
		t.Errorf("unset JSON = %s, %v; want {}", unset, err)
	}
}

func TestInteractionComputedDiffsAreCheapPaintOnly(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Computed)
	}{
		{"visibility", func(c *Computed) { c.Visibility = VisibilityHidden }},
		{"pointer-events", func(c *Computed) { c.PointerEvents = PointerEventsNone }},
		{"user-select", func(c *Computed) { c.UserSelect = UserSelectNone }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			base := DefaultStyle()
			next := base
			tc.mutate(&next)

			if base.AffectsLayout(&next) {
				t.Error("must not invalidate layout")
			}
			if !base.AffectsPaint(&next) {
				t.Error("must invalidate paint")
			}
		})
	}
}

func BenchmarkStyle_InteractionMergeApply(b *testing.B) {
	base := S().Visibility(VisibilityHidden)
	over := S().PointerEvents(PointerEventsNone).UserSelect(UserSelectNone)
	computed := DefaultStyle()

	b.ReportAllocs()
	for b.Loop() {
		_ = base.Merge(over).Apply(computed)
	}
}

func TestInteractionPackedGroupKeepsNeighbours(t *testing.T) {
	base := S().Bold(true).Opacity(0.5).Visibility(VisibilityHidden)
	over := S().UserSelect(UserSelectText).Italic(true)

	got := base.Merge(over)

	if !got.BoldOpt().Value() || !got.ItalicOpt().Value() || got.OpacityOpt().Value() != 0.5 {
		t.Error("merging interaction properties must not disturb attribute bits")
	}
	if got.VisibilityOpt().Value() != VisibilityHidden {
		t.Error("visibility from the base must survive merging another interaction property")
	}
	if got.UserSelectOpt().Value() != UserSelectText {
		t.Error("user-select from the override was lost")
	}
	if got.PointerEventsOpt().IsSet() {
		t.Error("pointer-events was never set")
	}

	values := []UserSelect{UserSelectAuto, UserSelectNone, UserSelectText, UserSelectAll}
	for _, value := range values {
		if got := S().UserSelect(value).UserSelectOpt(); got.Value() != value {
			t.Errorf("UserSelect(%v) round-tripped to %v", value, got.Value())
		}
	}
}
