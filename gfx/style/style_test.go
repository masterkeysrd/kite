package style

import (
	"encoding/json"
	"slices"
	"testing"
	"time"
	"unsafe"
)

func TestStyleBackgroundClip(t *testing.T) {
	if S().BackgroundClipOpt().IsSet() {
		t.Fatal("unset clip reported as explicit")
	}
	for _, clip := range []BackgroundClip{
		BackgroundClipBorderBox, BackgroundClipPaddingBox, BackgroundClipContentBox,
	} {
		t.Run(clip.String(), func(t *testing.T) {
			s := S().BackgroundClip(clip)
			if s.BackgroundClipOpt() != Some(clip) {
				t.Errorf("unexpected declaration: %v", s.BackgroundClipOpt())
			}
			from := S().BackgroundClip((clip + 1) % 3)
			if from.Equal(s) || !from.Merge(s).Equal(s) || !s.Merge(S()).Equal(s) {
				t.Error("incorrect sparse merge or equality")
			}
			rule := from.Hover(&s).HoverOpt().Value()
			if rule == nil {
				t.Fatal("missing hover style")
			}
			after := rule.Apply(from.Apply(DefaultStyle()))
			if after.BackgroundClip != clip || after != s.Apply(DefaultStyle()) {
				t.Errorf("hover clip = %v, want %v", after.BackgroundClip, clip)
			}
		})
	}
}

func TestSparseStyles(t *testing.T) {
	unset := None[float32]()
	zero := Some(float32(0))
	if unset.IsSet() || !zero.IsSet() || unset.UnwrapOr(9) != 9 {
		t.Fatal("unset and explicit zero must remain distinct")
	}
	base := S().Width(Px(12.5)).Opacity(1)
	merged := base.Merge(S().Opacity(0))
	c := merged.Apply(DefaultStyle())
	if c.Width != Px(12.5) ||
		c.Opacity != 0 ||
		c.FontFamily != "sans-serif" ||
		base.OpacityOpt().Value() != 1 {
		t.Fatalf("unexpected merged style: %+v", c)
	}
}

func TestHex(t *testing.T) {
	for _, tc := range []struct {
		hex  string
		want Color
	}{
		{"#abc", RGB(170, 187, 204)},
		{"#abcd", RGBA(170, 187, 204, 221)},
		{"#112233", RGB(17, 34, 51)},
		{"#11223344", RGBA(17, 34, 51, 68)},
		{"invalid", Transparent},
	} {
		t.Run(tc.hex, func(t *testing.T) {
			if got := Hex(tc.hex); got != tc.want {
				t.Errorf("got %v; want %v", got, tc.want)
			}
		})
	}
}

func TestInterpolate(t *testing.T) {
	from := S().
		Width(Px(10)).
		Height(Pct(20)).
		Border(BorderRounded(1, Black, 2)).
		Padding(2).
		FontSize(12).
		Opacity(0).
		BoxShadow(BoxShadow{})
	to := S().
		Width(Px(15)).
		Height(Pct(80)).
		Border(BorderRounded(3, White, 6)).
		Padding(6).
		FontSize(20).
		Opacity(1).
		BoxShadow(BoxShadow{Blur: 8})

	c := Interpolate(from, to, 0.5).Apply(DefaultStyle())
	if c.Width != Px(12.5) ||
		c.Height != Pct(50) ||
		c.Border != BorderRounded(2, RGB(128, 128, 128), 4) ||
		c.Padding != EdgesAll(4) ||
		c.FontSize != 16 ||
		c.Opacity != 0.5 ||
		c.BoxShadow.Blur != 4 {
		t.Errorf("unexpected midpoint: %+v", c)
	}
}

