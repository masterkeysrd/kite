package style

import (
	"encoding/json"
	"math"
	"testing"

	"github.com/masterkeysrd/kite/internal/blend"
)

func TestMixBlendMode(t *testing.T) {
	modes := []struct {
		mode MixBlendMode
		name string
		b    blend.Mode
	}{
		{BlendNormal, "normal", blend.Normal},
		{BlendMultiply, "multiply", blend.Multiply},
		{BlendScreen, "screen", blend.Screen},
		{BlendOverlay, "overlay", blend.Overlay},
		{BlendDarken, "darken", blend.Darken},
		{BlendLighten, "lighten", blend.Lighten},
		{BlendColorDodge, "color-dodge", blend.ColorDodge},
		{BlendColorBurn, "color-burn", blend.ColorBurn},
		{BlendHardLight, "hard-light", blend.HardLight},
		{BlendSoftLight, "soft-light", blend.SoftLight},
		{BlendDifference, "difference", blend.Difference},
		{BlendExclusion, "exclusion", blend.Exclusion},
	}

	if def := DefaultStyle(); def.MixBlendMode != BlendNormal {
		t.Fatalf("DefaultStyle().MixBlendMode = %v, want BlendNormal", def.MixBlendMode)
	}

	for _, tc := range modes {
		if uint8(tc.mode) != uint8(tc.b) {
			t.Errorf("%s enum value %d != blend.Mode %d", tc.name, tc.mode, tc.b)
		}
		if got := tc.mode.String(); got != tc.name {
			t.Errorf("String() = %q, want %q", got, tc.name)
		}
		raw, err := json.Marshal(tc.mode)
		if err != nil {
			t.Fatalf("Marshal(%s): %v", tc.name, err)
		}
		var decoded string
		if err := json.Unmarshal(raw, &decoded); err != nil || decoded != tc.name {
			t.Errorf("JSON = %s, want %q", raw, tc.name)
		}
	}

	s := S().MixBlendMode(BlendMultiply)
	if !s.MixBlendModeOpt().IsSet() || s.MixBlendModeOpt().Value() != BlendMultiply {
		t.Fatalf("MixBlendModeOpt = %+v", s.MixBlendModeOpt())
	}
	if s.Equal(S()) || s.Equal(S().MixBlendMode(BlendScreen)) {
		t.Fatal("distinct MixBlendMode styles must not compare equal")
	}
	if !s.Equal(S().MixBlendMode(BlendMultiply)) {
		t.Fatal("identical MixBlendMode styles must compare equal")
	}
	if merged := s.Merge(S().MixBlendMode(BlendOverlay)); merged.MixBlendModeOpt().Value() != BlendOverlay {
		t.Fatalf("Merge failed to override MixBlendMode: %+v", merged.MixBlendModeOpt())
	}
	if merged := s.Merge(S()); merged.MixBlendModeOpt().Value() != BlendMultiply {
		t.Fatalf("Merge with unset should preserve MixBlendMode: %+v", merged.MixBlendModeOpt())
	}

	c1 := s.Apply(DefaultStyle())
	c2 := S().MixBlendMode(BlendDifference).Apply(DefaultStyle())
	if !c1.AffectsPaint(&c2) {
		t.Fatal("changing MixBlendMode must report AffectsPaint = true")
	}
	if c1.AffectsLayout(&c2) {
		t.Fatal("changing MixBlendMode must not report AffectsLayout = true")
	}
}

func matricesNear(a, b blend.Matrix, eps float32) bool {
	for i := range a {
		d := a[i] - b[i]
		if d < 0 {
			d = -d
		}
		if d > eps {
			return false
		}
	}
	return true
}

