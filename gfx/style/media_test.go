package style

import (
	"encoding/json"
	"testing"

	"github.com/masterkeysrd/kite/core/geom"
)

func TestMediaQueryMatchesContext(t *testing.T) {
	tests := []struct {
		name  string
		query MediaQuery
		ctx   MediaContext
		want  bool
	}{
		{
			name:  "empty query matches any context",
			query: Q(),
			ctx:   MediaContext{Viewport: geom.Size{Width: 320, Height: 240}, ColorScheme: ColorSchemeDark},
			want:  true,
		},
		{
			name:  "min-width exact boundary matches",
			query: Q().MinWidth(640),
			ctx:   MediaContext{Viewport: geom.Size{Width: 640, Height: 480}},
			want:  true,
		},
		{
			name:  "min-width below boundary fails",
			query: Q().MinWidth(640),
			ctx:   MediaContext{Viewport: geom.Size{Width: 639.5, Height: 480}},
			want:  false,
		},
		{
			name:  "max-width exact boundary matches",
			query: Q().MaxWidth(640),
			ctx:   MediaContext{Viewport: geom.Size{Width: 640, Height: 480}},
			want:  true,
		},
		{
			name:  "max-width above boundary fails",
			query: Q().MaxWidth(640),
			ctx:   MediaContext{Viewport: geom.Size{Width: 640.5, Height: 480}},
			want:  false,
		},
		{
			name:  "min-height and max-height range matches",
			query: Q().MinHeight(400).MaxHeight(800),
			ctx:   MediaContext{Viewport: geom.Size{Width: 1000, Height: 600}},
			want:  true,
		},
		{
			name:  "min-height fails below threshold",
			query: Q().MinHeight(400),
			ctx:   MediaContext{Viewport: geom.Size{Width: 1000, Height: 399}},
			want:  false,
		},
		{
			name:  "max-height fails above threshold",
			query: Q().MaxHeight(800),
			ctx:   MediaContext{Viewport: geom.Size{Width: 1000, Height: 801}},
			want:  false,
		},
		{
			name:  "color-scheme dark matches dark",
			query: Q().ColorScheme(ColorSchemeDark),
			ctx:   MediaContext{Viewport: geom.Size{Width: 800, Height: 600}, ColorScheme: ColorSchemeDark},
			want:  true,
		},
		{
			name:  "color-scheme dark rejects light",
			query: Q().ColorScheme(ColorSchemeDark),
			ctx:   MediaContext{Viewport: geom.Size{Width: 800, Height: 600}, ColorScheme: ColorSchemeLight},
			want:  false,
		},
		{
			name:  "color-scheme dark rejects unknown",
			query: Q().ColorScheme(ColorSchemeDark),
			ctx:   MediaContext{Viewport: geom.Size{Width: 800, Height: 600}, ColorScheme: ColorSchemeUnknown},
			want:  false,
		},
		{
			name:  "combined width range and color scheme matches",
			query: Q().MinWidth(600).MaxWidth(1024).ColorScheme(ColorSchemeLight),
			ctx:   MediaContext{Viewport: geom.Size{Width: 768, Height: 600}, ColorScheme: ColorSchemeLight},
			want:  true,
		},
		{
			name:  "combined width range fails when scheme differs",
			query: Q().MinWidth(600).MaxWidth(1024).ColorScheme(ColorSchemeLight),
			ctx:   MediaContext{Viewport: geom.Size{Width: 768, Height: 600}, ColorScheme: ColorSchemeDark},
			want:  false,
		},
		{
			name:  "non-positive constraints are unconstrained",
			query: Q().MinWidth(-10).MaxWidth(0).MinHeight(-5).MaxHeight(0),
			ctx:   MediaContext{Viewport: geom.Size{Width: 100, Height: 50}},
			want:  true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.query.MatchesContext(tc.ctx); got != tc.want {
				t.Errorf("MatchesContext(%+v) = %v, want %v", tc.ctx, got, tc.want)
			}
		})
	}

	if Q().ColorScheme(ColorSchemeDark).Matches(geom.Size{Width: 800, Height: 600}) {
		t.Error("Matches(viewport) must not match a query that requires a color scheme")
	}
	if !Q().MinWidth(600).Matches(geom.Size{Width: 800, Height: 600}) {
		t.Error("Matches(viewport) should match a viewport-only query")
	}
}

