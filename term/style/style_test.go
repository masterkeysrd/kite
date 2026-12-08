package style

import (
	"encoding/json"
	"image/color"
	"testing"

	"github.com/masterkeysrd/kite/core/geom"
)

func TestStyle_ScrollbarCascade(t *testing.T) {
	base := S().ScrollbarY(true).ScrollbarThumb('+', color.White)
	override := S().ScrollbarX(true).ScrollbarTrack('.', color.Black)

	sb := base.Merge(override).ScrollbarOpt().Value()
	if !sb.Y.UnwrapOr(false) {
		t.Error("expected Y to be true")
	}
	if !sb.X.UnwrapOr(false) {
		t.Error("expected X to be true")
	}
	if sb.ThumbGlyph.Value() != '+' {
		t.Errorf("expected ThumbGlyph to be '+', got %c", sb.ThumbGlyph.Value())
	}
	if sb.TrackGlyph.Value() != '.' {
		t.Errorf("expected TrackGlyph to be '.', got %c", sb.TrackGlyph.Value())
	}
}

func TestStyle_ScrollbarHoverActiveAndColor(t *testing.T) {
	thumb := color.RGBA{R: 100, G: 110, B: 120, A: 255}
	track := color.RGBA{R: 20, G: 30, B: 40, A: 255}
	hover := color.RGBA{R: 150, G: 160, B: 170, A: 255}
	active := color.RGBA{R: 200, G: 210, B: 220, A: 255}

	s1 := S().ScrollbarColor(thumb, track).ScrollbarThumbHover(hover).ScrollbarThumbActive(active)
	s2 := S().Scrollbar(Scrollbar{
		ThumbColor:       Some[color.Color](thumb),
		TrackColor:       Some[color.Color](track),
		ThumbHoverColor:  Some[color.Color](hover),
		ThumbActiveColor: Some[color.Color](active),
	})
	if !s1.Equal(s2) {
		t.Fatalf("expected fluent scrollbar helpers to equal struct style")
	}

	s3 := s1.ScrollbarThumbActive(color.RGBA{R: 255, G: 0, B: 0, A: 255})
	if s1.Equal(s3) {
		t.Fatalf("expected different ThumbActiveColor to break Style.Equal")
	}

	c1 := s1.Apply(DefaultStyle())
	c2 := s3.Apply(DefaultStyle())
	if c1.AffectsLayout(&c2) {
		t.Fatalf("changing ThumbActiveColor must not affect layout")
	}
	if !c1.AffectsPaint(&c2) {
		t.Fatalf("changing ThumbActiveColor must affect paint")
	}
}

// ---------------------------------------------------------------------------
// TestOptional_Merge
// ---------------------------------------------------------------------------

func TestOptional_Merge(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		base     Optional[int]
		override Optional[int]
		wantVal  int
		wantSet  bool
	}{
		{
			name:    "both unset — result unset",
			wantSet: false,
		},
		{
			name:    "base set, override unset — base wins",
			base:    Some(42),
			wantVal: 42,
			wantSet: true,
		},
		{
			name:     "base unset, override set — override wins",
			override: Some(7),
			wantVal:  7,
			wantSet:  true,
		},
		{
			name:     "both set — override wins",
			base:     Some(1),
			override: Some(2),
			wantVal:  2,
			wantSet:  true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.base.Merge(tc.override)
			if got.IsSet() != tc.wantSet {
				t.Fatalf("IsSet()=%v want %v", got.IsSet(), tc.wantSet)
			}
			if tc.wantSet && got.Value() != tc.wantVal {
				t.Fatalf("Value()=%v want %v", got.Value(), tc.wantVal)
			}
		})
	}
}

func TestOptional_SetUnset(t *testing.T) {
	t.Parallel()

	var o Optional[string]
	if o.IsSet() {
		t.Fatal("new Optional should not be set")
	}

	o.Set("hello")
	if !o.IsSet() {
		t.Fatal("should be set after Set()")
	}
	if o.Value() != "hello" {
		t.Fatalf("Value()=%q want %q", o.Value(), "hello")
	}

	o.Unset()
	if o.IsSet() {
		t.Fatal("should not be set after Unset()")
	}
	if o.Value() != "" {
		t.Fatalf("Value() after Unset should be zero, got %q", o.Value())
	}
}

