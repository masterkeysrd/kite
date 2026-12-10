package style

import (
	"encoding/json"
	"math"
	"testing"

	"github.com/masterkeysrd/kite/internal/blend"
)

func TestMixBlendMode_AllModesAndStyle(t *testing.T) {
	if def := DefaultStyle(); def.MixBlendMode != BlendNormal {
		t.Fatalf("DefaultStyle().MixBlendMode = %v, want BlendNormal", def.MixBlendMode)
	}

	modes := []struct {
		mode MixBlendMode
		want string
	}{
		{BlendNormal, "normal"},
		{BlendMultiply, "multiply"},
		{BlendScreen, "screen"},
		{BlendOverlay, "overlay"},
		{BlendDarken, "darken"},
		{BlendLighten, "lighten"},
		{BlendColorDodge, "color-dodge"},
		{BlendColorBurn, "color-burn"},
		{BlendHardLight, "hard-light"},
		{BlendSoftLight, "soft-light"},
		{BlendDifference, "difference"},
		{BlendExclusion, "exclusion"},
	}

	if BlendNormal != 0 {
		t.Fatalf("BlendNormal = %d, want 0", BlendNormal)
	}
	for i, tc := range modes {
		if int(tc.mode) != i {
			t.Fatalf("mode %q ordinal = %d, want %d", tc.want, tc.mode, i)
		}
		if got := tc.mode.String(); got != tc.want {
			t.Fatalf("mode %d String() = %q, want %q", tc.mode, got, tc.want)
		}
		raw, err := json.Marshal(tc.mode)
		if err != nil {
			t.Fatalf("Marshal(%s): %v", tc.want, err)
		}
		if string(raw) != `"`+tc.want+`"` {
			t.Fatalf("Marshal(%s) = %s, want %q", tc.want, raw, tc.want)
		}
	}

	unset := S()
	mult := S().MixBlendMode(BlendMultiply)
	diff := S().MixBlendMode(BlendDifference)

	if unset.MixBlendModeOpt().IsSet() {
		t.Fatal("unset MixBlendModeOpt should not be set")
	}
	if !mult.MixBlendModeOpt().IsSet() || mult.MixBlendModeOpt().Value() != BlendMultiply {
		t.Fatalf("MixBlendModeOpt = %+v, want BlendMultiply", mult.MixBlendModeOpt())
	}
	if mult.Equal(diff) || mult.Equal(unset) {
		t.Fatal("distinct MixBlendMode styles must not compare equal")
	}
	if !mult.Equal(S().MixBlendMode(BlendMultiply)) {
		t.Fatal("identical MixBlendMode styles must compare equal")
	}
	if merged := mult.Merge(diff); merged.MixBlendModeOpt().Value() != BlendDifference {
		t.Fatalf("Merge failed to override MixBlendMode: %+v", merged.MixBlendModeOpt())
	}
	if merged := mult.Merge(unset); merged.MixBlendModeOpt().Value() != BlendMultiply {
		t.Fatalf("Merge with unset should preserve MixBlendMode: %+v", merged.MixBlendModeOpt())
	}

	cDef := DefaultStyle()
	cMult := mult.Apply(cDef)
	if cMult.MixBlendMode != BlendMultiply {
		t.Fatalf("Apply MixBlendMode = %v, want BlendMultiply", cMult.MixBlendMode)
	}
	if cDef.AffectsLayout(&cMult) {
		t.Fatal("changing MixBlendMode must not affect layout")
	}
	if !cDef.AffectsPaint(&cMult) {
		t.Fatal("changing MixBlendMode must affect paint")
	}
	if cMult.AffectsPaint(&cMult) {
		t.Fatal("identical MixBlendMode must not report AffectsPaint")
	}

	raw, err := S().MixBlendMode(BlendColorDodge).MarshalJSON()
	if err != nil {
		t.Fatalf("Style.MarshalJSON: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if m["MixBlendMode"] != "color-dodge" {
		t.Fatalf("MixBlendMode JSON = %v, want color-dodge", m["MixBlendMode"])
	}
}

func TestBackdropFilter_ChainingMatrixJSONAndStyle(t *testing.T) {
	if def := DefaultStyle(); def.BackdropFilter.IsSet() {
		t.Fatalf("DefaultStyle().BackdropFilter = %+v, want nil", def.BackdropFilter)
	}
	if !(BackdropFilter{}).IsZero() || !BF().IsZero() {
		t.Fatal("empty BackdropFilter must report IsZero == true")
	}
	if !BF().Matrix().IsIdentity() {
		t.Fatal("empty BackdropFilter.Matrix() must be identity")
	}

	// Neutral parameter values resolve to identity.
	neutrals := []BackdropFilter{
		BackdropBrightness(1),
		BackdropContrast(1),
		BackdropGrayscale(0),
		BackdropSaturate(1),
		BackdropInvert(0),
		BackdropSepia(0),
		BackdropHueRotate(0),
	}
	for _, nf := range neutrals {
		if !nf.IsZero() {
			t.Fatalf("neutral filter %q should report IsZero == true", nf.String())
		}
	}

	// All 7 color-space filters + chaining immutability.
	base := BackdropBrightness(0.8)
	branchA := base.Grayscale(0.5)
	branchB := base.Contrast(1.25).Saturate(1.5).Invert(0.2).Sepia(0.3).HueRotate(90)

	if branchA.Equal(branchB) {
		t.Fatal("distinct filter branches must not be equal")
	}
	if base.Equal(branchA) || base.Equal(branchB) {
		t.Fatal("chaining must not mutate receiver")
	}
	if !branchA.Equal(BF().Brightness(0.8).Grayscale(0.5)) {
		t.Fatal("identical filter chains must be equal")
	}
	if BF().Brightness(0.8).Grayscale(0.5).Equal(BF().Grayscale(0.5).Brightness(0.8)) {
		t.Fatal("filter chains in different order must not be equal")
	}

	wantMat := blend.Brightness(0.8).
		Then(blend.Contrast(1.25)).
		Then(blend.Saturate(1.5)).
		Then(blend.Invert(0.2)).
		Then(blend.Sepia(0.3)).
		Then(blend.HueRotate(90))
	gotMat := branchB.Matrix()
	for i := range gotMat {
		if math.Abs(float64(gotMat[i]-wantMat[i])) > 1e-6 {
			t.Fatalf("Matrix()[%d] = %v, want %v (full got=%v want=%v)", i, gotMat[i], wantMat[i], gotMat, wantMat)
		}
	}

	if got := BF().String(); got != "none" {
		t.Fatalf("empty String() = %q, want \"none\"", got)
	}
	if got := branchB.String(); got != "brightness(0.8) contrast(1.25) saturate(1.5) invert(0.2) sepia(0.3) hue-rotate(90deg)" {
		t.Fatalf("chained String() = %q", got)
	}

	rawBF, err := json.Marshal(branchA)
	if err != nil {
		t.Fatalf("Marshal(BackdropFilter): %v", err)
	}
	if string(rawBF) != `"brightness(0.8) grayscale(0.5)"` {
		t.Fatalf("Marshal(BackdropFilter) = %s", rawBF)
	}

	// Style wiring: Merge, Apply, Equal, AffectsLayout, AffectsPaint, MarshalJSON.
	unset := S()
	sA := S().BackdropFilter(branchA)
	sB := S().BackdropFilter(branchB)
	sZero := S().BackdropFilter(BF())

	if unset.BackdropFilterOpt().IsSet() {
		t.Fatal("unset BackdropFilterOpt should not be set")
	}
	if !sA.BackdropFilterOpt().IsSet() || !sA.BackdropFilterOpt().Value().Equal(branchA) {
		t.Fatalf("BackdropFilterOpt mismatch: %+v", sA.BackdropFilterOpt())
	}
	if sA.Equal(sB) || sA.Equal(unset) || !sA.Equal(S().BackdropFilter(BF().Brightness(0.8).Grayscale(0.5))) {
		t.Fatal("Style.Equal failed for BackdropFilter")
	}
	if merged := sA.Merge(sB); !merged.BackdropFilterOpt().Value().Equal(branchB) {
		t.Fatal("Merge failed to override BackdropFilter")
	}
	if merged := sA.Merge(unset); !merged.BackdropFilterOpt().Value().Equal(branchA) {
		t.Fatal("Merge with unset should preserve BackdropFilter")
	}

	cDef := DefaultStyle()
	cA1 := sA.Apply(cDef)
	cA2 := S().BackdropFilter(BF().Brightness(0.8).Grayscale(0.5)).Apply(cDef)
	cB := sB.Apply(cDef)
	cCleared := sZero.Apply(cA1)

	if got, ok := cA1.BackdropFilter.Get(); !ok || !got.Equal(branchA) {
		t.Fatalf("Apply BackdropFilter = %+v", cA1.BackdropFilter)
	}
	if cCleared.BackdropFilter.IsSet() {
		t.Fatalf("Apply empty BackdropFilter should clear to nil, got %+v", cCleared.BackdropFilter)
	}
	if cDef.AffectsLayout(&cA1) {
		t.Fatal("changing BackdropFilter must not affect layout")
	}
	if !cDef.AffectsPaint(&cA1) {
		t.Fatal("adding BackdropFilter must affect paint")
	}
	if !cA1.AffectsPaint(&cB) {
		t.Fatal("changing BackdropFilter must affect paint")
	}
	if cA1.AffectsPaint(&cA2) {
		t.Fatal("equal BackdropFilters across separate Apply calls must not report AffectsPaint")
	}

	rawStyle, err := sA.MarshalJSON()
	if err != nil {
		t.Fatalf("Style.MarshalJSON: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(rawStyle, &m); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if m["BackdropFilter"] != "brightness(0.8) grayscale(0.5)" {
		t.Fatalf("Style JSON BackdropFilter = %v", m["BackdropFilter"])
	}
}
