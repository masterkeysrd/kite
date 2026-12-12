package style

import (
	"encoding/json"
	"image/color"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/geom"
)

func TestStyleBackgroundClip(t *testing.T) {
	if S().BackgroundClipOpt().IsSet() {
		t.Fatal("unset clip reported as explicit")
	}
	for _, tc := range []struct {
		clip BackgroundClip
		want string
	}{
		{BackgroundClipBorderBox, `{"BackgroundClip":0}`},
		{BackgroundClipPaddingBox, `{"BackgroundClip":1}`},
		{BackgroundClipContentBox, `{"BackgroundClip":2}`},
	} {
		t.Run(tc.clip.String(), func(t *testing.T) {
			s := S().BackgroundClip(tc.clip)
			if s.BackgroundClipOpt() != Some(tc.clip) {
				t.Errorf("unexpected declaration: %v", s.BackgroundClipOpt())
			}
			if data, err := s.MarshalJSON(); err != nil || string(data) != tc.want {
				t.Errorf("JSON = %s, %v; want %s", data, err, tc.want)
			}
			from := S().BackgroundClip((tc.clip + 1) % 3)
			if from.Equal(s) || !from.Merge(s).Equal(s) || !s.Merge(S()).Equal(s) {
				t.Error("incorrect sparse merge or equality")
			}
			after := from.Hover(s).EvaluatePseudo(PseudoHover).Apply(DefaultStyle())
			if after.BackgroundClip != tc.clip || after != s.Apply(DefaultStyle()) {
				t.Errorf("hover clip = %v, want %v", after.BackgroundClip, tc.clip)
			}
		})
	}
}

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
		{"Percent", Pct(50), KindPercent},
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

	base := S().
		Display(DisplayFlex).
		FlexDirection(FlexColumn).
		Gap(2).
		Foreground(color.RGBA{R: 200, G: 200, B: 200, A: 255}).
		Bold(false)

	t.Run("override replaces only set fields", func(t *testing.T) {
		override := S().
			Gap(4).
			Bold(true)
		merged := base.Merge(override)

		// Fields set in override must come from override.
		if v := merged.GapOpt().Value(); v != Gap(4) {
			t.Fatalf("Gap=%v want {4 4}", v)
		}
		if v := merged.BoldOpt().Value(); !v {
			t.Fatal("Bold should be true after merge")
		}
		// Fields not set in override must come from base.
		if v := merged.DisplayOpt().Value(); v != DisplayFlex {
			t.Fatalf("Display=%v want DisplayFlex", v)
		}
		if !merged.FlexDirectionOpt().IsSet() || merged.FlexDirectionOpt().Value() != FlexColumn {
			t.Fatalf("FlexDirection=%v want FlexColumn", merged.FlexDirectionOpt().Value())
		}
		if !merged.ForegroundOpt().IsSet() {
			t.Fatal("Foreground should carry through from base")
		}
	})

	t.Run("unset override does not clear base", func(t *testing.T) {
		merged := base.Merge(S())
		if !merged.DisplayOpt().IsSet() || merged.DisplayOpt().Value() != DisplayFlex {
			t.Fatal("Display should be preserved when override has no Display")
		}
	})

	t.Run("merge is non-mutating", func(t *testing.T) {
		override := S().Gap(99)
		_ = base.Merge(override)
		if base.GapOpt().Value() != Gap(2) {
			t.Fatal("base should not be mutated by Merge")
		}
	})

	t.Run("chained merge last-set wins", func(t *testing.T) {
		first := S().Gap(10)
		second := S().Gap(20)
		result := base.Merge(first).Merge(second)
		if result.GapOpt().Value() != Gap(20) {
			t.Fatalf("Gap=%v want {20 20} (last set wins)", result.GapOpt().Value())
		}
	})
}

// ---------------------------------------------------------------------------
// BenchmarkStyle_Merge
// ---------------------------------------------------------------------------

