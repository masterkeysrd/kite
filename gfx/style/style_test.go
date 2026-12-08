package style

import (
	"encoding/json"
	"slices"
	"testing"
	"unsafe"
)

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
		Height(Percent(20)).
		Border(BorderRounded(1, Black, 2)).
		Padding(2).
		FontSize(12).
		Opacity(0).
		BoxShadow(BoxShadow{})
	to := S().
		Width(Px(15)).
		Height(Percent(80)).
		Border(BorderRounded(3, White, 6)).
		Padding(6).
		FontSize(20).
		Opacity(1).
		BoxShadow(BoxShadow{Blur: 8})

	c := Interpolate(from, to, 0.5).Apply(DefaultStyle())
	if c.Width != Px(12.5) ||
		c.Height != Percent(50) ||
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
		{"1 arg grow", S().Flex(1), FlexItem{Grow: 1, Shrink: 1, Basis: Auto()}},
		{"1 arg fractional grow", S().Flex(1.5), FlexItem{Grow: 1.5, Shrink: 1, Basis: Auto()}},
		{"2 args int shrink", S().Flex(0, 0), FlexItem{Grow: 0, Shrink: 0, Basis: Auto()}},
		{"2 args float32 shrink", S().Flex(1, float32(0.5)), FlexItem{Grow: 1, Shrink: 0.5, Basis: Auto()}},
		{"2 args float64 shrink", S().Flex(1, 2.5), FlexItem{Grow: 1, Shrink: 2.5, Basis: Auto()}},
		{"2 args Dimension basis", S().Flex(1, Px(160)), FlexItem{Grow: 1, Shrink: 1, Basis: Px(160)}},
		{"3 args grow shrink basis", S().Flex(2, 0, Px(100)), FlexItem{Grow: 2, Shrink: 0, Basis: Px(100)}},
		{"3 args float shrink basis", S().Flex(1, 0.25, Percent(50)), FlexItem{Grow: 1, Shrink: 0.25, Basis: Percent(50)}},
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