func TestOptional_JSON(t *testing.T) {
	t.Parallel()

	t.Run("marshal unset", func(t *testing.T) {
		var o Optional[int]
		data, err := json.Marshal(o)
		if err != nil {
			t.Fatal(err)
		}
		if string(data) != "null" {
			t.Fatalf("got %q want null", string(data))
		}
	})

	t.Run("marshal set", func(t *testing.T) {
		o := Some(42)
		data, err := json.Marshal(o)
		if err != nil {
			t.Fatal(err)
		}
		if string(data) != "42" {
			t.Fatalf("got %q want 42", string(data))
		}
	})

	t.Run("unmarshal null", func(t *testing.T) {
		var o Optional[int]
		o.Set(123)
		if err := json.Unmarshal([]byte("null"), &o); err != nil {
			t.Fatal(err)
		}
		if o.IsSet() {
			t.Fatal("should be unset after unmarshaling null")
		}
	})

	t.Run("unmarshal value", func(t *testing.T) {
		var o Optional[int]
		if err := json.Unmarshal([]byte("42"), &o); err != nil {
			t.Fatal(err)
		}
		if !o.IsSet() {
			t.Fatal("should be set after unmarshaling value")
		}
		if o.Value() != 42 {
			t.Fatalf("got %d want 42", o.Value())
		}
	})
}

// ---------------------------------------------------------------------------
// TestDimension_Kind
// ---------------------------------------------------------------------------