func BenchmarkStyle_Merge(b *testing.B) {
	base := S().
		Display(DisplayFlex).
		FlexDirection(FlexColumn).
		JustifyContent(JustifyStart).
		AlignItems(AlignStretch).
		Gap(1).
		Width(Pct(100)).
		Padding(1).
		Foreground(color.RGBA{R: 200, G: 200, B: 200, A: 255}).
		Background(color.RGBA{R: 30, G: 30, B: 30, A: 255}).
		Bold(false)
	override := S().
		Foreground(color.RGBA{R: 100, G: 200, B: 255, A: 255}).
		Bold(true).
		Gap(2)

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

		b := s.BorderOpt().Value()
		if !b.Edges.Top || b.Edges.Right || !b.Edges.Bottom || b.Edges.Left {
			t.Errorf("got Edges %+v, want Top/Bottom set, Left/Right unset", b.Edges)
		}

		s2 := S().BorderHorizontal(true).BorderVertical(false)
		b2 := s2.BorderOpt().Value()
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

		m := s.MarginOpt().Value()
		if m.Top != 1 || m.Right != 2 || m.Bottom != 3 || m.Left != 4 {
			t.Errorf("got margins %+v, want {1, 2, 3, 4}", m)
		}

		s2 := S().MarginHorizontal(5).MarginVertical(6)
		m2 := s2.MarginOpt().Value()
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

		p := s.PaddingOpt().Value()
		if p.Top != 1 || p.Right != 2 || p.Bottom != 3 || p.Left != 4 {
			t.Errorf("got paddings %+v, want {1, 2, 3, 4}", p)
		}

		s2 := S().PaddingHorizontal(5).PaddingVertical(6)
		p2 := s2.PaddingOpt().Value()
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
	light := Q().Light()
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
		Media(Q().Dark(), S().Bold(true)).
		Media(Q().MinWidth(50).Light(), S().Italic(true))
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
		Media(Q().MinWidth(40), S().Underline(true))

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

func TestStyle_CopyOnWriteColdGroups(t *testing.T) {
	t.Parallel()

	red := color.RGBA{R: 255, A: 255}
	blue := color.RGBA{B: 255, A: 255}
	green := color.RGBA{G: 255, A: 255}

	t.Run("border", func(t *testing.T) {
		base := S().Border(true, BorderSingle, green)
		a := base.Border(red).BorderTop(true, BorderDouble, red)
		b := base.Border(blue).BorderBottom(false)

		baseB := base.BorderOpt().Value()
		aB := a.BorderOpt().Value()
		bB := b.BorderOpt().Value()

		if baseB.Colors.Top != green || baseB.Styles.Top != BorderSingle || !baseB.Edges.Bottom {
			t.Fatalf("base border mutated: %+v", baseB)
		}
		if aB.Colors.Top != red || aB.Styles.Top != BorderDouble || !aB.Edges.Bottom {
			t.Fatalf("branch a border corrupted: %+v", aB)
		}
		if bB.Colors.Top != blue || bB.Styles.Top != BorderSingle || bB.Edges.Bottom {
			t.Fatalf("branch b border corrupted: %+v", bB)
		}

		// Merging base and branching afterwards must not mutate either original.
		m := S().Width(Cells(10)).Merge(base)
		m2 := m.BorderLeft(false)
		if !base.BorderOpt().Value().Edges.Left || !m.BorderOpt().Value().Edges.Left {
			t.Fatal("branching after Merge mutated base border")
		}
		if m2.BorderOpt().Value().Edges.Left {
			t.Fatal("m2 should have left border disabled")
		}
	})

	t.Run("grid", func(t *testing.T) {
		base := S().
			GridTemplateColumns(Fr(1), Fr(2)).
			GridColumnGap(2).
			GridColumn(GridLine(1))

		a := base.GridColumnGap(4).GridRowGap(6).GridTemplateRows(Cells(3))
		b := base.GridColumnGap(8).GridColumn(Span(2)).GridRow(GridArea(1, 3))

		if base.GridColumnGapOpt().Value() != 2 || base.GridRowGapOpt().IsSet() || base.GridColumnOpt().Value() != GridLine(1) || base.GridRowOpt().IsSet() {
			t.Fatalf("base grid mutated: colGap=%+v rowGap=%+v col=%+v row=%+v",
				base.GridColumnGapOpt(), base.GridRowGapOpt(), base.GridColumnOpt(), base.GridRowOpt())
		}
		if a.GridColumnGapOpt().Value() != 4 || a.GridRowGapOpt().Value() != 6 || len(a.GridTemplateRowsOpt().Value()) != 1 || a.GridRowOpt().IsSet() {
			t.Fatalf("branch a grid corrupted")
		}
		if b.GridColumnGapOpt().Value() != 8 || b.GridColumnOpt().Value() != Span(2) || b.GridRowOpt().Value() != GridArea(1, 3) || b.GridRowGapOpt().IsSet() {
			t.Fatalf("branch b grid corrupted")
		}

		merged := a.Merge(b)
		if merged.GridColumnGapOpt().Value() != 8 || merged.GridRowGapOpt().Value() != 6 || merged.GridColumnOpt().Value() != Span(2) {
			t.Fatalf("grid Merge failed: colGap=%v rowGap=%v col=%v",
				merged.GridColumnGapOpt().Value(), merged.GridRowGapOpt().Value(), merged.GridColumnOpt().Value())
		}
		if a.GridColumnGapOpt().Value() != 4 {
			t.Fatal("grid Merge mutated base")
		}
	})

	t.Run("effects", func(t *testing.T) {
		anim1 := &Animation{Duration: time.Second}
		anim2 := &Animation{Duration: 2 * time.Second}
		base := S().
			Translate(Cells(1), Cells(2)).
			MixBlendMode(BlendMultiply).
			BackdropFilter(BackdropBrightness(0.5)).
			Animation(anim1)

		a := base.TranslateX(Cells(10)).MixBlendMode(BlendScreen)
		b := base.TranslateY(Cells(20)).BackdropFilter(BackdropInvert(1)).Animation(anim2)

		if base.TransformOpt().Value() != Translate(Cells(1), Cells(2)) ||
			base.MixBlendModeOpt().Value() != BlendMultiply ||
			!base.BackdropFilterOpt().Value().Equal(BackdropBrightness(0.5)) ||
			base.AnimationOpt().Value() != anim1 {
			t.Fatal("base effects mutated")
		}
		if a.TransformOpt().Value() != Translate(Cells(10), Cells(2)) || a.MixBlendModeOpt().Value() != BlendScreen || a.AnimationOpt().Value() != anim1 {
			t.Fatal("branch a effects corrupted")
		}
		if b.TransformOpt().Value() != Translate(Cells(1), Cells(20)) || b.MixBlendModeOpt().Value() != BlendMultiply || !b.BackdropFilterOpt().Value().Equal(BackdropInvert(1)) || b.AnimationOpt().Value() != anim2 {
			t.Fatal("branch b effects corrupted")
		}

		merged := a.Merge(S().Animation(anim2))
		if merged.AnimationOpt().Value() != anim2 || a.AnimationOpt().Value() != anim1 {
			t.Fatal("effects Merge mutated base")
		}
	})

	t.Run("scrollbar", func(t *testing.T) {
		base := S().ScrollbarY(true).ScrollbarColor(green, green)
		a := base.ScrollbarX(true).ScrollbarThumb('A', red).ScrollbarThumbHover(red)
		b := base.ScrollbarY(false).ScrollbarTrack('B', blue).ScrollbarThumbActive(blue)

		baseSB := base.ScrollbarOpt().Value()
		aSB := a.ScrollbarOpt().Value()
		bSB := b.ScrollbarOpt().Value()

		if !baseSB.Y.Value() || baseSB.X.IsSet() || baseSB.ThumbColor.Value() != green || baseSB.ThumbHoverColor.IsSet() || baseSB.ThumbActiveColor.IsSet() {
			t.Fatalf("base scrollbar mutated: %+v", baseSB)
		}
		if !aSB.X.Value() || !aSB.Y.Value() || aSB.ThumbGlyph.Value() != 'A' || aSB.ThumbColor.Value() != red || aSB.ThumbHoverColor.Value() != red || aSB.ThumbActiveColor.IsSet() {
			t.Fatalf("branch a scrollbar corrupted: %+v", aSB)
		}
		if bSB.Y.Value() || bSB.X.IsSet() || bSB.TrackGlyph.Value() != 'B' || bSB.TrackColor.Value() != blue || bSB.ThumbActiveColor.Value() != blue || bSB.ThumbHoverColor.IsSet() {
			t.Fatalf("branch b scrollbar corrupted: %+v", bSB)
		}

		merged := a.Merge(b)
		mSB := merged.ScrollbarOpt().Value()
		if !mSB.X.Value() || mSB.Y.Value() || mSB.ThumbGlyph.Value() != 'A' || mSB.TrackGlyph.Value() != 'B' || mSB.ThumbHoverColor.Value() != red || mSB.ThumbActiveColor.Value() != blue {
			t.Fatalf("merged scrollbar mismatch: %+v", mSB)
		}
		if !a.ScrollbarOpt().Value().Y.Value() {
			t.Fatal("scrollbar Merge mutated base")
		}
	})

	t.Run("cursor", func(t *testing.T) {
		base := S().Cursor(Cursor{Shape: Some(CursorBlock), Blink: Some(true), Color: Some[color.Color](green)})
		a := base.Cursor(Cursor{Shape: Some(CursorBar), Blink: Some(false)})
		b := base.Cursor(Cursor{Shape: Some(CursorUnderline), Color: Some[color.Color](blue)})

		if base.CursorOpt().Value().Shape.Value() != CursorBlock || !base.CursorOpt().Value().Blink.Value() || base.CursorOpt().Value().Color.Value() != green {
			t.Fatalf("base cursor mutated: %+v", base.CursorOpt().Value())
		}
		if a.CursorOpt().Value().Shape.Value() != CursorBar || a.CursorOpt().Value().Blink.Value() {
			t.Fatalf("branch a cursor corrupted: %+v", a.CursorOpt().Value())
		}
		if b.CursorOpt().Value().Shape.Value() != CursorUnderline || b.CursorOpt().Value().Color.Value() != blue {
			t.Fatalf("branch b cursor corrupted: %+v", b.CursorOpt().Value())
		}

		merged := base.Merge(b)
		mC := merged.CursorOpt().Value()
		if mC.Shape.Value() != CursorUnderline || !mC.Blink.Value() || mC.Color.Value() != blue {
			t.Fatalf("merged cursor mismatch: %+v", mC)
		}
		if base.CursorOpt().Value().Shape.Value() != CursorBlock {
			t.Fatal("cursor Merge mutated base")
		}
	})
}

func TestStyle_ExplicitZeroFalseNilValues(t *testing.T) {
	t.Parallel()

	empty := S()
	anim := &Animation{Duration: time.Second}

	t.Run("bool attrs false distinct from unset", func(t *testing.T) {
		allTrue := S().Bold(true).Italic(true).Underline(true).Strikethrough(true).Reverse(true)
		allFalse := S().Bold(false).Italic(false).Underline(false).Strikethrough(false).Reverse(false)

		if allFalse.Equal(empty) {
			t.Fatal("explicit false bool attrs must not equal unset style")
		}
		if !allFalse.BoldOpt().IsSet() || allFalse.BoldOpt().Value() {
			t.Fatalf("BoldOpt = %+v, want Some(false)", allFalse.BoldOpt())
		}
		if !allFalse.ItalicOpt().IsSet() || allFalse.ItalicOpt().Value() {
			t.Fatalf("ItalicOpt = %+v, want Some(false)", allFalse.ItalicOpt())
		}
		if !allFalse.UnderlineOpt().IsSet() || allFalse.UnderlineOpt().Value() {
			t.Fatalf("UnderlineOpt = %+v, want Some(false)", allFalse.UnderlineOpt())
		}
		if !allFalse.StrikethroughOpt().IsSet() || allFalse.StrikethroughOpt().Value() {
			t.Fatalf("StrikethroughOpt = %+v, want Some(false)", allFalse.StrikethroughOpt())
		}
		if !allFalse.ReverseOpt().IsSet() || allFalse.ReverseOpt().Value() {
			t.Fatalf("ReverseOpt = %+v, want Some(false)", allFalse.ReverseOpt())
		}

		// Merging partial false overrides only that bit and preserves others.
		partial := allTrue.Merge(S().Bold(false).Underline(false))
		if partial.BoldOpt().Value() || !partial.ItalicOpt().Value() || partial.UnderlineOpt().Value() || !partial.StrikethroughOpt().Value() || !partial.ReverseOpt().Value() {
			t.Fatalf("partial false merge failed: bold=%v italic=%v ul=%v st=%v rev=%v",
				partial.BoldOpt().Value(), partial.ItalicOpt().Value(), partial.UnderlineOpt().Value(), partial.StrikethroughOpt().Value(), partial.ReverseOpt().Value())
		}

		// Apply false overrides true on Computed.
		c := allTrue.Apply(DefaultStyle())
		c = allFalse.Apply(c)
		if c.Bold || c.Italic || c.Underline || c.Strikethrough || c.Reverse {
			t.Fatalf("Apply(allFalse) failed to clear Computed bool attrs: %+v", c)
		}

		raw, err := allFalse.MarshalJSON()
		if err != nil {
			t.Fatalf("MarshalJSON: %v", err)
		}
		var m map[string]any
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatalf("Unmarshal: %v", err)
		}
		for _, k := range []string{"Bold", "Italic", "Underline", "Strikethrough", "Reverse"} {
			v, ok := m[k]
			if !ok || v != false {
				t.Errorf("JSON[%q] = (%v, %v), want (false, true)", k, v, ok)
			}
		}
	})

	t.Run("zero numeric dimension and nil animation", func(t *testing.T) {
		nonZero := S().
			Display(DisplayFlex).
			Opacity(0.8).
			Order(5).
			Padding(4).
			Margin(3).
			Width(Cells(20)).
			Height(Cells(10)).
			GridColumnGap(3).
			Animation(anim).
			BackdropFilter(BackdropBrightness(0.5))

		zeroed := S().
			Display(DisplayBlock).
			Opacity(0).
			Order(0).
			Padding(0).
			Margin(0).
			Width(Auto).
			Height(Auto).
			GridColumnGap(0).
			Animation(nil).
			BackdropFilter(BF())

		if zeroed.Equal(empty) {
			t.Fatal("explicit zero/nil style must not equal empty style")
		}
		if !zeroed.OpacityOpt().IsSet() || zeroed.OpacityOpt().Value() != 0 {
			t.Fatal("Opacity(0) must be set")
		}
		if !zeroed.OrderOpt().IsSet() || zeroed.OrderOpt().Value() != 0 {
			t.Fatal("Order(0) must be set")
		}
		if !zeroed.PaddingOpt().IsSet() || zeroed.PaddingOpt().Value() != EdgeAll(0) {
			t.Fatal("Padding(0) must be set")
		}
		if !zeroed.WidthOpt().IsSet() || zeroed.WidthOpt().Value() != Auto {
			t.Fatal("Width(Auto) must be set")
		}
		if !zeroed.AnimationOpt().IsSet() || zeroed.AnimationOpt().Value() != nil {
			t.Fatal("Animation(nil) must be set")
		}

		merged := nonZero.Merge(zeroed)
		c := merged.Apply(DefaultStyle())
		if c.Display != DisplayBlock || c.Opacity != 0 || c.Order != 0 ||
			c.Padding != EdgeAll(0) || c.Margin != EdgeAll(0) ||
			c.Width != Auto || c.Height != Auto ||
			c.GridColumnGap != 0 || c.Animation != nil || c.BackdropFilter.IsSet() {
			t.Fatalf("merged/applied zeroed values mismatch: display=%v opacity=%v order=%d pad=%+v mar=%+v w=%v h=%v colGap=%d anim=%v bf=%v",
				c.Display, c.Opacity, c.Order, c.Padding, c.Margin, c.Width, c.Height, c.GridColumnGap, c.Animation, c.BackdropFilter)
		}

		raw, err := zeroed.MarshalJSON()
		if err != nil {
			t.Fatalf("MarshalJSON: %v", err)
		}
		var m map[string]any
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatalf("Unmarshal: %v", err)
		}
		for _, k := range []string{"Display", "Opacity", "Order", "Padding", "Margin", "Width", "Height", "GridColumnGap", "Animation", "BackdropFilter"} {
			if _, ok := m[k]; !ok {
				t.Errorf("expected explicit zero/nil key %q in MarshalJSON output: %v", k, m)
			}
		}
	})
}

