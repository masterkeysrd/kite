package style

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestNewPseudoStatesParseAndName(t *testing.T) {
	tests := []struct {
		name string
		want PseudoState
	}{
		{"popover-open", PseudoPopoverOpen},
		{":modal", PseudoModal},
		{"OPEN", PseudoOpen},
		{"valid", PseudoValid},
		{":invalid", PseudoInvalid},
		{"user-invalid", PseudoUserInvalid},
	}

	for _, tt := range tests {
		got, ok := ParsePseudoState(tt.name)
		if !ok || got != tt.want {
			t.Errorf("ParsePseudoState(%q) = (%v, %v), want (%v, true)", tt.name, got, ok, tt.want)
		}

		if names := got.Names(); len(names) != 1 {
			t.Errorf("%q.Names() = %v, want one name", tt.name, names)
		}
	}

	all := PseudoPopoverOpen | PseudoModal | PseudoOpen |
		PseudoValid | PseudoInvalid | PseudoUserInvalid
	want := []string{"popover-open", "modal", "open", "valid", "invalid", "user-invalid"}
	if got := all.Names(); !slices.Equal(got, want) {
		t.Errorf("Names() = %v, want %v", got, want)
	}
}

func TestAnchorStyleSparseAccessors(t *testing.T) {
	var base Style
	if base.AnchorNameOpt().IsSet() || base.PositionAnchorOpt().IsSet() ||
		base.PositionAreaOpt().IsSet() || base.PositionTryFallbacksOpt().IsSet() {
		t.Fatal("zero Style reports anchor properties as set")
	}

	s := base.
		AnchorName("--menu").
		PositionAnchor("--trigger").
		PositionArea(PositionAreaBottomStart).
		PositionTryFallbacks(AnchorFallbackFlipBlock, AnchorFallbackFlipInline)

	if got := s.AnchorNameOpt().UnwrapOr(""); got != "--menu" {
		t.Errorf("AnchorName = %q", got)
	}
	if got := s.PositionAnchorOpt().UnwrapOr(""); got != "--trigger" {
		t.Errorf("PositionAnchor = %q", got)
	}
	if got := s.PositionAreaOpt().UnwrapOr(PositionAreaAuto); got != PositionAreaBottomStart {
		t.Errorf("PositionArea = %v", got)
	}
	want := []AnchorFallback{AnchorFallbackFlipBlock, AnchorFallbackFlipInline}
	if got := s.PositionTryFallbacksOpt().UnwrapOr(nil); !slices.Equal(got, want) {
		t.Errorf("PositionTryFallbacks = %v, want %v", got, want)
	}

	if base.AnchorNameOpt().IsSet() {
		t.Error("setter mutated the receiver")
	}
	if got := s.AnchorName("--menu"); got.effects != s.effects {
		t.Error("no-op AnchorName allocated a new effects pointer")
	}
	if got := s.PositionArea(PositionAreaBottomStart); got.effects != s.effects {
		t.Error("no-op PositionArea allocated a new effects pointer")
	}
	if got := s.PositionTryFallbacks(want...); got.effects != s.effects {
		t.Error("no-op PositionTryFallbacks allocated a new effects pointer")
	}
}

func TestAnchorStyleMergeApplyEqual(t *testing.T) {
	base := Style{}.AnchorName("--a").PositionArea(PositionAreaTopStart)
	over := Style{}.PositionArea(PositionAreaRightCenter).
		PositionTryFallbacks(AnchorFallbackFlipInline)

	merged := base.Merge(over)
	if got := merged.AnchorNameOpt().UnwrapOr(""); got != "--a" {
		t.Errorf("merge dropped AnchorName: %q", got)
	}
	if got := merged.PositionAreaOpt().UnwrapOr(PositionAreaAuto); got != PositionAreaRightCenter {
		t.Errorf("merge area = %v", got)
	}
	if got := base.PositionAreaOpt().UnwrapOr(PositionAreaAuto); got != PositionAreaTopStart {
		t.Error("merge mutated the base style")
	}

	computed := merged.Apply(DefaultStyle())
	data := computed.Anchor.Value()
	if data.AnchorName != "--a" || data.Area != PositionAreaRightCenter ||
		!slices.Equal(data.Fallbacks, []AnchorFallback{AnchorFallbackFlipInline}) {
		t.Errorf("Apply produced %+v", data)
	}

	again := Style{}.AnchorName("--a").
		PositionArea(PositionAreaRightCenter).
		PositionTryFallbacks(AnchorFallbackFlipInline).
		Apply(DefaultStyle())
	if again.Anchor != computed.Anchor {
		t.Error("equal anchor configurations did not intern to the same handle")
	}

	if !merged.Equal(merged.Merge(over)) {
		t.Error("idempotent merge changed equality")
	}
	if merged.Equal(base) {
		t.Error("styles with different anchor properties compare equal")
	}
	if DefaultStyle().Anchor.IsSet() {
		t.Error("default computed style has an anchor")
	}
}

func TestAnchorSpecZeroAndCompare(t *testing.T) {
	if NewAnchorSpec(AnchorData{}).IsSet() {
		t.Error("empty AnchorData interned to a set handle")
	}
	if got := AnchorSpec(0).Value(); got.AnchorName != "" || got.Fallbacks != nil {
		t.Errorf("unset Value() = %+v", got)
	}

	a := Style{}.PositionArea(PositionAreaCenter).Apply(DefaultStyle())
	b := Style{}.PositionArea(PositionAreaTopEnd).Apply(DefaultStyle())
	if a == b || !a.AffectsLayout(&b) {
		t.Error("different anchors must differ and affect layout")
	}
}

func TestAnchorStyleJSON(t *testing.T) {
	s := Style{}.AnchorName("--a").
		PositionAnchor("--b").
		PositionArea(PositionAreaBottomCenter).
		PositionTryFallbacks(AnchorFallbackFlipBlock, AnchorFallbackFlipStart)

	data, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}

	var got map[string]any
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}

	if got["AnchorName"] != "--a" || got["PositionAnchor"] != "--b" ||
		got["PositionArea"] != "bottom-center" {
		t.Errorf("unexpected JSON: %s", data)
	}

	fallbacks, _ := got["PositionTryFallbacks"].([]any)
	if len(fallbacks) != 2 || fallbacks[0] != "flip-block" || fallbacks[1] != "flip-start" {
		t.Errorf("unexpected fallbacks JSON: %s", data)
	}

	spec, err := json.Marshal(s.Apply(DefaultStyle()).Anchor)
	if err != nil || len(spec) == 0 || string(spec) == "null" {
		t.Errorf("AnchorSpec JSON = %s, %v", spec, err)
	}
}

func TestNewPseudoStateRules(t *testing.T) {
	override := Style{}.AnchorName("--x")
	s := Style{}.
		PopoverOpen(override).
		Modal(override).
		Open(override).
		Valid(override).
		Invalid(override).
		UserInvalid(override)

	if len(s.pseudoRules) != 6 {
		t.Fatalf("registered %d rules, want 6", len(s.pseudoRules))
	}

	for _, state := range []PseudoState{
		PseudoPopoverOpen,
		PseudoModal,
		PseudoOpen,
		PseudoValid,
		PseudoInvalid,
		PseudoUserInvalid,
	} {
		got := s.EvaluatePseudo(state)
		if !got.AnchorNameOpt().IsSet() {
			t.Errorf("state %v did not apply its rule", state.Names())
		}
	}

	if s.EvaluatePseudo(PseudoHover).AnchorNameOpt().IsSet() {
		t.Error("rule applied without its state")
	}
}