func TestMediaQueryString(t *testing.T) {
	tests := []struct {
		query MediaQuery
		want  string
	}{
		{Q(), "all"},
		{Q().MinWidth(640), "(min-width: 640px)"},
		{Q().MinWidth(640).MaxWidth(1024), "(min-width: 640px) and (max-width: 1024px)"},
		{Q().MinHeight(400).MaxHeight(900), "(min-height: 400px) and (max-height: 900px)"},
		{Q().ColorScheme(ColorSchemeDark), "(prefers-color-scheme: dark)"},
		{
			Q().MinWidth(768).ColorScheme(ColorSchemeLight),
			"(min-width: 768px) and (prefers-color-scheme: light)",
		},
	}
	for _, tc := range tests {
		if got := tc.query.String(); got != tc.want {
			t.Errorf("String() = %q, want %q", got, tc.want)
		}
	}
}

func TestStyleMediaEvaluationAndCascade(t *testing.T) {
	hoverLight := S().Background(Hex("#eef2f6"))
	hoverDark := S().Background(Hex("#1e293b"))

	panel := S().
		FlexDirection(FlexColumn).
		Padding(8).
		Background(White).
		Hover(&hoverLight).
		Media(Q().MinWidth(640), S().
			FlexDirection(FlexRow).
			Padding(16)).
		Media(Q().MinWidth(1024), S().
			Padding(24)).
		Media(Q().ColorScheme(ColorSchemeDark), S().
			Background(Hex("#0f172a")).
			Hover(&hoverDark))

	if !panel.HasMediaRules() {
		t.Fatal("expected HasMediaRules() == true")
	}
	rules, ok := panel.MediaOpt().Get()
	if !ok || len(rules) != 3 {
		t.Fatalf("MediaOpt() = (%d rules, %v), want (3, true)", len(rules), ok)
	}
	if S().HasMediaRules() || S().MediaOpt().IsSet() {
		t.Fatal("empty style must not report media rules")
	}

	tests := []struct {
		name        string
		ctx         MediaContext
		wantDir     FlexDirection
		wantPad     float32
		wantBg      Color
		wantHoverBg Color
	}{
		{
			name:        "narrow light",
			ctx:         MediaContext{Viewport: geom.Size{Width: 480, Height: 600}, ColorScheme: ColorSchemeLight},
			wantDir:     FlexColumn,
			wantPad:     8,
			wantBg:      White,
			wantHoverBg: Hex("#eef2f6"),
		},
		{
			name:        "medium light",
			ctx:         MediaContext{Viewport: geom.Size{Width: 800, Height: 600}, ColorScheme: ColorSchemeLight},
			wantDir:     FlexRow,
			wantPad:     16,
			wantBg:      White,
			wantHoverBg: Hex("#eef2f6"),
		},
		{
			name:        "wide dark overrides earlier breakpoints and hover",
			ctx:         MediaContext{Viewport: geom.Size{Width: 1280, Height: 720}, ColorScheme: ColorSchemeDark},
			wantDir:     FlexRow,
			wantPad:     24,
			wantBg:      Hex("#0f172a"),
			wantHoverBg: Hex("#1e293b"),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			evaluated := panel.EvaluateMediaContext(tc.ctx)
			if evaluated.HasMediaRules() {
				t.Fatal("EvaluateMediaContext must strip media rules from result")
			}
			c := evaluated.Apply(DefaultStyle())
			if c.FlexDirection != tc.wantDir {
				t.Errorf("FlexDirection = %v, want %v", c.FlexDirection, tc.wantDir)
			}
			if c.Padding != EdgesAll(tc.wantPad) {
				t.Errorf("Padding = %v, want %v", c.Padding, EdgesAll(tc.wantPad))
			}
			if c.Background != tc.wantBg {
				t.Errorf("Background = %v, want %v", c.Background, tc.wantBg)
			}
			hv := evaluated.HoverOpt().Value()
			if hv == nil || hv.BackgroundOpt().Value() != tc.wantHoverBg {
				t.Errorf("Hover background = %v, want %v", hv, tc.wantHoverBg)
			}
		})
	}

	// Ensure EvaluateMediaContext did not mutate receiver.
	if !panel.HasMediaRules() || len(panel.MediaOpt().Value()) != 3 {
		t.Fatal("EvaluateMediaContext mutated original Style")
	}
}

