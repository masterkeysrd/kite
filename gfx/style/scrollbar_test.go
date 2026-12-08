package style

import "testing"

func TestScrollbarDefaultsAndFluentHelpers(t *testing.T) {
	def := DefaultStyle()
	if def.Scrollbar.Mode != ScrollbarClassic {
		t.Fatalf("default Scrollbar.Mode = %v, want ScrollbarClassic", def.Scrollbar.Mode)
	}
	if !def.ScrollbarX || !def.ScrollbarY {
		t.Fatalf("default ScrollbarX/Y = (%v, %v), want (true, true)", def.ScrollbarX, def.ScrollbarY)
	}
	if def.Scrollbar.Width != DefaultScrollbarWidth || def.Scrollbar.Radius != DefaultScrollbarRadius || def.Scrollbar.Inset != DefaultScrollbarInset {
		t.Fatalf("unexpected default scrollbar geometry: %+v", def.Scrollbar)
	}

	thumb := Hex("#336699")
	track := Hex("#ddeeff")
	s := S().
		ScrollbarMode(ScrollbarOverlay).
		ScrollbarWidth(14).
		ScrollbarColor(thumb, track).
		ScrollbarX(false).
		ScrollbarY(true)

	if got := s.ScrollbarXOpt(); !got.IsSet() || got.Value() {
		t.Fatalf("ScrollbarXOpt = %+v, want Some(false)", got)
	}
	if got := s.ScrollbarYOpt(); !got.IsSet() || !got.Value() {
		t.Fatalf("ScrollbarYOpt = %+v, want Some(true)", got)
	}
	sbOpt := s.ScrollbarOpt()
	if !sbOpt.IsSet() {
		t.Fatal("ScrollbarOpt must be set")
	}
	sb := sbOpt.Value()
	if sb.Mode.Value() != ScrollbarOverlay || sb.Width.Value() != 14 {
		t.Fatalf("unexpected ScrollbarOpt values: %+v", sb)
	}
	if sb.ThumbColor.Value() != thumb || sb.TrackColor.Value() != track {
		t.Fatalf("unexpected ScrollbarColor values: %+v", sb)
	}
	if !sb.ThumbHoverColor.IsSet() || sb.ThumbHoverColor.Value() == thumb {
		t.Fatalf("expected derived ThumbHoverColor different from thumb, got %+v", sb.ThumbHoverColor)
	}
	if !sb.ThumbActiveColor.IsSet() || sb.ThumbActiveColor.Value() == thumb || sb.ThumbActiveColor.Value() == sb.ThumbHoverColor.Value() {
		t.Fatalf("expected derived ThumbActiveColor distinct from thumb and hover, got %+v", sb.ThumbActiveColor)
	}

	// Explicit hover color is preserved by ScrollbarColor.
	customHover := Hex("#ff0000")
	s2 := S().Scrollbar(Scrollbar{ThumbHoverColor: Some(customHover)}).ScrollbarColor(thumb, track)
	if got := s2.ScrollbarOpt().Value().ThumbHoverColor.Value(); got != customHover {
		t.Fatalf("explicit ThumbHoverColor overwritten: got %v, want %v", got, customHover)
	}
}

func TestScrollbarMergeEqualAndApply(t *testing.T) {
	base := S().
		ScrollbarMode(ScrollbarOverlay).
		ScrollbarWidth(8).
		ScrollbarX(false)
	override := S().
		ScrollbarColor(Hex("#224466"), Hex("#eeeeee")).
		ScrollbarY(false)

	merged := base.Merge(override)
	sb := merged.ScrollbarOpt().Value()
	if sb.Mode.Value() != ScrollbarOverlay || sb.Width.Value() != 8 ||
		sb.X.Value() != false || sb.Y.Value() != false ||
		sb.ThumbColor.Value() != Hex("#224466") || sb.TrackColor.Value() != Hex("#eeeeee") {
		t.Fatalf("unexpected merged scrollbar: %+v", sb)
	}

	if !merged.Equal(base.Merge(override)) {
		t.Fatal("Equal returned false for identical merged styles")
	}
	if merged.Equal(base) {
		t.Fatal("Equal returned true for distinct styles")
	}

	// Setting ThumbColor via Scrollbar struct derives hover/active on Apply when unset.
	direct := S().Scrollbar(Scrollbar{ThumbColor: Some(Hex("#102030"))})
	c := direct.Apply(DefaultStyle())
	if c.Scrollbar.ThumbColor != Hex("#102030") {
		t.Fatalf("ThumbColor = %v, want #102030", c.Scrollbar.ThumbColor)
	}
	if c.Scrollbar.ThumbHoverColor == DefaultScrollbarThumbHoverColor || c.Scrollbar.ThumbActiveColor == DefaultScrollbarThumbActiveColor {
		t.Fatalf("expected hover/active derived from #102030, got hover=%v active=%v",
			c.Scrollbar.ThumbHoverColor, c.Scrollbar.ThumbActiveColor)
	}
}

func TestScrollbarAffectsLayoutAndPaint(t *testing.T) {
	base := DefaultStyle()
	overlay := S().ScrollbarMode(ScrollbarOverlay).Apply(base)
	if !base.AffectsLayout(&overlay) {
		t.Fatal("switching ScrollbarMode must affect layout")
	}
	if !base.AffectsPaint(&overlay) {
		t.Fatal("switching ScrollbarMode must affect paint")
	}

	classicWidth := S().ScrollbarWidth(16).Apply(base)
	if !base.AffectsLayout(&classicWidth) {
		t.Fatal("changing ScrollbarWidth in Classic mode must affect layout")
	}

	overlayWidth := S().ScrollbarWidth(16).Apply(overlay)
	if overlay.AffectsLayout(&overlayWidth) {
		t.Fatal("changing ScrollbarWidth in Overlay mode must not affect layout")
	}
	if !overlay.AffectsPaint(&overlayWidth) {
		t.Fatal("changing ScrollbarWidth in Overlay mode must affect paint")
	}

	colored := S().ScrollbarColor(Hex("#112233"), Hex("#dddddd")).Apply(base)
	if base.AffectsLayout(&colored) {
		t.Fatal("changing ScrollbarColor must not affect layout")
	}
	if !base.AffectsPaint(&colored) {
		t.Fatal("changing ScrollbarColor must affect paint")
	}
}

func BenchmarkStyleMerge_Scrollbar(b *testing.B) {
	base := S().Width(Px(200)).ScrollbarMode(ScrollbarClassic).ScrollbarWidth(12)
	over := S().ScrollbarMode(ScrollbarOverlay).ScrollbarColor(Hex("#224466"), Hex("#eeeeee"))
	b.ReportAllocs()
	for b.Loop() {
		_ = base.Merge(over)
	}
}

func BenchmarkStyleApply_Scrollbar(b *testing.B) {
	s := S().ScrollbarMode(ScrollbarOverlay).ScrollbarWidth(8).ScrollbarColor(Hex("#224466"), Hex("#eeeeee"))
	base := DefaultStyle()
	b.ReportAllocs()
	for b.Loop() {
		_ = s.Apply(base)
	}
}