func TestPseudoStates(t *testing.T) {
	fw := S().Outline(Outline{Width: 1, Color: Hex("#116f73")})
	ch := S().Background(Hex("#00aa00"))
	ind := S().Background(Hex("#aaaa00"))

	s := S().FocusWithin(&fw).Checked(&ch).Indeterminate(&ind)
	if s.FocusWithinOpt().Value() != &fw {
		t.Fatal("FocusWithinOpt mismatch")
	}
	if s.CheckedOpt().Value() != &ch {
		t.Fatal("CheckedOpt mismatch")
	}
	if s.IndeterminateOpt().Value() != &ind {
		t.Fatal("IndeterminateOpt mismatch")
	}

	ch2 := S().Background(Hex("#005500"))
	merged := s.Merge(S().Checked(&ch2))
	if merged.CheckedOpt().Value() != &ch2 || merged.FocusWithinOpt().Value() != &fw || merged.IndeterminateOpt().Value() != &ind {
		t.Fatal("Merge did not preserve/override new pseudo rules cleanly")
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
	if PseudoNone.Names() != nil {
		t.Errorf("PseudoNone.Names() = %v, want nil", PseudoNone.Names())
	}

	for _, tc := range []struct {
		in   string
		want PseudoState
		ok   bool
	}{
		{"hover", PseudoHover, true},
		{":hover", PseudoHover, true},
		{":FOCUS-VISIBLE", PseudoFocusVisible, true},
		{"focus-within", PseudoFocusWithin, true},
		{":active", PseudoActive, true},
		{"checked", PseudoChecked, true},
		{":Indeterminate", PseudoIndeterminate, true},
		{"disabled", PseudoDisabled, true},
		{"unknown", PseudoNone, false},
		{"", PseudoNone, false},
	} {
		got, ok := ParsePseudoState(tc.in)
		if ok != tc.ok || got != tc.want {
			t.Errorf("ParsePseudoState(%q) = (%v, %v), want (%v, %v)", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

func TestPaddingAndMarginShorthand(t *testing.T) {
	tests := []struct {
		name string
		args []float32
		want Edges
	}{
		{"0 args", nil, Edges{}},
		{"1 arg", []float32{12}, Edges{Top: 12, Right: 12, Bottom: 12, Left: 12}},
		{"2 args (vert, horiz)", []float32{8, 16}, Edges{Top: 8, Right: 16, Bottom: 8, Left: 16}},
		{"3 args (top, horiz, bottom)", []float32{4, 12, 20}, Edges{Top: 4, Right: 12, Bottom: 20, Left: 12}},
		{"4 args (TRBL)", []float32{1, 2, 3, 4}, Edges{Top: 1, Right: 2, Bottom: 3, Left: 4}},
		{"5+ args (uses first 4)", []float32{1, 2, 3, 4, 99}, Edges{Top: 1, Right: 2, Bottom: 3, Left: 4}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := S().Padding(tc.args...).PaddingOpt()
			if !p.IsSet() || p.Value() != tc.want {
				t.Errorf("Padding(%v) = %+v, want %+v", tc.args, p.Value(), tc.want)
			}
			m := S().Margin(tc.args...).MarginOpt()
			if !m.IsSet() || m.Value() != tc.want {
				t.Errorf("Margin(%v) = %+v, want %+v", tc.args, m.Value(), tc.want)
			}
		})
	}
}

func TestPaddingAndMarginPerSideHelpers(t *testing.T) {
	p := S().
		Padding(10).
		PaddingTop(1).
		PaddingRight(2).
		PaddingBottom(3).
		PaddingLeft(4)
	if got := p.PaddingOpt().Value(); got != (Edges{Top: 1, Right: 2, Bottom: 3, Left: 4}) {
		t.Errorf("Padding per-side = %+v, want {1 2 3 4}", got)
	}
	phv := S().PaddingHorizontal(14).PaddingVertical(6)
	if got := phv.PaddingOpt().Value(); got != (Edges{Top: 6, Right: 14, Bottom: 6, Left: 14}) {
		t.Errorf("PaddingHorizontal/Vertical = %+v, want {6 14 6 14}", got)
	}

	m := S().
		Margin(10).
		MarginTop(5).
		MarginRight(6).
		MarginBottom(7).
		MarginLeft(8)
	if got := m.MarginOpt().Value(); got != (Edges{Top: 5, Right: 6, Bottom: 7, Left: 8}) {
		t.Errorf("Margin per-side = %+v, want {5 6 7 8}", got)
	}
	mhv := S().MarginVertical(9).MarginHorizontal(18)
	if got := mhv.MarginOpt().Value(); got != (Edges{Top: 9, Right: 18, Bottom: 9, Left: 18}) {
		t.Errorf("MarginVertical/Horizontal = %+v, want {9 18 9 18}", got)
	}
}

func TestGapAndGridGap(t *testing.T) {
	tests := []struct {
		name string
		args []float32
		want Gap
	}{
		{"0 args", nil, Gap{}},
		{"1 arg", []float32{12}, Gap{Row: 12, Column: 12}},
		{"2 args (row, col)", []float32{8, 16}, Gap{Row: 8, Column: 16}},
		{"3+ args (uses first 2)", []float32{4, 10, 99}, Gap{Row: 4, Column: 10}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := S().Gap(tc.args...).GapOpt().Value(); got != tc.want {
				t.Errorf("Gap(%v) = %+v, want %+v", tc.args, got, tc.want)
			}
			if got := S().GridGap(tc.args...).GridGapOpt().Value(); got != tc.want {
				t.Errorf("GridGap(%v) = %+v, want %+v", tc.args, got, tc.want)
			}
		})
	}

	chainedGap := S().RowGap(6).ColumnGap(14)
	if got := chainedGap.GapOpt().Value(); got != (Gap{Row: 6, Column: 14}) {
		t.Errorf("RowGap+ColumnGap = %+v, want {6 14}", got)
	}
	overrideRow := S().Gap(10).RowGap(4)
	if got := overrideRow.GapOpt().Value(); got != (Gap{Row: 4, Column: 10}) {
		t.Errorf("Gap(10).RowGap(4) = %+v, want {4 10}", got)
	}

	chainedGridGap := S().GridRowGap(5).GridColumnGap(15)
	if got := chainedGridGap.GridGapOpt().Value(); got != (Gap{Row: 5, Column: 15}) {
		t.Errorf("GridRowGap+GridColumnGap = %+v, want {5 15}", got)
	}
	overrideGridCol := S().GridGap(10).GridColumnGap(20)
	if got := overrideGridCol.GridGapOpt().Value(); got != (Gap{Row: 10, Column: 20}) {
		t.Errorf("GridGap(10).GridColumnGap(20) = %+v, want {10 20}", got)
	}
}

func TestGridHelpersAndTracks(t *testing.T) {
	s := S().
		GridTemplateColumns(Fr(1), Px(120), Fr(2)).
		GridTemplateRows(Repeat(2, Px(40))...).
		GridColumn(GridLine(2)).
		GridRow(Span(3))

	cols := s.GridTemplateColumnsOpt().Value()
	if !slices.Equal(cols, []GridTrackSize{Fr(1), Px(120), Fr(2)}) {
		t.Errorf("GridTemplateColumns = %+v", cols)
	}
	rows := s.GridTemplateRowsOpt().Value()
	if !slices.Equal(rows, []GridTrackSize{Px(40), Px(40)}) {
		t.Errorf("GridTemplateRows = %+v", rows)
	}
	if got := s.GridColumnOpt().Value(); got != (GridPlacement{Start: 2}) {
		t.Errorf("GridColumn = %+v, want {Start: 2}", got)
	}
	if got := s.GridRowOpt().Value(); got != (GridPlacement{Span: 3}) {
		t.Errorf("GridRow = %+v, want {Span: 3}", got)
	}
	if got := GridArea(1, 4); got != (GridPlacement{Start: 1, End: 4}) {
		t.Errorf("GridArea(1, 4) = %+v, want {Start: 1, End: 4}", got)
	}
}

func TestFlexShorthand(t *testing.T) {
	tests := []struct {
		name  string
		style Style
		want  FlexItem
	}{
		{"1 arg grow", S().Flex(1), FlexItem{Grow: 1, Shrink: 1, Basis: Auto}},
		{"1 arg fractional grow", S().Flex(1.5), FlexItem{Grow: 1.5, Shrink: 1, Basis: Auto}},
		{"2 args int shrink", S().Flex(0, 0), FlexItem{Grow: 0, Shrink: 0, Basis: Auto}},
		{"2 args float32 shrink", S().Flex(1, float32(0.5)), FlexItem{Grow: 1, Shrink: 0.5, Basis: Auto}},
		{"2 args float64 shrink", S().Flex(1, 2.5), FlexItem{Grow: 1, Shrink: 2.5, Basis: Auto}},
		{"2 args Dimension basis", S().Flex(1, Px(160)), FlexItem{Grow: 1, Shrink: 1, Basis: Px(160)}},
		{"3 args grow shrink basis", S().Flex(2, 0, Px(100)), FlexItem{Grow: 2, Shrink: 0, Basis: Px(100)}},
		{"3 args float shrink basis", S().Flex(1, 0.25, Pct(50)), FlexItem{Grow: 1, Shrink: 0.25, Basis: Pct(50)}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.style.FlexOpt()
			if !got.IsSet() || got.Value() != tc.want {
				t.Errorf("Flex = %+v, want %+v", got.Value(), tc.want)
			}
		})
	}
}

func TestFlexShorthandPanicsOnInvalidArgs(t *testing.T) {
	for _, tc := range []struct {
		name string
		fn   func()
	}{
		{"too many args", func() { S().Flex(1, 1, Px(0), "extra") }},
		{"bad shrink type", func() { S().Flex(1, "bad") }},
		{"bad basis type", func() { S().Flex(1, 1, "bad") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatalf("expected panic for %s", tc.name)
				}
			}()
			tc.fn()
		})
	}
}