func TestStyleMediaNestedAndBranchImmutability(t *testing.T) {
	base := S().Padding(8).Media(Q().MinWidth(600), S().Padding(16))
	branchA := base.Media(Q().MinWidth(900), S().Padding(24))
	branchB := base.Media(Q().MinWidth(900), S().Padding(32))

	wide := geom.Size{Width: 1000, Height: 600}
	if got := branchA.EvaluateMedia(wide).Apply(DefaultStyle()).Padding; got != EdgesAll(24) {
		t.Errorf("branchA padding = %v, want 24", got)
	}
	if got := branchB.EvaluateMedia(wide).Apply(DefaultStyle()).Padding; got != EdgesAll(32) {
		t.Errorf("branchB padding = %v, want 32", got)
	}
	if got := base.EvaluateMedia(wide).Apply(DefaultStyle()).Padding; got != EdgesAll(16) {
		t.Errorf("base padding = %v, want 16", got)
	}

	nested := S().
		Background(White).
		Media(Q().MinWidth(600), S().
			Padding(16).
			Media(Q().ColorScheme(ColorSchemeDark), S().Background(Black)))

	cDark := nested.EvaluateMediaContext(MediaContext{
		Viewport:    geom.Size{Width: 800, Height: 600},
		ColorScheme: ColorSchemeDark,
	}).Apply(DefaultStyle())
	if cDark.Padding != EdgesAll(16) || cDark.Background != Black {
		t.Errorf("nested wide dark = (pad=%v, bg=%v), want (16, black)", cDark.Padding, cDark.Background)
	}

	cNarrowDark := nested.EvaluateMediaContext(MediaContext{
		Viewport:    geom.Size{Width: 400, Height: 600},
		ColorScheme: ColorSchemeDark,
	}).Apply(DefaultStyle())
	if cNarrowDark.Padding != EdgesAll(0) || cNarrowDark.Background != White {
		t.Errorf("nested narrow dark = (pad=%v, bg=%v), want (0, white)", cNarrowDark.Padding, cNarrowDark.Background)
	}
}

func TestStyleMediaMergeAndEqual(t *testing.T) {
	a := S().Padding(8).Media(Q().MinWidth(600), S().Padding(16))
	b := S().Media(Q().MinWidth(900), S().Padding(24))
	merged := a.Merge(b)

	if len(merged.MediaOpt().Value()) != 2 {
		t.Fatalf("merged rules = %d, want 2", len(merged.MediaOpt().Value()))
	}
	if got := merged.EvaluateMedia(geom.Size{Width: 960}).Apply(DefaultStyle()).Padding; got != EdgesAll(24) {
		t.Errorf("merged evaluated padding = %v, want 24", got)
	}

	aCopy := S().Padding(8).Media(Q().MinWidth(600), S().Padding(16))
	aDiffQuery := S().Padding(8).Media(Q().MinWidth(640), S().Padding(16))
	aDiffStyle := S().Padding(8).Media(Q().MinWidth(600), S().Padding(20))

	if !a.Equal(aCopy) {
		t.Error("identical styles with media rules should be Equal")
	}
	if a.Equal(aDiffQuery) {
		t.Error("styles with different media queries should not be Equal")
	}
	if a.Equal(aDiffStyle) {
		t.Error("styles with different media rule styles should not be Equal")
	}
	if a.Equal(S().Padding(8)) {
		t.Error("style with media rule should not equal style without media rule")
	}
}