func TestStyle_ZeroAllocPaths(t *testing.T) {
	fg := color.Color(color.RGBA{R: 200, G: 200, B: 200, A: 255})
	bg := color.Color(color.RGBA{R: 20, G: 20, B: 20, A: 255})
	base := S().Display(DisplayFlex).FlexDirection(FlexColumn).Gap(1).Width(Pct(100)).Padding(1).Foreground(fg).Background(bg)
	over := S().Bold(true).Gap(2)
	withSB := base.ScrollbarY(true)
	withCur := base.Cursor(Cursor{Shape: Some(CursorBar)})
	withBorder := base.Border(true)
	withGrid := base.GridColumnGap(2)
	withEff := base.MixBlendMode(BlendMultiply)
	def := DefaultStyle()

	if n := testing.AllocsPerRun(100, func() {
		_ = S().Display(DisplayFlex).FlexDirection(FlexColumn).Gap(1).Width(Pct(100)).Padding(1).Foreground(fg).Background(bg).Bold(true)
	}); n != 0 {
		t.Errorf("hot Style builder allocs = %v, want 0", n)
	}
	if n := testing.AllocsPerRun(100, func() {
		_ = base.Merge(over)
	}); n != 0 {
		t.Errorf("hot Style.Merge allocs = %v, want 0", n)
	}
	if n := testing.AllocsPerRun(100, func() {
		_ = base.Apply(def)
	}); n != 0 {
		t.Errorf("hot Style.Apply allocs = %v, want 0", n)
	}
	for _, tc := range []struct {
		name string
		a, b Style
	}{
		{"scrollbar left-only", withSB, over},
		{"scrollbar right-only", base, withSB},
		{"cursor left-only", withCur, over},
		{"cursor right-only", base, withCur},
		{"border left-only", withBorder, over},
		{"border right-only", base, withBorder},
		{"grid left-only", withGrid, over},
		{"grid right-only", base, withGrid},
		{"effects left-only", withEff, over},
		{"effects right-only", base, withEff},
	} {
		if n := testing.AllocsPerRun(100, func() {
			_ = tc.a.Merge(tc.b)
		}); n != 0 {
			t.Errorf("one-sided cold Merge (%s) allocs = %v, want 0", tc.name, n)
		}
	}
}