func TestComputedSize(t *testing.T) {
	if sz := unsafe.Sizeof(Computed{}); sz > 384 {
		t.Fatalf("Computed size = %d bytes, want <= 384", sz)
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

	raw, err := json.Marshal(col)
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

func TestColdGroupCopyOnWriteImmutability(t *testing.T) {
	t.Run("grid", func(t *testing.T) {
		base := S().
			GridGap(4).
			GridTemplateColumns(Fr(1)).
			GridTemplateRows(Px(20)).
			GridColumn(GridLine(1)).
			GridRow(Span(1))
		a := base.GridGap(8).GridRowGap(10).GridColumn(GridLine(2))
		b := base.GridGap(16).GridColumnGap(24).GridTemplateColumns(Fr(2), Fr(1)).GridRow(Span(3))
		shared := S().Width(Px(100)).Merge(base)
		branched := shared.GridGap(32)

		if got := base.GridGapOpt().Value(); got != (Gap{Row: 4, Column: 4}) {
			t.Fatalf("base.GridGap mutated: %+v", got)
		}
		if got := base.GridColumnOpt().Value(); got != GridLine(1) {
			t.Fatalf("base.GridColumn mutated: %+v", got)
		}
		if got := base.GridRowOpt().Value(); got != Span(1) {
			t.Fatalf("base.GridRow mutated: %+v", got)
		}
		if got := base.GridTemplateColumnsOpt().Value(); !slices.Equal(got, []GridTrackSize{Fr(1)}) {
			t.Fatalf("base.GridTemplateColumns mutated: %+v", got)
		}
		if got := a.GridGapOpt().Value(); got != (Gap{Row: 10, Column: 8}) {
			t.Fatalf("a.GridGap = %+v, want {10 8}", got)
		}
		if got := b.GridGapOpt().Value(); got != (Gap{Row: 16, Column: 24}) {
			t.Fatalf("b.GridGap = %+v, want {16 24}", got)
		}
		if got := shared.GridGapOpt().Value(); got != (Gap{Row: 4, Column: 4}) {
			t.Fatalf("shared.GridGap mutated by branch: %+v", got)
		}
		if got := branched.GridGapOpt().Value(); got != (Gap{Row: 32, Column: 32}) {
			t.Fatalf("branched.GridGap = %+v, want {32 32}", got)
		}
	})

	t.Run("effects", func(t *testing.T) {
		anim1 := &Animation{Duration: time.Second}
		anim2 := &Animation{Duration: 2 * time.Second}
		base := S().
			BoxShadow(BoxShadow{Blur: 4, Color: Black}).
			Outline(Outline{Width: 1, Color: Black}).
			TranslateX(Px(2)).
			Animation(anim1).
			MixBlendMode(BlendMultiply).
			BackdropFilter(BackdropBlur(4))
		a := base.
			BoxShadow(BoxShadow{Blur: 8, Color: White}).
			TranslateY(Px(6)).
			Animation(anim2).
			MixBlendMode(BlendScreen)
		b := base.
			Outline(Outline{Width: 3, Color: White}).
			Translate(Px(10), Px(20)).
			Animation(nil).
			BackdropFilter(BackdropBrightness(0.5))
		shared := S().Width(Px(50)).Merge(base)
		branched := shared.BoxShadow(BoxShadow{Blur: 12})
		mid := Interpolate(base, a, 0.5)

		if base.BoxShadowOpt().Value().Blur != 4 {
			t.Fatalf("base.BoxShadow mutated: %+v", base.BoxShadowOpt().Value())
		}
		if base.OutlineOpt().Value().Width != 1 {
			t.Fatalf("base.Outline mutated: %+v", base.OutlineOpt().Value())
		}
		if base.TransformOpt().Value() != TranslateX(Px(2)) {
			t.Fatalf("base.Transform mutated: %+v", base.TransformOpt().Value())
		}
		if base.AnimationOpt().Value() != anim1 {
			t.Fatalf("base.Animation mutated: %v", base.AnimationOpt().Value())
		}
		if base.MixBlendModeOpt().Value() != BlendMultiply {
			t.Fatalf("base.MixBlendMode mutated: %v", base.MixBlendModeOpt().Value())
		}
		if base.BackdropFilterOpt().Value().BlurRadius() != 4 {
			t.Fatalf("base.BackdropFilter mutated: %+v", base.BackdropFilterOpt().Value())
		}
		if a.TransformOpt().Value() != Translate(Px(2), Px(6)) {
			t.Fatalf("a.Transform = %+v", a.TransformOpt().Value())
		}
		if b.AnimationOpt().Value() != nil || !b.AnimationOpt().IsSet() {
			t.Fatalf("b.Animation = %+v, want Some(nil)", b.AnimationOpt())
		}
		if shared.BoxShadowOpt().Value().Blur != 4 {
			t.Fatalf("shared.BoxShadow mutated by branch: %+v", shared.BoxShadowOpt().Value())
		}
		if branched.BoxShadowOpt().Value().Blur != 12 {
			t.Fatalf("branched.BoxShadow = %+v", branched.BoxShadowOpt().Value())
		}
		if mid.BoxShadowOpt().Value().Blur != 6 {
			t.Fatalf("mid.BoxShadow.Blur = %v, want 6", mid.BoxShadowOpt().Value().Blur)
		}
	})

	t.Run("scrollbar", func(t *testing.T) {
		base := S().
			ScrollbarMode(ScrollbarClassic).
			ScrollbarWidth(10).
			ScrollbarX(true)
		a := base.ScrollbarMode(ScrollbarOverlay).ScrollbarWidth(8).ScrollbarY(false)
		b := base.ScrollbarColor(Hex("#112233"), Hex("#eeeeee")).ScrollbarX(false)
		c := base.Scrollbar(Scrollbar{Radius: Some(float32(6))})
		shared := S().Width(Px(100)).Merge(base)
		branched := shared.ScrollbarWidth(20)

		if sb := base.ScrollbarOpt().Value(); sb.Mode.Value() != ScrollbarClassic || sb.Width.Value() != 10 || !sb.X.Value() || sb.Y.IsSet() {
			t.Fatalf("base.Scrollbar mutated: %+v", sb)
		}
		if sb := a.ScrollbarOpt().Value(); sb.Mode.Value() != ScrollbarOverlay || sb.Width.Value() != 8 || sb.Y.Value() {
			t.Fatalf("a.Scrollbar = %+v", sb)
		}
		if sb := b.ScrollbarOpt().Value(); sb.ThumbColor.Value() != Hex("#112233") || sb.X.Value() {
			t.Fatalf("b.Scrollbar = %+v", sb)
		}
		if sb := c.ScrollbarOpt().Value(); sb.Radius.Value() != 6 || sb.Width.IsSet() {
			t.Fatalf("c.Scrollbar = %+v", sb)
		}
		if shared.ScrollbarOpt().Value().Width.Value() != 10 {
			t.Fatalf("shared.Scrollbar mutated by branch: %+v", shared.ScrollbarOpt().Value())
		}
		if branched.ScrollbarOpt().Value().Width.Value() != 20 {
			t.Fatalf("branched.Scrollbar = %+v", branched.ScrollbarOpt().Value())
		}
	})

	t.Run("pseudo", func(t *testing.T) {
		h1 := S().Background(Black)
		h2 := S().Background(White)
		f1 := S().Opacity(0.8)
		a1 := S().Opacity(0.5)

		base := S().Hover(&h1).Focus(&f1)
		a := base.Hover(&h2).Active(&a1)
		b := base.Hover(nil).Disabled(&a1)
		shared := S().Width(Px(80)).Merge(base)
		branched := shared.Focus(nil)

		if base.HoverOpt().Value() != &h1 || base.FocusOpt().Value() != &f1 || base.ActiveOpt().IsSet() || base.DisabledOpt().IsSet() {
			t.Fatalf("base pseudo mutated: hover=%v focus=%v", base.HoverOpt(), base.FocusOpt())
		}
		if a.HoverOpt().Value() != &h2 || a.FocusOpt().Value() != &f1 || a.ActiveOpt().Value() != &a1 {
			t.Fatalf("a pseudo mismatch")
		}
		if !b.HoverOpt().IsSet() || b.HoverOpt().Value() != nil || b.DisabledOpt().Value() != &a1 {
			t.Fatalf("b pseudo mismatch: hover=%+v", b.HoverOpt())
		}
		if shared.FocusOpt().Value() != &f1 {
			t.Fatalf("shared.Focus mutated by branch: %+v", shared.FocusOpt())
		}
		if !branched.FocusOpt().IsSet() || branched.FocusOpt().Value() != nil {
			t.Fatalf("branched.Focus = %+v, want Some(nil)", branched.FocusOpt())
		}
	})
}

func TestExplicitZeroAndNilValues(t *testing.T) {
	empty := S()

	t.Run("Opacity(0)", func(t *testing.T) {
		s := S().Opacity(0)
		if !s.OpacityOpt().IsSet() || s.OpacityOpt().Value() != 0 {
			t.Fatalf("OpacityOpt = %+v, want Some(0)", s.OpacityOpt())
		}
		if s.Equal(empty) || empty.Equal(s) {
			t.Fatal("Opacity(0) must not equal empty Style")
		}
		if !s.Equal(S().Opacity(0)) {
			t.Fatal("identical Opacity(0) styles must compare equal")
		}
		merged := S().Opacity(0.75).Merge(s)
		if merged.OpacityOpt().Value() != 0 {
			t.Fatalf("Merge did not override Opacity with 0: %+v", merged.OpacityOpt())
		}
		if c := s.Apply(DefaultStyle()); c.Opacity != 0 {
			t.Fatalf("Apply Opacity(0) = %v, want 0", c.Opacity)
		}
		raw, err := json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]any
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatal(err)
		}
		if v, ok := m["Opacity"]; !ok || v != float64(0) {
			t.Fatalf("MarshalJSON Opacity(0) = %v (present=%v)", v, ok)
		}
	})

	t.Run("Order(0)", func(t *testing.T) {
		s := S().Order(0)
		if !s.OrderOpt().IsSet() || s.OrderOpt().Value() != 0 {
			t.Fatalf("OrderOpt = %+v, want Some(0)", s.OrderOpt())
		}
		if s.Equal(empty) {
			t.Fatal("Order(0) must not equal empty Style")
		}
		merged := S().Order(5).Merge(s)
		if merged.OrderOpt().Value() != 0 {
			t.Fatalf("Merge did not override Order with 0: %+v", merged.OrderOpt())
		}
		base := DefaultStyle()
		base.Order = 5
		if c := s.Apply(base); c.Order != 0 {
			t.Fatalf("Apply Order(0) = %v, want 0", c.Order)
		}
	})

	t.Run("Padding(0) and Width(Auto)", func(t *testing.T) {
		s := S().Padding(0).Width(Auto)
		if !s.PaddingOpt().IsSet() || s.PaddingOpt().Value() != (Edges{}) {
			t.Fatalf("PaddingOpt = %+v, want Some(Edges{})", s.PaddingOpt())
		}
		if !s.WidthOpt().IsSet() || s.WidthOpt().Value() != Auto {
			t.Fatalf("WidthOpt = %+v, want Some(Auto)", s.WidthOpt())
		}
		if s.Equal(empty) {
			t.Fatal("Padding(0).Width(Auto) must not equal empty Style")
		}
		merged := S().Padding(12).Width(Px(100)).Merge(s)
		c := merged.Apply(DefaultStyle())
		if c.Padding != (Edges{}) || c.Width != Auto {
			t.Fatalf("Apply merged zero box = padding:%+v width:%+v", c.Padding, c.Width)
		}
	})

	t.Run("Animation(nil)", func(t *testing.T) {
		anim := &Animation{Duration: time.Second}
		s := S().Animation(nil)
		if !s.AnimationOpt().IsSet() || s.AnimationOpt().Value() != nil {
			t.Fatalf("AnimationOpt = %+v, want Some(nil)", s.AnimationOpt())
		}
		if s.Equal(empty) || empty.Equal(s) {
			t.Fatal("Animation(nil) must not equal empty Style")
		}
		if !s.Equal(S().Animation(nil)) {
			t.Fatal("identical Animation(nil) styles must compare equal")
		}
		if s.Equal(S().Animation(anim)) {
			t.Fatal("Animation(nil) must not equal Animation(anim)")
		}
		merged := S().Animation(anim).Merge(s)
		if !merged.AnimationOpt().IsSet() || merged.AnimationOpt().Value() != nil {
			t.Fatalf("Merge did not clear Animation with nil: %+v", merged.AnimationOpt())
		}
		base := DefaultStyle()
		base.Animation = anim
		if c := s.Apply(base); c.Animation != nil {
			t.Fatalf("Apply Animation(nil) = %v, want nil", c.Animation)
		}
	})

	t.Run("Hover(nil) and pseudo nil overrides", func(t *testing.T) {
		h := S().Background(Black)
		s := S().Hover(nil)
		if !s.HoverOpt().IsSet() || s.HoverOpt().Value() != nil {
			t.Fatalf("HoverOpt = %+v, want Some(nil)", s.HoverOpt())
		}
		if s.Equal(empty) || empty.Equal(s) {
			t.Fatal("Hover(nil) must not equal empty Style")
		}
		if !s.Equal(S().Hover(nil)) {
			t.Fatal("identical Hover(nil) styles must compare equal")
		}
		if s.Equal(S().Hover(&h)) {
			t.Fatal("Hover(nil) must not equal Hover(&h)")
		}
		merged := S().Hover(&h).Merge(s)
		if !merged.HoverOpt().IsSet() || merged.HoverOpt().Value() != nil {
			t.Fatalf("Merge did not override Hover with nil: %+v", merged.HoverOpt())
		}
		// MarshalJSON omits nil pseudo entries (matching prior behavior).
		raw, err := json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]any
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatal(err)
		}
		if _, ok := m["Pseudo"]; ok {
			t.Fatalf("Hover(nil) should omit Pseudo in JSON, got %v", m)
		}
	})

	t.Run("Scrollbar(Scrollbar{})", func(t *testing.T) {
		s := S().Scrollbar(Scrollbar{})
		if !s.ScrollbarOpt().IsSet() {
			t.Fatal("Scrollbar(Scrollbar{}) must report ScrollbarOpt().IsSet() == true")
		}
		if s.Equal(empty) || empty.Equal(s) {
			t.Fatal("Scrollbar(Scrollbar{}) must not equal empty Style")
		}
		if !s.Equal(S().Scrollbar(Scrollbar{})) {
			t.Fatal("identical Scrollbar(Scrollbar{}) must compare equal")
		}
	})
}