func TestStyleMarshalJSON_MediaRules(t *testing.T) {
	plain, err := json.Marshal(S().Padding(8))
	if err != nil {
		t.Fatalf("Marshal plain: %v", err)
	}
	var pm map[string]any
	if err := json.Unmarshal(plain, &pm); err != nil {
		t.Fatalf("Unmarshal plain: %v", err)
	}
	if _, exists := pm["Media"]; exists {
		t.Fatalf("plain style should omit Media key, got %v", pm)
	}

	s := S().
		FlexDirection(FlexColumn).
		Media(Q().MinWidth(640), S().FlexDirection(FlexRow)).
		Media(Q().ColorScheme(ColorSchemeDark), S().Background(Hex("#0f172a")))

	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatalf("Marshal with Media: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("Unmarshal with Media: %v", err)
	}
	mediaList, ok := m["Media"].([]any)
	if !ok || len(mediaList) != 2 {
		t.Fatalf("expected 2 Media rules in JSON, got %v", m["Media"])
	}
	first := mediaList[0].(map[string]any)
	if first["Query"] != "(min-width: 640px)" {
		t.Errorf("first Query = %v, want (min-width: 640px)", first["Query"])
	}
	second := mediaList[1].(map[string]any)
	if second["Query"] != "(prefers-color-scheme: dark)" {
		t.Errorf("second Query = %v, want (prefers-color-scheme: dark)", second["Query"])
	}
}