func BenchmarkStyle_BuildHot(b *testing.B) {
	fg := color.Color(color.RGBA{R: 200, G: 200, B: 200, A: 255})
	bg := color.Color(color.RGBA{R: 30, G: 30, B: 30, A: 255})
	var sink Style
	b.ReportAllocs()
	for b.Loop() {
		sink = S().
			Display(DisplayFlex).
			FlexDirection(FlexColumn).
			JustifyContent(JustifyStart).
			AlignItems(AlignStretch).
			Gap(1).
			Width(Pct(100)).
			Padding(1, 2).
			Foreground(fg).
			Background(bg).
			Bold(true)
	}
	_ = sink
}

func BenchmarkStyle_ApplyHot(b *testing.B) {
	fg := color.Color(color.RGBA{R: 200, G: 200, B: 200, A: 255})
	bg := color.Color(color.RGBA{R: 30, G: 30, B: 30, A: 255})
	s := S().
		Display(DisplayFlex).
		FlexDirection(FlexColumn).
		JustifyContent(JustifyStart).
		AlignItems(AlignStretch).
		Gap(1).
		Width(Pct(100)).
		Padding(1, 2).
		Foreground(fg).
		Background(bg).
		Bold(true)
	base := DefaultStyle()
	var sink Computed
	b.ReportAllocs()
	for b.Loop() {
		sink = s.Apply(base)
	}
	_ = sink
}