func TestDimension_Kind(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		dim  Dimension
		want DimensionKind
	}{
		{"Cells", Cells(10), KindCells},
		{"Percent", Percent(50), KindPercent},
		{"Fr", Fr(2.5), KindFr},
		{"Auto", Auto, KindAuto},
		{"Content", Content, KindContent},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.dim.Kind(); got != tc.want {
				t.Fatalf("Kind()=%v want %v", got, tc.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// TestEdges_Variadic
// ---------------------------------------------------------------------------

func TestEdges_Variadic(t *testing.T) {
	t.Parallel()

	t.Run("1-arg all-equal", func(t *testing.T) {
		ev := Edges(5)
		if ev.Top != 5 || ev.Right != 5 || ev.Bottom != 5 || ev.Left != 5 {
			t.Fatalf("got %+v want all 5", ev)
		}
	})

	t.Run("2-arg vertical horizontal", func(t *testing.T) {
		ev := Edges(2, 4)
		if ev.Top != 2 || ev.Bottom != 2 {
			t.Fatalf("top/bottom should be 2, got top=%d bottom=%d", ev.Top, ev.Bottom)
		}
		if ev.Right != 4 || ev.Left != 4 {
			t.Fatalf("right/left should be 4, got right=%d left=%d", ev.Right, ev.Left)
		}
	})

	t.Run("4-arg TRBL", func(t *testing.T) {
		ev := Edges(1, 2, 3, 4)
		if ev.Top != 1 || ev.Right != 2 || ev.Bottom != 3 || ev.Left != 4 {
			t.Fatalf("got %+v want T=1 R=2 B=3 L=4", ev)
		}
	})

	t.Run("EdgeAll shorthand", func(t *testing.T) {
		ev := EdgeAll(7)
		if ev.Top != 7 || ev.Right != 7 || ev.Bottom != 7 || ev.Left != 7 {
			t.Fatalf("got %+v want all 7", ev)
		}
	})
}

// ---------------------------------------------------------------------------
// TestBorderGlyphs_CornerOverride
// ---------------------------------------------------------------------------

func TestBorderGlyphs_CornerOverride(t *testing.T) {
	t.Parallel()

	base := BorderGlyphs{
		H: "─", V: "│",
		TL: "╭", TR: "╮",
		BL: "╰", BR: "╯",
	}

	t.Run("no overrides — base glyphs returned", func(t *testing.T) {
		if got := base.EffectiveTL(); got != "╭" {
			t.Fatalf("EffectiveTL=%q want ╭", got)
		}
		if got := base.EffectiveBR(); got != "╯" {
			t.Fatalf("EffectiveBR=%q want ╯", got)
		}
	})

	t.Run("override BL and BR only", func(t *testing.T) {
		g := base
		g.OverrideBL.Set("├")
		g.OverrideBR.Set("┤")

		if got := g.EffectiveTL(); got != "╭" {
			t.Fatalf("EffectiveTL=%q want ╭ (unchanged)", got)
		}
		if got := g.EffectiveTR(); got != "╮" {
			t.Fatalf("EffectiveTR=%q want ╮ (unchanged)", got)
		}
		if got := g.EffectiveBL(); got != "├" {
			t.Fatalf("EffectiveBL=%q want ├", got)
		}
		if got := g.EffectiveBR(); got != "┤" {
			t.Fatalf("EffectiveBR=%q want ┤", got)
		}
	})

	t.Run("override TL and TR only", func(t *testing.T) {
		g := base
		g.OverrideTL.Set("├")
		g.OverrideTR.Set("┤")

		if got := g.EffectiveTL(); got != "├" {
			t.Fatalf("EffectiveTL=%q want ├", got)
		}
		if got := g.EffectiveTR(); got != "┤" {
			t.Fatalf("EffectiveTR=%q want ┤", got)
		}
		if got := g.EffectiveBL(); got != "╰" {
			t.Fatalf("EffectiveBL=%q want ╰ (unchanged)", got)
		}
		if got := g.EffectiveBR(); got != "╯" {
			t.Fatalf("EffectiveBR=%q want ╯ (unchanged)", got)
		}
	})

	t.Run("override cleared with Unset restores base", func(t *testing.T) {
		g := base
		g.OverrideBL.Set("X")
		g.OverrideBL.Unset()

		if got := g.EffectiveBL(); got != "╰" {
			t.Fatalf("EffectiveBL=%q want ╰ after Unset", got)
		}
	})
}

// ---------------------------------------------------------------------------
// TestStyle_Merge
// ---------------------------------------------------------------------------

func TestStyle_Merge(t *testing.T) {
	t.Parallel()

	base := Style{
		display:       Some(DisplayFlex),
		flexDirection: Some(FlexColumn),
		gap:           Some(Gap(2)),
		foreground:    Some(color.Color(color.RGBA{R: 200, G: 200, B: 200, A: 255})),
		bold:          Some(false),
	}

	t.Run("override replaces only set fields", func(t *testing.T) {
		override := Style{
			gap:  Some(Gap(4)),
			bold: Some(true),
		}
		merged := base.Merge(override)

		// Fields set in override must come from override.
		if v, _ := merged.gap.Value(), merged.gap.IsSet(); v != Gap(4) {
			t.Fatalf("Gap=%v want {4 4}", merged.gap.Value())
		}
		if v := merged.bold.Value(); !v {
			t.Fatal("Bold should be true after merge")
		}
		// Fields not set in override must come from base.
		if v := merged.display.Value(); v != DisplayFlex {
			t.Fatalf("Display=%v want DisplayFlex", v)
		}
		if !merged.flexDirection.IsSet() || merged.flexDirection.Value() != FlexColumn {
			t.Fatalf("FlexDirection=%v want FlexColumn", merged.flexDirection.Value())
		}
		if !merged.foreground.IsSet() {
			t.Fatal("Foreground should carry through from base")
		}
	})

	t.Run("unset override does not clear base", func(t *testing.T) {
		merged := base.Merge(Style{})
		if !merged.display.IsSet() || merged.display.Value() != DisplayFlex {
			t.Fatal("Display should be preserved when override has no Display")
		}
	})

	t.Run("merge is non-mutating", func(t *testing.T) {
		override := Style{gap: Some(Gap(99))}
		_ = base.Merge(override)
		if base.gap.Value() != Gap(2) {
			t.Fatal("base should not be mutated by Merge")
		}
	})

	t.Run("chained merge last-set wins", func(t *testing.T) {
		first := Style{gap: Some(Gap(10))}
		second := Style{gap: Some(Gap(20))}
		result := base.Merge(first).Merge(second)
		if result.gap.Value() != Gap(20) {
			t.Fatalf("Gap=%v want {20 20} (last set wins)", result.gap.Value())
		}
	})
}

// ---------------------------------------------------------------------------
// BenchmarkStyle_Merge
// ---------------------------------------------------------------------------

func BenchmarkStyle_Merge(b *testing.B) {
	base := Style{
		display:        Some(DisplayFlex),
		flexDirection:  Some(FlexColumn),
		justifyContent: Some(JustifyStart),
		alignItems:     Some(AlignStretch),
		gap:            Some(Gap(1)),
		width:          Some(Percent(100)),
		padding:        Some(EdgeAll(1)),
		foreground:     Some(color.Color(color.RGBA{R: 200, G: 200, B: 200, A: 255})),
		background:     Some(color.Color(color.RGBA{R: 30, G: 30, B: 30, A: 255})),
		bold:           Some(false),
	}
	override := Style{
		foreground: Some(color.Color(color.RGBA{R: 100, G: 200, B: 255, A: 255})),
		bold:       Some(true),
		gap:        Some(Gap(2)),
	}

	b.ReportAllocs()
	for b.Loop() {
		_ = base.Merge(override)
	}
}

// ---------------------------------------------------------------------------
// TestStyle_IndividualBordersMarginsPaddings
// ---------------------------------------------------------------------------

func TestStyle_IndividualBordersMarginsPaddings(t *testing.T) {
	t.Parallel()

	t.Run("borders", func(t *testing.T) {
		s := S().
			BorderTop(true).
			BorderRight(false).
			BorderBottom(true).
			BorderLeft(false)

		b := s.border.Value()
		if !b.Edges.Top || b.Edges.Right || !b.Edges.Bottom || b.Edges.Left {
			t.Errorf("got Edges %+v, want Top/Bottom set, Left/Right unset", b.Edges)
		}

		s2 := S().BorderHorizontal(true).BorderVertical(false)
		b2 := s2.border.Value()
		if b2.Edges.Top || !b2.Edges.Right || b2.Edges.Bottom || !b2.Edges.Left {
			t.Errorf("got Edges %+v, want Horizontal (Left/Right) set, Vertical (Top/Bottom) unset", b2.Edges)
		}
	})

	t.Run("margins", func(t *testing.T) {
		s := S().
			MarginTop(1).
			MarginRight(2).
			MarginBottom(3).
			MarginLeft(4)

		m := s.margin.Value()
		if m.Top != 1 || m.Right != 2 || m.Bottom != 3 || m.Left != 4 {
			t.Errorf("got margins %+v, want {1, 2, 3, 4}", m)
		}

		s2 := S().MarginHorizontal(5).MarginVertical(6)
		m2 := s2.margin.Value()
		if m2.Top != 6 || m2.Right != 5 || m2.Bottom != 6 || m2.Left != 5 {
			t.Errorf("got margins %+v, want horizontal 5, vertical 6", m2)
		}
	})

	t.Run("paddings", func(t *testing.T) {
		s := S().
			PaddingTop(1).
			PaddingRight(2).
			PaddingBottom(3).
			PaddingLeft(4)

		p := s.padding.Value()
		if p.Top != 1 || p.Right != 2 || p.Bottom != 3 || p.Left != 4 {
			t.Errorf("got paddings %+v, want {1, 2, 3, 4}", p)
		}

		s2 := S().PaddingHorizontal(5).PaddingVertical(6)
		p2 := s2.padding.Value()
		if p2.Top != 6 || p2.Right != 5 || p2.Bottom != 6 || p2.Left != 5 {
			t.Errorf("got paddings %+v, want horizontal 5, vertical 6", p2)
		}
	})

	t.Run("new border api", func(t *testing.T) {
		red := color.RGBA{255, 0, 0, 255}
		s := S().BorderTop(true, BorderDouble, red)
		b := s.BorderOpt().Value()

		if !b.Edges.Top {
			t.Error("Expected Top edge to be true")
		}
		if b.Styles.Top != BorderDouble {
			t.Errorf("Expected Top style to be BorderDouble, got %v", b.Styles.Top)
		}
		if b.Colors.Top != red {
			t.Errorf("Expected Top color to be red, got %v", b.Colors.Top)
		}

		s2 := S().Border(true, BorderThick)
		b2 := s2.BorderOpt().Value()
		if !b2.Edges.Top || !b2.Edges.Bottom || !b2.Edges.Left || !b2.Edges.Right {
			t.Error("Expected all edges to be true")
		}
		if b2.Styles.Top != BorderThick || b2.Styles.Bottom != BorderThick {
			t.Error("Expected BorderThick style on all edges")
		}

		s3 := S().Border(true)
		b3 := s3.BorderOpt().Value()
		if b3.Styles.Top != BorderSingle {
			t.Error("Expected default BorderSingle when calling Border(true)")
		}

		customGlyphs := BorderGlyphs{H: "#", V: "#", TL: "#", TR: "#", BL: "#", BR: "#"}
		s4 := S().BorderTop(true, customGlyphs)
		b4 := s4.BorderOpt().Value()
		if b4.Styles.Top != BorderCustom {
			t.Error("Expected BorderCustom when providing custom glyphs")
		}
		if b4.Glyphs.H != "#" {
			t.Error("Expected custom glyphs to be applied")
		}
	})
}

func TestStyle_When(t *testing.T) {
	t.Parallel()

	base := S().Foreground(RGB(10, 20, 30)).Padding(1)
	extra := S().Foreground(RGB(200, 100, 50)).Bold(true)

	unchanged := base.When(false, extra)
	if !unchanged.Equal(base) {
		t.Fatalf("When(false) mutated style: got %+v, want %+v", unchanged, base)
	}

	merged := base.When(true, extra)
	if merged.ForegroundOpt().Value() != RGB(200, 100, 50) {
		t.Fatalf("When(true) Foreground = %v, want override", merged.ForegroundOpt().Value())
	}
	if !merged.BoldOpt().Value() {
		t.Fatal("When(true) Bold should be true")
	}
	if merged.PaddingOpt().Value() != Edges(1) {
		t.Fatal("When(true) should preserve base Padding")
	}
}

func TestStyle_PseudoStates(t *testing.T) {
	t.Parallel()

	cBase := Hex("#111111")
	cHover := Hex("#222222")
	cFocus := Hex("#333333")
	cActive := Hex("#444444")
	cDisabled := Hex("#555555")
	cCombo := Hex("#666666")

	s := S().
		Background(cBase).
		Hover(S().Background(cHover)).
		Focus(S().Background(cFocus).Bold(true)).
		Active(S().Background(cActive)).
		Disabled(S().Background(cDisabled)).
		Pseudo(PseudoHover|PseudoFocus, S().Foreground(cCombo))

	if !s.HasPseudoRules() {
		t.Fatal("HasPseudoRules() should be true")
	}
	if S().HasPseudoRules() {
		t.Fatal("empty style HasPseudoRules() should be false")
	}

	t.Run("PseudoNone", func(t *testing.T) {
		res := s.EvaluatePseudo(PseudoNone)
		if res.HasPseudoRules() {
			t.Fatal("EvaluatePseudo must clear HasPseudoRules")
		}
		if res.BackgroundOpt().Value() != cBase {
			t.Fatalf("Background = %v, want %v", res.BackgroundOpt().Value(), cBase)
		}
		if res.BoldOpt().IsSet() {
			t.Fatal("Bold should not be set for PseudoNone")
		}
	})

	t.Run("Single states", func(t *testing.T) {
		if bg := s.EvaluatePseudo(PseudoHover).BackgroundOpt().Value(); bg != cHover {
			t.Fatalf("Hover Background = %v, want %v", bg, cHover)
		}
		resFocus := s.EvaluatePseudo(PseudoFocus)
		if bg := resFocus.BackgroundOpt().Value(); bg != cFocus || !resFocus.BoldOpt().Value() {
			t.Fatalf("Focus mismatch: bg=%v bold=%v", bg, resFocus.BoldOpt())
		}
		if bg := s.EvaluatePseudo(PseudoActive).BackgroundOpt().Value(); bg != cActive {
			t.Fatalf("Active Background = %v, want %v", bg, cActive)
		}
		if bg := s.EvaluatePseudo(PseudoDisabled).BackgroundOpt().Value(); bg != cDisabled {
			t.Fatalf("Disabled Background = %v, want %v", bg, cDisabled)
		}
	})

	t.Run("Combined bitmask and declaration order", func(t *testing.T) {
		res := s.EvaluatePseudo(PseudoHover | PseudoFocus)
		if bg := res.BackgroundOpt().Value(); bg != cFocus {
			t.Fatalf("Hover|Focus Background = %v, want %v", bg, cFocus)
		}
		if fg := res.ForegroundOpt().Value(); fg != cCombo {
			t.Fatalf("Hover|Focus Foreground = %v, want %v", fg, cCombo)
		}
	})

	t.Run("Merge propagates and Equal compares pseudo rules", func(t *testing.T) {
		a := S().Hover(S().Bold(true))
		b := S().Focus(S().Italic(true))
		merged := a.Merge(b)
		if !merged.HasPseudoRules() {
			t.Fatal("merged style should retain pseudo rules")
		}
		res := merged.EvaluatePseudo(PseudoHover | PseudoFocus)
		if !res.BoldOpt().Value() || !res.ItalicOpt().Value() {
			t.Fatalf("merged pseudo rules failed: bold=%v italic=%v", res.BoldOpt(), res.ItalicOpt())
		}

		if !a.Equal(S().Hover(S().Bold(true))) {
			t.Fatal("identical pseudo rules should compare Equal")
		}
		if a.Equal(b) {
			t.Fatal("different pseudo rules must not compare Equal")
		}
		if a.Equal(S()) {
			t.Fatal("style with pseudo rules must not equal empty style")
		}
	})

	t.Run("Chaining does not alias backing slice", func(t *testing.T) {
		base := S().Hover(S().Bold(true))
		branch1 := base.Focus(S().Foreground(cFocus))
		branch2 := base.Active(S().Foreground(cActive))

		if got := branch1.EvaluatePseudo(PseudoFocus).ForegroundOpt().Value(); got != cFocus {
			t.Fatalf("branch1 foreground = %v, want %v", got, cFocus)
		}
		if branch1.EvaluatePseudo(PseudoActive).ForegroundOpt().IsSet() {
			t.Fatal("branch1 should not be affected by branch2")
		}
		if got := branch2.EvaluatePseudo(PseudoActive).ForegroundOpt().Value(); got != cActive {
			t.Fatalf("branch2 foreground = %v, want %v", got, cActive)
		}
	})
}

func BenchmarkStyle_When(b *testing.B) {
	base := S().Display(DisplayFlex).Padding(1)
	extra := S().Bold(true).Foreground(Hex("#ff0000"))
	b.ReportAllocs()
	for b.Loop() {
		_ = base.When(true, extra)
	}
}

func BenchmarkStyle_EvaluatePseudo(b *testing.B) {
	s := S().
		Background(Hex("#111")).
		Hover(S().Background(Hex("#222"))).
		Focus(S().Bold(true)).
		Active(S().Reverse(true))

	b.ReportAllocs()
	for b.Loop() {
		_ = s.EvaluatePseudo(PseudoHover | PseudoFocus)
	}
}

func TestColorSchemeMediaContext(t *testing.T) {
	light := Query().ColorScheme(ColorSchemeLight)
	panel := S().
		Media(light, S().Bold(true)).
		Media(light.MinWidth(10).MaxWidth(20), S().
			Hover(S().Underline(true)).
			Focus(S().Italic(true)))

	for _, tc := range []struct {
		scheme         ColorScheme
		width          int
		light, bounded bool
	}{
		{ColorSchemeUnknown, 10, false, false},
		{ColorSchemeDark, 20, false, false},
		{ColorSchemeLight, 9, true, false},
		{ColorSchemeLight, 10, true, true},
		{ColorSchemeLight, 20, true, true},
		{ColorSchemeLight, 21, true, false},
	} {
		ctx := MediaContext{Viewport: geom.Size{Width: float32(tc.width)}, ColorScheme: tc.scheme}
		got := panel.EvaluateMediaContext(ctx).EvaluatePseudo(PseudoHover | PseudoFocus).Apply(Computed{})
		if got.Bold != tc.light || got.Italic != tc.bounded || got.Underline != tc.bounded {
			t.Errorf("%s width %d: bold=%v italic=%v underline=%v", tc.scheme, tc.width, got.Bold, got.Italic, got.Underline)
		}
	}
	if light.Matches(geom.Size{}) || panel.EvaluateMedia(geom.Size{}).Apply(Computed{}).Bold {
		t.Fatal("viewport alone must not match a specific scheme")
	}
}

func BenchmarkStyle_EvaluateMediaContext(b *testing.B) {
	panel := S().
		Media(Query().ColorScheme(ColorSchemeDark), S().Bold(true)).
		Media(Query().MinWidth(50).ColorScheme(ColorSchemeLight), S().Italic(true))
	ctx := MediaContext{Viewport: geom.Size{Width: 80}, ColorScheme: ColorSchemeLight}
	b.ReportAllocs()
	for b.Loop() {
		panel.EvaluateMediaContext(ctx)
	}
}

func TestStyle_WithoutRules(t *testing.T) {
	t.Parallel()

	orig := S().
		Width(Cells(10)).
		Hover(S().Bold(true)).
		Focus(S().Italic(true)).
		Media(Query().MinWidth(40), S().Underline(true))

	stripped := orig.WithoutRules()
	if stripped.HasPseudoRules() || stripped.HasMediaRules() {
		t.Fatal("WithoutRules must clear HasPseudoRules and HasMediaRules")
	}
	if stripped.WidthOpt().Value() != Cells(10) {
		t.Fatalf("Width = %v, want 10 cells", stripped.WidthOpt())
	}
	if !stripped.Equal(S().Width(Cells(10))) {
		t.Fatal("WithoutRules should produce a style equal to rule-free style")
	}
	if !orig.HasPseudoRules() || !orig.HasMediaRules() {
		t.Fatal("WithoutRules must not mutate receiver")
	}
}

func TestStyle_ExtendedPseudoStatesAndJSON(t *testing.T) {
	t.Parallel()

	cBase := Hex("#111111")
	cFV := Hex("#222222")
	cFW := Hex("#333333")
	cChecked := Hex("#444444")
	cIndet := Hex("#555555")
	cSel := Hex("#666666")

	s := S().
		Background(cBase).
		Hover(S().Bold(true)).
		FocusVisible(S().Background(cFV)).
		FocusWithin(S().Background(cFW)).
		Checked(S().Background(cChecked)).
		Indeterminate(S().Background(cIndet)).
		Pseudo(PseudoHover|PseudoFocus, S().Italic(true)).
		Selection(S().Background(cSel))

	if got := s.EvaluatePseudo(PseudoFocusVisible).BackgroundOpt().Value(); got != cFV {
		t.Fatalf("FocusVisible bg = %v, want %v", got, cFV)
	}
	if got := s.EvaluatePseudo(PseudoFocusWithin).BackgroundOpt().Value(); got != cFW {
		t.Fatalf("FocusWithin bg = %v, want %v", got, cFW)
	}
	if got := s.EvaluatePseudo(PseudoChecked).BackgroundOpt().Value(); got != cChecked {
		t.Fatalf("Checked bg = %v, want %v", got, cChecked)
	}
	if got := s.EvaluatePseudo(PseudoIndeterminate).BackgroundOpt().Value(); got != cIndet {
		t.Fatalf("Indeterminate bg = %v, want %v", got, cIndet)
	}

	all := PseudoHover | PseudoFocus | PseudoFocusVisible | PseudoFocusWithin | PseudoActive | PseudoChecked | PseudoIndeterminate | PseudoDisabled
	wantNames := []string{"hover", "focus", "focus-visible", "focus-within", "active", "checked", "indeterminate", "disabled"}
	gotNames := all.Names()
	if len(gotNames) != len(wantNames) {
		t.Fatalf("Names() = %v, want %v", gotNames, wantNames)
	}
	for i := range wantNames {
		if gotNames[i] != wantNames[i] {
			t.Errorf("Names()[%d] = %q, want %q", i, gotNames[i], wantNames[i])
		}
	}

	for _, tc := range []struct {
		in   string
		want PseudoState
		ok   bool
	}{
		{"hover", PseudoHover, true},
		{":FOCUS-VISIBLE", PseudoFocusVisible, true},
		{":focus-within", PseudoFocusWithin, true},
		{"checked", PseudoChecked, true},
		{"indeterminate", PseudoIndeterminate, true},
		{":disabled", PseudoDisabled, true},
		{"selection", PseudoNone, false},
		{"bogus", PseudoNone, false},
	} {
		got, ok := ParsePseudoState(tc.in)
		if ok != tc.ok || got != tc.want {
			t.Errorf("ParsePseudoState(%q) = (%v, %v), want (%v, %v)", tc.in, got, ok, tc.want, tc.ok)
		}
	}

	// Style without pseudo rules omits "Pseudo"
	plainJSON, err := S().Background(cBase).MarshalJSON()
	if err != nil {
		t.Fatalf("plain MarshalJSON: %v", err)
	}
	var plainMap map[string]any
	if err := json.Unmarshal(plainJSON, &plainMap); err != nil {
		t.Fatalf("plain Unmarshal: %v", err)
	}
	if _, ok := plainMap["Pseudo"]; ok {
		t.Fatalf("expected plain style JSON to omit Pseudo, got %v", plainMap)
	}

	// Style with pseudo rules serializes under "Pseudo"
	rawJSON, err := s.MarshalJSON()
	if err != nil {
		t.Fatalf("pseudo MarshalJSON: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(rawJSON, &decoded); err != nil {
		t.Fatalf("pseudo Unmarshal: %v", err)
	}
	pseudo, ok := decoded["Pseudo"].(map[string]any)
	if !ok {
		t.Fatalf("expected Pseudo map in JSON, got %v", decoded["Pseudo"])
	}
	for _, key := range []string{":hover", ":focus-visible", ":focus-within", ":checked", ":indeterminate", ":hover:focus", "::selection"} {
		if _, exists := pseudo[key]; !exists {
			t.Errorf("missing %q in Pseudo JSON: %v", key, pseudo)
		}
	}
}

func TestBorderCollapseStyle(t *testing.T) {
	unset := S()
	if unset.BorderCollapseOpt().IsSet() {
		t.Fatal("unset style must not report BorderCollapseOpt as set")
	}
	if def := DefaultStyle(); def.BorderCollapse != BorderSeparate {
		t.Fatalf("DefaultStyle().BorderCollapse = %v, want BorderSeparate", def.BorderCollapse)
	}

	col := S().BorderCollapse(BorderCollapse)
	sep := S().BorderCollapse(BorderSeparate)
	if !col.BorderCollapseOpt().IsSet() || col.BorderCollapseOpt().Value() != BorderCollapse {
		t.Fatalf("BorderCollapseOpt = %+v", col.BorderCollapseOpt())
	}
	if col.Equal(sep) || col.Equal(unset) {
		t.Fatal("distinct BorderCollapse styles must not compare equal")
	}
	if !col.Equal(S().BorderCollapse(BorderCollapse)) {
		t.Fatal("identical BorderCollapse styles must compare equal")
	}
	if merged := col.Merge(sep); merged.BorderCollapseOpt().Value() != BorderSeparate {
		t.Fatalf("Merge failed to override BorderCollapse: %+v", merged.BorderCollapseOpt())
	}
	if merged := col.Merge(unset); merged.BorderCollapseOpt().Value() != BorderCollapse {
		t.Fatalf("Merge with unset should preserve BorderCollapse: %+v", merged.BorderCollapseOpt())
	}

	cSep := sep.Apply(DefaultStyle())
	cCol := col.Apply(DefaultStyle())
	if !cSep.AffectsLayout(&cCol) {
		t.Fatal("changing BorderCollapse must report AffectsLayout = true")
	}
	if cCol.AffectsLayout(&cCol) {
		t.Fatal("identical BorderCollapse must not report AffectsLayout")
	}

	raw, err := col.MarshalJSON()
	if err != nil {
		t.Fatalf("MarshalJSON: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if m["BorderCollapse"] != float64(BorderCollapse) {
		t.Fatalf("BorderCollapse JSON = %v, want %v", m["BorderCollapse"], BorderCollapse)
	}
}

func TestStyle_Opacity(t *testing.T) {
	if def := DefaultStyle(); def.Opacity != 1 {
		t.Fatalf("DefaultStyle().Opacity = %v, want 1", def.Opacity)
	}

	unset := S()
	half := S().Opacity(0.5)
	zero := S().Opacity(0)

	if unset.OpacityOpt().IsSet() {
		t.Fatal("unset OpacityOpt should not be set")
	}
	if !half.OpacityOpt().IsSet() || half.OpacityOpt().Value() != 0.5 {
		t.Fatalf("OpacityOpt = %+v, want 0.5", half.OpacityOpt())
	}
	if !zero.OpacityOpt().IsSet() || zero.OpacityOpt().Value() != 0 {
		t.Fatalf("OpacityOpt(0) = %+v, want 0", zero.OpacityOpt())
	}
	if half.Equal(zero) || half.Equal(unset) {
		t.Fatal("distinct Opacity styles must not compare equal")
	}
	if !half.Equal(S().Opacity(0.5)) {
		t.Fatal("identical Opacity styles must compare equal")
	}
	if merged := half.Merge(zero); merged.OpacityOpt().Value() != 0 {
		t.Fatalf("Merge failed to override Opacity: %+v", merged.OpacityOpt())
	}
	if merged := half.Merge(unset); merged.OpacityOpt().Value() != 0.5 {
		t.Fatalf("Merge with unset should preserve Opacity: %+v", merged.OpacityOpt())
	}

	cDef := DefaultStyle()
	cHalf := half.Apply(cDef)
	if cHalf.Opacity != 0.5 {
		t.Fatalf("Apply Opacity = %v, want 0.5", cHalf.Opacity)
	}
	if cDef.AffectsLayout(&cHalf) {
		t.Fatal("changing Opacity must not affect layout")
	}
	if !cDef.AffectsPaint(&cHalf) {
		t.Fatal("changing Opacity must affect paint")
	}
	if cHalf.AffectsPaint(&cHalf) {
		t.Fatal("identical Opacity must not report AffectsPaint")
	}

	raw, err := half.MarshalJSON()
	if err != nil {
		t.Fatalf("MarshalJSON: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if m["Opacity"] != 0.5 {
		t.Fatalf("Opacity JSON = %v, want 0.5", m["Opacity"])
	}
}

func BenchmarkStyle_MarshalJSON_WithPseudo(b *testing.B) {
	s := S().
		Background(Hex("#111111")).
		Hover(S().Background(Hex("#222222"))).
		FocusVisible(S().Bold(true))
	b.ReportAllocs()
	for b.Loop() {
		if _, err := s.MarshalJSON(); err != nil {
			b.Fatal(err)
		}
	}
}