func TestMediaQueryCombinatorsAndMediaFunc(t *testing.T) {
	// Dark / Light / Portrait / Landscape shorthands
	if !Q().Dark().MatchesContext(MediaContext{ColorScheme: ColorSchemeDark}) {
		t.Error("Q().Dark() should match ColorSchemeDark")
	}
	if !Q().Light().MatchesContext(MediaContext{ColorScheme: ColorSchemeLight}) {
		t.Error("Q().Light() should match ColorSchemeLight")
	}
	if !Q().Portrait().Matches(geom.Size{Width: 400, Height: 800}) {
		t.Error("Q().Portrait() should match 400x800")
	}
	if Q().Portrait().Matches(geom.Size{Width: 800, Height: 800}) {
		t.Error("Q().Portrait() should not match square 800x800")
	}
	if !Q().Landscape().Matches(geom.Size{Width: 800, Height: 600}) {
		t.Error("Q().Landscape() should match 800x600")
	}
	if !Q().Landscape().Matches(geom.Size{Width: 800, Height: 800}) {
		t.Error("Q().Landscape() should match square 800x800")
	}

	// Inline Or() and explicit Or(other)
	inlineOr := Q().MaxWidth(640).Or().MaxHeight(480)
	explicitOr := Q().MaxWidth(640).Or(Q().MaxHeight(480))
	if !inlineOr.Equal(explicitOr) {
		t.Fatalf("inline Or (%q) should equal explicit Or (%q)", inlineOr, explicitOr)
	}
	if inlineOr.String() != "(max-width: 640px), (max-height: 480px)" {
		t.Errorf("inlineOr.String() = %q", inlineOr.String())
	}

	// Branch immutability when chaining after Or()
	baseOr := Q().MaxWidth(640).Or().MaxHeight(480)
	orDark := baseOr.Dark()
	orLight := baseOr.Light()
	if !orDark.MatchesContext(MediaContext{Viewport: geom.Size{Width: 900, Height: 400}, ColorScheme: ColorSchemeDark}) {
		t.Error("orDark should match 900x400 dark")
	}
	if orDark.MatchesContext(MediaContext{Viewport: geom.Size{Width: 900, Height: 400}, ColorScheme: ColorSchemeLight}) {
		t.Error("orDark should not match 900x400 light")
	}
	if !orLight.MatchesContext(MediaContext{Viewport: geom.Size{Width: 900, Height: 400}, ColorScheme: ColorSchemeLight}) {
		t.Error("orLight should match 900x400 light")
	}
	if !baseOr.MatchesContext(MediaContext{Viewport: geom.Size{Width: 900, Height: 400}, ColorScheme: ColorSchemeUnknown}) {
		t.Error("baseOr must remain unmutated")
	}

	// And() distribution over Or() + conflict handling
	dist := Q().MaxWidth(640).Or().MaxHeight(480).And(Q().Dark())
	if !dist.MatchesContext(MediaContext{Viewport: geom.Size{Width: 500, Height: 900}, ColorScheme: ColorSchemeDark}) {
		t.Error("dist should match narrow dark")
	}
	if dist.MatchesContext(MediaContext{Viewport: geom.Size{Width: 500, Height: 900}, ColorScheme: ColorSchemeLight}) {
		t.Error("dist should reject narrow light")
	}
	if Q().Dark().And(Q().Light()).MatchesContext(MediaContext{ColorScheme: ColorSchemeDark}) {
		t.Error("Dark AND Light must never match")
	}

	// Not() exact negation invariant across single, And, and Or queries
	notQueries := []MediaQuery{
		Q().Dark(),
		Q().MinWidth(760).Dark(),
		Q().MaxWidth(640).Or().MaxHeight(480),
		Q().MinWidth(760).And(Q().Dark().Not()),
	}
	contexts := []MediaContext{
		{Viewport: geom.Size{Width: 500, Height: 900}, ColorScheme: ColorSchemeLight},
		{Viewport: geom.Size{Width: 500, Height: 400}, ColorScheme: ColorSchemeDark},
		{Viewport: geom.Size{Width: 900, Height: 400}, ColorScheme: ColorSchemeLight},
		{Viewport: geom.Size{Width: 900, Height: 900}, ColorScheme: ColorSchemeDark},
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

	// MediaFunc produces identical MediaRule to Media
	viaVal := S().Padding(8).Media(Q().MinWidth(760).Dark(), S().Padding(16).FlexDirection(FlexRow))
	viaFn := S().Padding(8).MediaFunc(Q().MinWidth(760).Dark(), func(s Style) Style {
		return s.Padding(16).FlexDirection(FlexRow)
	})
	if !viaVal.Equal(viaFn) {
		t.Error("MediaFunc should produce a Style equal to Media")
	}
	if !S().Padding(8).MediaFunc(Q().Dark(), nil).Equal(S().Padding(8)) {
		t.Error("MediaFunc with nil callback should be a no-op")
	}
}

func TestMediaQuery_Backdrop(t *testing.T) {
	anyActive := Q().Backdrop()
	for _, b := range []Backdrop{BackdropOpaque, BackdropTransparent} {
		if anyActive.MatchesContext(MediaContext{Backdrop: b}) {
			t.Errorf("Q().Backdrop() should match materials only, not %v", b)
		}
	}
	for _, b := range []Backdrop{BackdropPanel, BackdropWindow, BackdropSidebar} {
		if !anyActive.MatchesContext(MediaContext{Backdrop: b}) {
			t.Errorf("Q().Backdrop() should match %v", b)
		}
	}
	onlyTransparent := Q().Backdrop(BackdropTransparent)
	if !onlyTransparent.MatchesContext(MediaContext{Backdrop: BackdropTransparent}) ||
		onlyTransparent.MatchesContext(MediaContext{Backdrop: BackdropWindow}) {
		t.Error("Q().Backdrop(Transparent) should match only BackdropTransparent")
	}
	if got := onlyTransparent.String(); got != "(backdrop: transparent)" {
		t.Errorf("Q().Backdrop(Transparent).String() = %q", got)
	}
	if got := anyActive.String(); got != "(backdrop)" {
		t.Errorf("Q().Backdrop().String() = %q, want %q", got, "(backdrop)")
	}

	winOrPanel := Q().Backdrop(BackdropWindow, BackdropPanel)
	if !winOrPanel.MatchesContext(MediaContext{Backdrop: BackdropWindow}) ||
		!winOrPanel.MatchesContext(MediaContext{Backdrop: BackdropPanel}) {
		t.Error("Q().Backdrop(Window, Panel) should match Window and Panel")
	}
	if winOrPanel.MatchesContext(MediaContext{Backdrop: BackdropSidebar}) ||
		winOrPanel.MatchesContext(MediaContext{Backdrop: BackdropOpaque}) {
		t.Error("Q().Backdrop(Window, Panel) should not match Sidebar or Opaque")
	}
	if got := winOrPanel.String(); got != "(backdrop: panel | window)" {
		t.Errorf("winOrPanel.String() = %q, want %q", got, "(backdrop: panel | window)")
	}

	// Intersection via And.
	onlyWindow := winOrPanel.And(Q().Backdrop(BackdropWindow, BackdropSidebar))
	if !onlyWindow.MatchesContext(MediaContext{Backdrop: BackdropWindow}) {
		t.Error("intersected backdrop query should match Window")
	}
	if onlyWindow.MatchesContext(MediaContext{Backdrop: BackdropPanel}) ||
		onlyWindow.MatchesContext(MediaContext{Backdrop: BackdropSidebar}) {
		t.Error("intersected backdrop query should match only Window")
	}

	// Disjoint intersection never matches.
	disjoint := Q().Backdrop(BackdropWindow).And(Q().Backdrop(BackdropSidebar))
	for _, b := range []Backdrop{
		BackdropOpaque, BackdropTransparent, BackdropPanel, BackdropWindow, BackdropSidebar,
	} {
		if disjoint.MatchesContext(MediaContext{Backdrop: b}) {
			t.Errorf("disjoint backdrop query should not match %v", b)
		}
	}

	// Composed with Dark() and Not().
	darkGlass := Q().Dark().Backdrop(BackdropWindow)
	if !darkGlass.MatchesContext(MediaContext{ColorScheme: ColorSchemeDark, Backdrop: BackdropWindow}) {
		t.Error("Q().Dark().Backdrop(Window) should match dark + window")
	}
	if darkGlass.MatchesContext(MediaContext{ColorScheme: ColorSchemeLight, Backdrop: BackdropWindow}) {
		t.Error("Q().Dark().Backdrop(Window) should not match light + window")
	}
	noBackdrop := Q().Backdrop().Not()
	if !noBackdrop.MatchesContext(MediaContext{Backdrop: BackdropOpaque}) ||
		noBackdrop.MatchesContext(MediaContext{Backdrop: BackdropSidebar}) {
		t.Error("Q().Backdrop().Not() should match only BackdropOpaque")
	}

	// Unknown kind matches nothing rather than acting unconstrained.
	if Q().Backdrop(Backdrop(99)).MatchesContext(MediaContext{Backdrop: BackdropWindow}) {
		t.Error("unknown backdrop kind must not match")
	}

	// Style evaluation: Sidebar keeps main pane opaque while Window makes it transparent.
	pane := S().
		Background(Hex("#f1f5f9")).
		Media(Q().Dark(), S().Background(Hex("#0f172a"))).
		Media(Q().Backdrop(BackdropWindow, BackdropPanel), S().Background(Transparent))

	if got := pane.EvaluateMediaContext(MediaContext{ColorScheme: ColorSchemeDark, Backdrop: BackdropSidebar}).Apply(DefaultStyle()).Background; got != Hex("#0f172a") {
		t.Errorf("pane under dark + sidebar = %v, want opaque dark", got)
	}
	if got := pane.EvaluateMediaContext(MediaContext{ColorScheme: ColorSchemeDark, Backdrop: BackdropWindow}).Apply(DefaultStyle()).Background; got != Transparent {
		t.Errorf("pane under dark + window = %v, want transparent", got)
	}
}

func TestMediaQuery_ReducedTransparency(t *testing.T) {
	reduceCtx := MediaContext{Viewport: geom.Size{Width: 800, Height: 600}, ReducedTransparency: true}
	noPrefCtx := MediaContext{Viewport: geom.Size{Width: 800, Height: 600}}

	q := Q().ReducedTransparency()
	if !q.MatchesContext(reduceCtx) {
		t.Error("Q().ReducedTransparency() should match ReducedTransparency=true")
	}
	if q.MatchesContext(noPrefCtx) {
		t.Error("Q().ReducedTransparency() should not match ReducedTransparency=false")
	}
	nq := q.Not()
	if !nq.MatchesContext(noPrefCtx) {
		t.Error("Q().ReducedTransparency().Not() should match ReducedTransparency=false")
	}
	if nq.MatchesContext(reduceCtx) {
		t.Error("Q().ReducedTransparency().Not() should not match ReducedTransparency=true")
	}
	if got := q.String(); got != "(prefers-reduced-transparency: reduce)" {
		t.Errorf("q.String() = %q, want %q", got, "(prefers-reduced-transparency: reduce)")
	}
	if got := nq.String(); got != "not (prefers-reduced-transparency: reduce)" {
		t.Errorf("nq.String() = %q, want %q", got, "not (prefers-reduced-transparency: reduce)")
	}

	// Chained with Dark().
	darkReduce := Q().Dark().ReducedTransparency()
	if !darkReduce.MatchesContext(MediaContext{ColorScheme: ColorSchemeDark, ReducedTransparency: true}) {
		t.Error("Dark().ReducedTransparency() should match dark + reduce")
	}
	if darkReduce.MatchesContext(MediaContext{ColorScheme: ColorSchemeLight, ReducedTransparency: true}) {
		t.Error("Dark().ReducedTransparency() should not match light + reduce")
	}
	if got := darkReduce.String(); got != "(prefers-color-scheme: dark) and (prefers-reduced-transparency: reduce)" {
		t.Errorf("darkReduce.String() = %q", got)
	}

	// And() merging.
	merged := Q().MinWidth(600).And(Q().ReducedTransparency())
	if !merged.MatchesContext(reduceCtx) {
		t.Error("MinWidth(600).And(ReducedTransparency()) should match 800x600 reduce")
	}
	if got := merged.String(); got != "(min-width: 600px) and (prefers-reduced-transparency: reduce)" {
		t.Errorf("merged.String() = %q", got)
	}
	conflict := Q().ReducedTransparency().And(Q().ReducedTransparency().Not())
	if conflict.MatchesContext(reduceCtx) || conflict.MatchesContext(noPrefCtx) {
		t.Error("ReducedTransparency AND Not(ReducedTransparency) must never match")
	}

	// Or() branches.
	orQ := Q().Dark().Or().ReducedTransparency()
	if !orQ.MatchesContext(MediaContext{ColorScheme: ColorSchemeDark}) {
		t.Error("or branch 1 should match dark")
	}
	if !orQ.MatchesContext(reduceCtx) {
		t.Error("or branch 2 should match reduce")
	}
	if orQ.MatchesContext(MediaContext{ColorScheme: ColorSchemeLight}) {
		t.Error("or query should not match light without reduce")
	}

	// Equal distinguishes reduced-transparency constraints.
	if !q.Equal(Q().ReducedTransparency()) {
		t.Error("identical reduced-transparency queries should be Equal")
	}
	if q.Equal(Q()) || q.Equal(nq) {
		t.Error("reduced-transparency queries must differ from unconstrained and negated queries")
	}

	// Style evaluation: translucent background under reduce.
	pane := S().
		Background(Hex("#f1f5f9")).
		Media(Q().ReducedTransparency(), S().Background(White))
	if got := pane.EvaluateMediaContext(reduceCtx).Apply(DefaultStyle()).Background; got != White {
		t.Errorf("pane under reduce = %v, want opaque white", got)
	}
	if got := pane.EvaluateMediaContext(noPrefCtx).Apply(DefaultStyle()).Background; got != Hex("#f1f5f9") {
		t.Errorf("pane without reduce = %v, want base color", got)
	}
}

func BenchmarkStyle_EvaluateMediaContext(b *testing.B) {
	panel := S().
		FlexDirection(FlexColumn).
		Padding(8).
		Media(Q().ColorScheme(ColorSchemeDark), S().Background(Hex("#0f172a"))).
		Media(Q().MinWidth(640).ColorScheme(ColorSchemeLight), S().FlexDirection(FlexRow).Padding(16))
	ctx := MediaContext{Viewport: geom.Size{Width: 960, Height: 680}, ColorScheme: ColorSchemeLight}

	b.ReportAllocs()
	for b.Loop() {
		_ = panel.EvaluateMediaContext(ctx)
	}
}

func BenchmarkStyle_EvaluateMediaContext_NoRules(b *testing.B) {
	panel := S().FlexDirection(FlexColumn).Padding(8)
	ctx := MediaContext{Viewport: geom.Size{Width: 960, Height: 680}, ColorScheme: ColorSchemeLight}

	b.ReportAllocs()
	for b.Loop() {
		_ = panel.EvaluateMediaContext(ctx)
	}
}

func BenchmarkStyleMarshalJSON_WithMedia(b *testing.B) {
	s := S().
		FlexDirection(FlexColumn).
		Media(Q().MinWidth(640), S().FlexDirection(FlexRow)).
		Media(Q().ColorScheme(ColorSchemeDark), S().Background(Hex("#0f172a")))
	b.ReportAllocs()
	for b.Loop() {
		if _, err := json.Marshal(s); err != nil {
			b.Fatal(err)
		}
	}
}