func TestDifferentialCOWZeroAlloc(t *testing.T) {
	tracks := []GridTrackSize{Fr(1), Fr(2)}
	base := S().
		Border(SingleBorder()).
		GridColumnGap(2).
		GridTemplateColumns(tracks...).
		TranslateX(Cells(4)).
		MixBlendMode(BlendMultiply).
		ScrollbarX(true).
		ScrollbarY(true).
		Cursor(Cursor{Shape: Some(CursorBar), Blink: Some(true)})

	// 1. No-op setters preserve pointer identity and allocate 0 times.
	if got := base.Border(SingleBorder()); got.border != base.border {
		t.Error("no-op Border allocated new border pointer")
	}
	if got := base.GridColumnGap(2); got.grid != base.grid {
		t.Error("no-op GridColumnGap allocated new grid pointer")
	}
	if got := base.TranslateX(Cells(4)); got.effects != base.effects {
		t.Error("no-op TranslateX allocated new effects pointer")
	}
	if got := base.MixBlendMode(BlendMultiply); got.effects != base.effects {
		t.Error("no-op MixBlendMode allocated new effects pointer")
	}
	if got := base.ScrollbarX(true); got.scrollbar != base.scrollbar {
		t.Error("no-op ScrollbarX allocated new scrollbar pointer")
	}
	if got := base.Cursor(Cursor{Shape: Some(CursorBar), Blink: Some(true)}); got.cursor != base.cursor {
		t.Error("no-op Cursor allocated new cursor pointer")
	}

	var sink Style
	if allocs := testing.AllocsPerRun(100, func() {
		sink = base.GridColumnGap(2).TranslateX(Cells(4)).MixBlendMode(BlendMultiply).ScrollbarX(true).Cursor(Cursor{Shape: Some(CursorBar), Blink: Some(true)})
	}); allocs != 0 {
		t.Errorf("no-op cold setters allocated %g times, want 0", allocs)
	}

	// 2. Dominating merge reuses override pointer with 0 allocs.
	domEffects := S().TranslateX(Cells(8)).MixBlendMode(BlendScreen)
	domSB := S().ScrollbarX(false).ScrollbarY(false)
	domCur := S().Cursor(Cursor{Shape: Some(CursorBlock), Blink: Some(false)})
	if merged := base.Merge(domEffects); merged.effects != domEffects.effects {
		t.Error("dominating effects merge should reuse override pointer")
	}
	if merged := base.Merge(domSB); merged.scrollbar != domSB.scrollbar {
		t.Error("dominating scrollbar merge should reuse override pointer")
	}
	if merged := base.Merge(domCur); merged.cursor != domCur.cursor {
		t.Error("dominating cursor merge should reuse override pointer")
	}
	if allocs := testing.AllocsPerRun(100, func() {
		sink = base.Merge(domEffects).Merge(domSB).Merge(domCur)
	}); allocs != 0 {
		t.Errorf("dominating cold merges allocated %g times, want 0", allocs)
	}

	// 3. Equal-value subset merge reuses base pointer with 0 allocs.
	sameSubset := S().MixBlendMode(BlendMultiply).ScrollbarX(true).GridColumnGap(2).Cursor(Cursor{Shape: Some(CursorBar)})
	if merged := base.Merge(sameSubset); merged.effects != base.effects || merged.scrollbar != base.scrollbar || merged.grid != base.grid || merged.cursor != base.cursor {
		t.Error("unchanged subset merge should reuse base pointers")
	}
	if allocs := testing.AllocsPerRun(100, func() {
		sink = base.Merge(sameSubset)
	}); allocs != 0 {
		t.Errorf("unchanged subset merge allocated %g times, want 0", allocs)
	}
	_ = sink
}