func TestGroupedMergeApplyEqualMarshalJSON(t *testing.T) {
	hover := S().Background(Hex("#222222"))
	anim := &Animation{Duration: 300 * time.Millisecond}

	full := S().
		Display(DisplayFlex).
		ListStyleType(ListStyleDisc).
		Width(Px(200)).
		Height(Px(100)).
		MinWidth(Px(50)).
		MaxWidth(Px(400)).
		MinHeight(Px(20)).
		MaxHeight(Px(300)).
		Padding(8, 12).
		Margin(4).
		OverflowX(OverflowHidden).
		OverflowY(OverflowAuto).
		BorderCollapse(BorderCollapse).
		Cursor(CursorPointer).
		FlexDirection(FlexColumn).
		FlexWrap(FlexWrapOn).
		JustifyContent(JustifyBetween).
		AlignItems(AlignCenter).
		AlignContent(AlignStart).
		AlignSelf(AlignEnd).
		Gap(6, 10).
		Flex(1, 0, Px(50)).
		Order(2).
		FontFamily("monospace").
		FontSize(16).
		LineHeight(22).
		FontWeight(FontWeightBold).
		FontStyle(FontStyleItalic).
		TextAlign(TextAlignCenter).
		TextWrap(TextWrapChar).
		TextOverflow(TextOverflowEllipsis).
		WhiteSpace(WhiteSpacePreWrap).
		WordBreak(WordBreakBreakAll).
		OverflowWrap(OverflowWrapBreakWord).
		Color(Hex("#112233")).
		Background(Hex("#fafafa")).
		Border(BorderRounded(2, Black, 6)).
		Opacity(0.9).
		GridGap(8, 12).
		GridTemplateColumns(Fr(1), Px(100)).
		GridTemplateRows(Px(40)).
		GridColumn(GridArea(1, 3)).
		GridRow(Span(2)).
		BoxShadow(BoxShadow{OffsetY: 2, Blur: 6, Color: RGBA(0, 0, 0, 80)}).
		Outline(Outline{Width: 2, Offset: 1, Color: Hex("#0066cc")}).
		Translate(Px(4), Pct(10)).
		Animation(anim).
		MixBlendMode(BlendMultiply).
		BackdropFilter(BackdropBlur(6)).
		ScrollbarMode(ScrollbarOverlay).
		ScrollbarWidth(8).
		Hover(&hover).
		Media(Q().Dark(), S().Background(Black))

	if !full.Equal(full) {
		t.Fatal("full style must equal itself")
	}
	mergedEmpty := S().Merge(full)
	if !mergedEmpty.Equal(full) {
		t.Fatal("S().Merge(full) must equal full")
	}
	mergedInto := full.Merge(S())
	if !mergedInto.Equal(full) {
		t.Fatal("full.Merge(S()) must equal full")
	}

	c := full.Apply(DefaultStyle())
	if c.Display != DisplayFlex ||
		c.ListStyleType != ListStyleDisc ||
		c.Width != Px(200) ||
		c.Height != Px(100) ||
		c.MinWidth != Px(50) ||
		c.MaxWidth != Px(400) ||
		c.MinHeight != Px(20) ||
		c.MaxHeight != Px(300) ||
		c.Padding != EdgesXY(12, 8) ||
		c.Margin != EdgesAll(4) ||
		c.OverflowX != OverflowHidden ||
		c.OverflowY != OverflowAuto ||
		c.BorderCollapse != BorderCollapse ||
		c.Cursor != CursorPointer ||
		c.FlexDirection != FlexColumn ||
		c.FlexWrap != FlexWrapOn ||
		c.JustifyContent != JustifyBetween ||
		c.AlignItems != AlignCenter ||
		c.AlignContent != AlignStart ||
		c.AlignSelf != AlignEnd ||
		c.Gap != (Gap{Row: 6, Column: 10}) ||
		c.Flex != (FlexItem{Grow: 1, Shrink: 0, Basis: Px(50)}) ||
		c.Order != 2 ||
		c.FontFamily != "monospace" ||
		c.FontSize != 16 ||
		c.LineHeight != 22 ||
		c.FontWeight != FontWeightBold ||
		c.FontStyle != FontStyleItalic ||
		c.TextAlign != TextAlignCenter ||
		c.TextWrap != TextWrapChar ||
		c.TextOverflow != TextOverflowEllipsis ||
		c.WhiteSpace != WhiteSpacePreWrap ||
		c.WordBreak != WordBreakBreakAll ||
		c.OverflowWrap != OverflowWrapBreakWord ||
		c.Color != Hex("#112233") ||
		c.Background != Hex("#fafafa") ||
		c.Border != BorderRounded(2, Black, 6) ||
		c.Opacity != 0.9 ||
		c.GridGap != (Gap{Row: 8, Column: 12}) ||
		!slices.Equal(c.GridTemplateColumns.Slice(), []GridTrackSize{Fr(1), Px(100)}) ||
		!slices.Equal(c.GridTemplateRows.Slice(), []GridTrackSize{Px(40)}) ||
		c.GridColumn != GridArea(1, 3) ||
		c.GridRow != Span(2) ||
		c.BoxShadow.Blur != 6 ||
		c.Outline.Width != 2 ||
		c.Transform != Translate(Px(4), Pct(10)) ||
		c.Animation != anim ||
		c.MixBlendMode != BlendMultiply ||
		!c.BackdropFilter.IsSet() || c.Scrollbar.Mode != ScrollbarOverlay || c.Scrollbar.Width != 8 {
		t.Fatalf("Apply did not populate all fields accurately: %+v", c)
	}
	if bf, _ := c.BackdropFilter.Get(); bf.BlurRadius() != 6 {
		t.Fatalf("Apply BackdropFilter blur = %v, want 6", bf.BlurRadius())
	}

	raw, err := json.Marshal(full)
	if err != nil {
		t.Fatalf("MarshalJSON(full): %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("Unmarshal(full): %v", err)
	}
	for _, key := range []string{
		"Display", "ListStyleType", "Width", "Height", "MinWidth", "MaxWidth", "MinHeight", "MaxHeight",
		"Padding", "Margin", "OverflowX", "OverflowY", "BorderCollapse", "Cursor",
		"FlexDirection", "FlexWrap", "JustifyContent", "AlignItems", "AlignContent", "AlignSelf", "Gap", "Flex", "Order",
		"FontFamily", "FontSize", "LineHeight", "FontWeight", "FontStyle",
		"TextAlign", "TextWrap", "TextOverflow", "WhiteSpace", "WordBreak", "OverflowWrap",
		"Color", "Background", "Border", "Opacity",
		"GridGap", "GridTemplateColumns", "GridTemplateRows", "GridColumn", "GridRow",
		"BoxShadow", "Outline", "Transform", "Animation", "MixBlendMode", "BackdropFilter",
		"Scrollbar", "Pseudo", "Media",
	} {
		if _, ok := m[key]; !ok {
			t.Errorf("missing expected JSON key %q", key)
		}
	}
}

var (
	benchStyleSink    Style
	benchComputedSink Computed
)

func BenchmarkStyle_BuildHot(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		benchStyleSink = S().
			Display(DisplayFlex).
			FlexDirection(FlexRow).
			AlignItems(AlignCenter).
			Gap(8).
			Padding(6, 12).
			Width(Px(240)).
			Height(Px(40)).
			Background(Hex("#1e293b")).
			Color(White).
			Border(BorderRounded(1, Hex("#334155"), 6)).
			FontSize(14).
			FontWeight(FontWeightMedium).
			Opacity(1)
	}
}

