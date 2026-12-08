package style

import (
	"encoding/json"
	"testing"

	"github.com/masterkeysrd/kite/core/geom"
)

func TestMediaQueryCombinatorsAndMediaFunc(t *testing.T) {
	if !Q().Dark().MatchesContext(MediaContext{ColorScheme: ColorSchemeDark}) {
		t.Error("Q().Dark() should match ColorSchemeDark")
	}
	if !Q().Light().MatchesContext(MediaContext{ColorScheme: ColorSchemeLight}) {
		t.Error("Q().Light() should match ColorSchemeLight")
	}
	if !Q().Portrait().Matches(geom.Size{Width: 40, Height: 60}) {
		t.Error("Q().Portrait() should match 40x60")
	}
	if Q().Portrait().Matches(geom.Size{Width: 60, Height: 60}) {
		t.Error("Q().Portrait() should not match square 60x60")
	}
	if !Q().Landscape().Matches(geom.Size{Width: 80, Height: 24}) {
		t.Error("Q().Landscape() should match 80x24")
	}

	inlineOr := Q().MaxWidth(60).Or().MaxHeight(20)
	explicitOr := Q().MaxWidth(60).Or(Q().MaxHeight(20))
	if !inlineOr.Equal(explicitOr) {
		t.Fatalf("inline Or (%q) should equal explicit Or (%q)", inlineOr, explicitOr)
	}
	if inlineOr.String() != "(max-width: 60), (max-height: 20)" {
		t.Errorf("inlineOr.String() = %q", inlineOr.String())
	}

	// Branch immutability after Or()
	baseOr := Q().MaxWidth(60).Or().MaxHeight(20)
	orDark := baseOr.Dark()
	orLight := baseOr.Light()
	if !orDark.MatchesContext(MediaContext{Viewport: geom.Size{Width: 100, Height: 15}, ColorScheme: ColorSchemeDark}) {
		t.Error("orDark should match 100x15 dark")
	}
	if orDark.MatchesContext(MediaContext{Viewport: geom.Size{Width: 100, Height: 15}, ColorScheme: ColorSchemeLight}) {
		t.Error("orDark should not match 100x15 light")
	}
	if !orLight.MatchesContext(MediaContext{Viewport: geom.Size{Width: 100, Height: 15}, ColorScheme: ColorSchemeLight}) {
		t.Error("orLight should match 100x15 light")
	}
	if !baseOr.MatchesContext(MediaContext{Viewport: geom.Size{Width: 100, Height: 15}, ColorScheme: ColorSchemeUnknown}) {
		t.Error("baseOr must remain unmutated")
	}

	// And() distribution over Or() + conflict
	dist := Q().MaxWidth(60).Or().MaxHeight(20).And(Q().Dark())
	if !dist.MatchesContext(MediaContext{Viewport: geom.Size{Width: 50, Height: 40}, ColorScheme: ColorSchemeDark}) {
		t.Error("dist should match narrow dark")
	}
	if dist.MatchesContext(MediaContext{Viewport: geom.Size{Width: 50, Height: 40}, ColorScheme: ColorSchemeLight}) {
		t.Error("dist should reject narrow light")
	}
	if Q().Dark().And(Q().Light()).MatchesContext(MediaContext{ColorScheme: ColorSchemeDark}) {
		t.Error("Dark AND Light must never match")
	}

	// Not() exact negation invariant
	notQueries := []MediaQuery{
		Q().Dark(),
		Q().MinWidth(80).Dark(),
		Q().MaxWidth(60).Or().MaxHeight(20),
		Q().MinWidth(80).And(Q().Dark().Not()),
	}
	contexts := []MediaContext{
		{Viewport: geom.Size{Width: 50, Height: 40}, ColorScheme: ColorSchemeLight},
		{Viewport: geom.Size{Width: 50, Height: 15}, ColorScheme: ColorSchemeDark},
		{Viewport: geom.Size{Width: 100, Height: 15}, ColorScheme: ColorSchemeLight},
		{Viewport: geom.Size{Width: 100, Height: 40}, ColorScheme: ColorSchemeDark},
	}
	for _, q := range notQueries {
		nq := q.Not()
		nnq := nq.Not()
		for _, ctx := range contexts {
			want := !q.MatchesContext(ctx)
			if got := nq.MatchesContext(ctx); got != want {
				t.Errorf("(%s).Not().MatchesContext(%+v) = %v, want %v", q, ctx, got, want)
			}
			if got := nnq.MatchesContext(ctx); got != q.MatchesContext(ctx) {
				t.Errorf("(%s).Not().Not().MatchesContext(%+v) = %v, want %v", q, ctx, got, q.MatchesContext(ctx))
			}
		}
	}

	// MediaFunc matches Media and marshals under "Media"
	viaVal := S().Padding(1).Media(Q().MinWidth(80).Dark(), S().Padding(3).Bold(true))
	viaFn := S().Padding(1).MediaFunc(Q().MinWidth(80).Dark(), func(s Style) Style {
		return s.Padding(3).Bold(true)
	})
	if !viaVal.Equal(viaFn) {
		t.Error("MediaFunc should produce a Style equal to Media")
	}
	if !S().Padding(1).MediaFunc(Q().Dark(), nil).Equal(S().Padding(1)) {
		t.Error("MediaFunc with nil callback should be a no-op")
	}

	raw, err := json.Marshal(viaFn)
	if err != nil {
		t.Fatalf("Marshal with Media: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("Unmarshal with Media: %v", err)
	}
	mediaList, ok := m["Media"].([]any)
	if !ok || len(mediaList) != 1 {
		t.Fatalf("expected 1 Media rule in JSON, got %v", m["Media"])
	}
	entry := mediaList[0].(map[string]any)
	if entry["Query"] != "(min-width: 80) and (prefers-color-scheme: dark)" {
		t.Errorf("Query = %v", entry["Query"])
	}
}