func TestBackdropFilter(t *testing.T) {
	if def := DefaultStyle(); def.BackdropFilter.IsSet() {
		t.Fatalf("DefaultStyle().BackdropFilter = %+v, want nil", def.BackdropFilter)
	}
	var zero BackdropFilter
	if !zero.IsZero() || zero.HasMatrix() || zero.BlurRadius() != 0 || zero.Matrix() != blend.Identity() {
		t.Fatalf("zero BackdropFilter invalid: %+v", zero)
	}

	// Negative / NaN blur clamps to zero.
	if f := BackdropBlur(-4); !f.IsZero() || f.BlurRadius() != 0 {
		t.Fatalf("BackdropBlur(-4) = %+v, want zero", f)
	}
	if f := BackdropBlur(float32(math.NaN())); !f.IsZero() || f.BlurRadius() != 0 {
		t.Fatalf("BackdropBlur(NaN) = %+v, want zero", f)
	}

	// Identity no-op matrices stay zero.
	if f := BackdropBrightness(1); !f.IsZero() || f.HasMatrix() {
		t.Fatalf("BackdropBrightness(1) should be zero: %+v", f)
	}
	if f := BackdropInvert(1).Invert(1); !f.IsZero() || f.HasMatrix() {
		t.Fatalf("double Invert(1) should cancel to identity: %+v", f)
	}

	// Constructors and chained composition match blend.Matrix.Then order.
	cases := []struct {
		name string
		got  BackdropFilter
		want blend.Matrix
	}{
		{"brightness", BackdropBrightness(1.2), blend.Brightness(1.2)},
		{"contrast", BackdropContrast(0.8), blend.Contrast(0.8)},
		{"grayscale", BackdropGrayscale(0.6), blend.Grayscale(0.6)},
		{"saturate", BackdropSaturate(1.5), blend.Saturate(1.5)},
		{"invert", BackdropInvert(0.75), blend.Invert(0.75)},
		{"sepia", BackdropSepia(0.9), blend.Sepia(0.9)},
		{"hue-rotate", BackdropHueRotate(90), blend.HueRotate(90)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if !tc.got.HasMatrix() || tc.got.IsZero() {
				t.Fatalf("%s should have matrix and not be zero", tc.name)
			}
			if !matricesNear(tc.got.Matrix(), tc.want, 1e-6) {
				t.Errorf("matrix = %v, want %v", tc.got.Matrix(), tc.want)
			}
		})
	}

	chained := BackdropFilter{}.Blur(12).Brightness(1.05).Saturate(1.4).Contrast(1.1)
	wantMatrix := blend.Brightness(1.05).Then(blend.Saturate(1.4)).Then(blend.Contrast(1.1))
	if chained.BlurRadius() != 12 || !chained.HasMatrix() || !matricesNear(chained.Matrix(), wantMatrix, 1e-6) {
		t.Fatalf("chained = %+v, want blur=12 matrix=%v", chained, wantMatrix)
	}

	// Style wiring: Opt, Merge, Apply, Equal, AffectsPaint, MarshalJSON.
	s := S().BackdropFilter(chained).MixBlendMode(BlendScreen)
	if !s.BackdropFilterOpt().IsSet() || !s.BackdropFilterOpt().Value().Equal(chained) {
		t.Fatalf("BackdropFilterOpt mismatch: %+v", s.BackdropFilterOpt())
	}
	if !s.Equal(S().BackdropFilter(chained).MixBlendMode(BlendScreen)) {
		t.Fatal("identical BackdropFilter styles must compare equal")
	}
	if s.Equal(S().BackdropFilter(BackdropBlur(4)).MixBlendMode(BlendScreen)) {
		t.Fatal("distinct BackdropFilter styles must not compare equal")
	}
	if merged := s.Merge(S().BackdropFilter(BackdropBlur(0))); !merged.BackdropFilterOpt().Value().IsZero() {
		t.Fatalf("Merge failed to override BackdropFilter with zero: %+v", merged.BackdropFilterOpt())
	}

	c1 := s.Apply(DefaultStyle())
	c2 := S().BackdropFilter(BackdropBlur(6)).Apply(DefaultStyle())
	cZero := S().BackdropFilter(BackdropFilter{}).Apply(DefaultStyle())
	if got, ok := c1.BackdropFilter.Get(); !ok || !got.Equal(chained) {
		t.Fatalf("Apply did not populate BackdropFilter: %+v", c1.BackdropFilter)
	}
	if cZero.BackdropFilter.IsSet() {
		t.Fatalf("zero BackdropFilter should apply as nil, got %+v", cZero.BackdropFilter)
	}
	if !c1.AffectsPaint(&c2) || !c1.AffectsPaint(&cZero) {
		t.Fatal("changing BackdropFilter must report AffectsPaint = true")
	}
	if c1.AffectsLayout(&c2) {
		t.Fatal("changing BackdropFilter must not report AffectsLayout = true")
	}

	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatalf("MarshalJSON: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("UnmarshalJSON: %v", err)
	}
	if m["MixBlendMode"] != "screen" {
		t.Errorf("MixBlendMode JSON = %v, want screen", m["MixBlendMode"])
	}
	bfMap, ok := m["BackdropFilter"].(map[string]any)
	if !ok || bfMap["BlurRadius"] != float64(12) {
		t.Errorf("BackdropFilter JSON = %v, want BlurRadius 12", m["BackdropFilter"])
	}
	if _, hasMatrix := bfMap["Matrix"]; !hasMatrix {
		t.Errorf("BackdropFilter JSON missing Matrix: %v", bfMap)
	}
}