func BenchmarkStyle_MergeHot(b *testing.B) {
	base := S().
		Display(DisplayFlex).
		FlexDirection(FlexRow).
		AlignItems(AlignCenter).
		Padding(6, 12).
		Background(Hex("#1e293b")).
		Color(White).
		FontSize(14)
	override := S().
		Padding(8, 16).
		Background(Hex("#334155")).
		Opacity(0.95).
		FontWeight(FontWeightBold)
	b.ReportAllocs()
	for b.Loop() {
		benchStyleSink = base.Merge(override)
	}
}

func BenchmarkStyle_ApplyHot(b *testing.B) {
	s := S().
		Display(DisplayFlex).
		FlexDirection(FlexRow).
		AlignItems(AlignCenter).
		Gap(8).
		Padding(6, 12).
		Width(Px(240)).
		Background(Hex("#1e293b")).
		Color(White).
		Border(BorderRounded(1, Hex("#334155"), 6)).
		FontSize(14).
		FontWeight(FontWeightMedium)
	base := DefaultStyle()
	b.ReportAllocs()
	for b.Loop() {
		benchComputedSink = s.Apply(base)
	}
}

func TestDifferentialCOWZeroAlloc(t *testing.T) {
	hoverStyle := S().Background(Hex("#334155"))
	tracks := []GridTrackSize{Fr(1), Fr(2)}
	base := S().
		GridGap(8).
		GridTemplateColumns(tracks...).
		TranslateX(Px(4)).
		MixBlendMode(BlendMultiply).
		ScrollbarMode(ScrollbarOverlay).
		ScrollbarWidth(10).
		Hover(&hoverStyle)

	// 1. No-op setters preserve pointer identity and allocate 0 times.
	if got := base.GridGap(8); got.grid != base.grid {
		t.Error("no-op GridGap allocated new grid pointer")
	}
	if got := base.TranslateX(Px(4)); got.effects != base.effects {
		t.Error("no-op TranslateX allocated new effects pointer")
	}
	if got := base.MixBlendMode(BlendMultiply); got.effects != base.effects {
		t.Error("no-op MixBlendMode allocated new effects pointer")
	}
	if got := base.ScrollbarMode(ScrollbarOverlay); got.scrollbar != base.scrollbar {
		t.Error("no-op ScrollbarMode allocated new scrollbar pointer")
	}
	if got := base.Hover(&hoverStyle); got.pseudo != base.pseudo {
		t.Error("no-op Hover allocated new pseudo pointer")
	}

	if allocs := testing.AllocsPerRun(100, func() {
		benchStyleSink = base.GridGap(8).TranslateX(Px(4)).MixBlendMode(BlendMultiply).ScrollbarMode(ScrollbarOverlay).Hover(&hoverStyle)
	}); allocs != 0 {
		t.Errorf("no-op cold setters allocated %g times, want 0", allocs)
	}

	// 2. Dominating merge reuses override pointer with 0 allocs.
	domEffects := S().TranslateX(Px(12)).MixBlendMode(BlendScreen)
	domSB := S().ScrollbarMode(ScrollbarClassic).ScrollbarWidth(12)
	domPseudo := S().Hover(&hoverStyle)
	if merged := base.Merge(domEffects); merged.effects != domEffects.effects {
		t.Error("dominating effects merge should reuse override pointer")
	}
	if merged := base.Merge(domSB); merged.scrollbar != domSB.scrollbar {
		t.Error("dominating scrollbar merge should reuse override pointer")
	}
	if merged := base.Merge(domPseudo); merged.pseudo != domPseudo.pseudo {
		t.Error("dominating pseudo merge should reuse override pointer")
	}
	if allocs := testing.AllocsPerRun(100, func() {
		benchStyleSink = base.Merge(domEffects).Merge(domSB).Merge(domPseudo)
	}); allocs != 0 {
		t.Errorf("dominating cold merges allocated %g times, want 0", allocs)
	}

	// 3. Equal-value subset merge reuses base pointer with 0 allocs.
	sameSubset := S().MixBlendMode(BlendMultiply).ScrollbarWidth(10).GridGap(8)
	if merged := base.Merge(sameSubset); merged.effects != base.effects || merged.scrollbar != base.scrollbar || merged.grid != base.grid {
		t.Error("unchanged subset merge should reuse base pointers")
	}
	if allocs := testing.AllocsPerRun(100, func() {
		benchStyleSink = base.Merge(sameSubset)
	}); allocs != 0 {
		t.Errorf("unchanged subset merge allocated %g times, want 0", allocs)
	}
}
