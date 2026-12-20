package gfx

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/style"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/internal/render"
	"github.com/masterkeysrd/kite/internal/styler"
)

type styledBox struct {
	*internaldom.Element
	defaults, author, intrinsic      style.Style
	disabled, hidden, checked, indet bool
}

var _ style.StyledElement = (*styledBox)(nil)
var _ dom.Disableable = (*styledBox)(nil)

func (b *styledBox) DefaultStyle() style.Style   { return b.defaults }
func (b *styledBox) RawStyle() style.Style       { return b.author }
func (b *styledBox) IntrinsicStyle() style.Style { return b.intrinsic }
func (b *styledBox) IsDisabled() bool            { return b.disabled }
func (b *styledBox) SetDisabled(v bool)          { b.disabled = v }
func (b *styledBox) IsHidden() bool              { return b.hidden }
func (b *styledBox) Checked() bool               { return b.checked }
func (b *styledBox) Indeterminate() bool         { return b.indet }

type interaction struct {
	hover, focus, focusVisible, focusWithin, active bool
	forced                                          style.PseudoState
}

var _ InteractionState = interaction{}
var _ ForcedPseudoProvider = interaction{}

func (i interaction) IsFocused(dom.Node) bool                 { return i.focus || i.focusVisible }
func (i interaction) IsFocusVisible(dom.Node) bool            { return i.focusVisible }
func (i interaction) IsFocusWithin(dom.Node) bool             { return i.focusWithin || i.focus || i.focusVisible }
func (i interaction) IsHovered(dom.Node) bool                 { return i.hover }
func (i interaction) IsActive(dom.Node) bool                  { return i.active }
func (i interaction) ForcedPseudo(dom.Node) style.PseudoState { return i.forced }
func TestCascade(t *testing.T) {
	hover := style.S().FontSize(16)
	focus := style.S().FontSize(17)
	active := style.S().FontSize(18)
	disabled := style.S().FontSize(19)
	focusVisible := style.S().FontSize(20)
	for _, tc := range []struct {
		name             string
		state            interaction
		disabled, hidden bool
		size             float32
	}{
		{"author", interaction{}, false, false, 15},
		{"hover", interaction{hover: true}, false, false, 16},
		{"focus overrides hover", interaction{hover: true, focus: true}, false, false, 17},
		{"focus-visible overrides focus", interaction{focusVisible: true}, false, false, 20},
		{"active overrides focus", interaction{focus: true, active: true}, false, false, 18},
		{"active overrides focus-visible", interaction{focusVisible: true, active: true}, false, false, 18},
		{"disabled overrides active", interaction{active: true}, true, true, 19},
	} {
		t.Run(tc.name, func(t *testing.T) {
			box := &styledBox{
				defaults:  style.S().FontSize(13).FontFamily("Go"),
				author:    style.S().FontSize(15).Opacity(0).Hover(&hover).Focus(&focus).FocusVisible(&focusVisible).Active(&active).Disabled(&disabled),
				intrinsic: style.S().Opacity(1),
				hidden:    tc.hidden,
				disabled:  tc.disabled,
			}
			box.Element = internaldom.NewElement(nil, "box", box)
			parent := style.DefaultStyle()
			parent.Color = style.White
			parent.FontFamily = "monospace"
			parent.Width = style.Px(10)
			resolver := styler.NewResolver(NewStyleSpec(tc.state))
			got := resolver.Resolve(render.NewBox(box, box), &parent)
			if got.FontSize != tc.size || got.FontFamily != "Go" || got.Color != style.White ||
				got.Width != style.Auto || got.Opacity != 1 || (got.Display == style.DisplayNone) != tc.hidden {
				t.Fatalf("unexpected cascade: %+v", got)
			}
		})
	}
}

func TestPixelProjection(t *testing.T) {
	for _, tc := range []struct {
		pixels float32
		units  layout.Unit
	}{
		{15, 960},
		{7.5, 480},
		{-1.25, -80},
	} {
		if got := PxToUnit(tc.pixels); got != tc.units || UnitToPx(got) != tc.pixels {
			t.Errorf("%gpx = %d; want %d", tc.pixels, got, tc.units)
		}
	}
	c := style.S().Border(style.BorderAll(1.5, style.Black)).
		GridRowGap(2.5).
		OverflowX(style.OverflowAuto).
		OverflowY(style.OverflowScroll).Apply(style.DefaultStyle())
	l := LayoutStyle(&c)
	if l.BorderWidth.Left != 96 || l.GridRowGap != 160 || !l.AutoScrollbarX || !l.ReserveScrollbarY {
		t.Errorf("unexpected projection: %+v", l)
	}
}

func TestInvalidation(t *testing.T) {
	old := style.DefaultStyle()
	for _, tc := range []struct {
		name          string
		change        style.Style
		layout, paint bool
	}{
		{"unchanged", style.S(), false, false},
		{"font size", style.S().FontSize(20), true, false},
		{"font weight", style.S().FontWeight(style.FontWeightBold), true, false},
		{"background", style.S().Background(style.Black), false, true},
		{"border color", style.S().Border(style.BorderAll(0, style.White)), false, true},
		{"scrollbar color", style.S().ScrollbarColor(style.Hex("#112233"), style.Hex("#eeeeee")), false, true},
		{"scrollbar overlay mode", style.S().ScrollbarMode(style.ScrollbarOverlay), true, true},
		{"scrollbar classic width", style.S().ScrollbarWidth(16), true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			next := tc.change.Apply(old)
			if AffectsLayout(&old, &next) != tc.layout || AffectsPaint(&old, &next) != tc.paint {
				t.Fatalf("wrong invalidation for %s", tc.name)
			}
		})
	}
}

func TestExtendedPseudoStatesAndDefaultPseudo(t *testing.T) {
	defHover := style.S().Background(style.Hex("#101010"))
	defChecked := style.S().Background(style.Hex("#202020"))
	rawFocusWithin := style.S().FontSize(21)
	rawChecked := style.S().FontSize(22)
	rawIndet := style.S().FontSize(23)
	rawDisabled := style.S().FontSize(24)

	box := &styledBox{
		defaults: style.S().
			FontSize(14).
			Background(style.White).
			Hover(&defHover).
			Checked(&defChecked),
		author: style.S().
			FocusWithin(&rawFocusWithin).
			Checked(&rawChecked).
			Indeterminate(&rawIndet).
			Disabled(&rawDisabled),
	}
	box.Element = internaldom.NewElement(nil, "box", box)

	// DefaultStyle :hover applies when RawStyle does not override Background.
	r := styler.NewResolver(NewStyleSpec(interaction{hover: true}))
	got := r.Resolve(render.NewBox(box, box), nil)
	if got.Background != style.Hex("#101010") {
		t.Fatalf("default :hover Background = %v, want #101010", got.Background)
	}

	// :focus-within
	r = styler.NewResolver(NewStyleSpec(interaction{focusWithin: true}))
	got = r.Resolve(render.NewBox(box, box), nil)
	if got.FontSize != 21 {
		t.Fatalf(":focus-within FontSize = %v, want 21", got.FontSize)
	}

	// :checked (both default and raw)
	box.checked = true
	r = styler.NewResolver(NewStyleSpec(interaction{}))
	got = r.Resolve(render.NewBox(box, box), nil)
	if got.Background != style.Hex("#202020") || got.FontSize != 22 {
		t.Fatalf(":checked got bg=%v size=%v, want #202020 / 22", got.Background, got.FontSize)
	}

	// :indeterminate overrides :checked
	box.indet = true
	got = r.Resolve(render.NewBox(box, box), nil)
	if got.FontSize != 23 {
		t.Fatalf(":indeterminate FontSize = %v, want 23", got.FontSize)
	}

	// Forced :disabled overrides even when box.disabled == false
	box.checked = false
	box.indet = false
	r = styler.NewResolver(NewStyleSpec(interaction{forced: style.PseudoDisabled}))
	got = r.Resolve(render.NewBox(box, box), nil)
	if got.FontSize != 24 {
		t.Fatalf("forced :disabled FontSize = %v, want 24", got.FontSize)
	}
}

func BenchmarkResolve_PseudoStates(b *testing.B) {
	hover := style.S().Background(style.Hex("#111111"))
	focus := style.S().Outline(style.Outline{Width: 2, Color: style.Hex("#116f73")})
	disabled := style.S().Opacity(0.5)
	box := &styledBox{
		defaults: style.S().FontSize(14).Background(style.White),
		author:   style.S().Hover(&hover).FocusVisible(&focus).Disabled(&disabled),
	}
	box.Element = internaldom.NewElement(nil, "box", box)
	ro := render.NewBox(box, box)
	r := styler.NewResolver(NewStyleSpec(interaction{hover: true, focusVisible: true}))
	b.ReportAllocs()
	for b.Loop() {
		ro.MarkDirty(render.DirtyStyle)
		_ = r.Resolve(ro, nil)
	}
}

func BenchmarkResolve_PseudoRuleMedia(b *testing.B) {
	hover := style.S().
		Background(style.Hex("#cbd5e1")).
		Media(style.Q().ColorScheme(style.ColorSchemeDark), style.S().Background(style.Hex("#334155")))
	box := &styledBox{author: style.S().Background(style.White).Hover(&hover)}
	box.Element = internaldom.NewElement(nil, "box", box)
	ro := render.NewBox(box, box)
	state := mediaInteraction{
		interaction: interaction{hover: true},
		media:       style.MediaContext{ColorScheme: style.ColorSchemeDark},
	}
	r := styler.NewResolver(NewStyleSpec(state))
	b.ReportAllocs()
	for b.Loop() {
		ro.MarkDirty(render.DirtyStyle)
		_ = r.Resolve(ro, nil)
	}
}

func TestScrollbarInheritanceAndLayoutProjection(t *testing.T) {
	parentBox := &styledBox{
		author: style.S().
			ScrollbarMode(style.ScrollbarOverlay).
			ScrollbarWidth(6).
			ScrollbarColor(style.Hex("#123456"), style.Hex("#fafafa")).
			ScrollbarX(false).
			ScrollbarY(false),
	}
	parentBox.Element = internaldom.NewElement(nil, "parent", parentBox)
	childBox := &styledBox{
		author: style.S().
			OverflowX(style.OverflowScroll).
			OverflowY(style.OverflowAuto),
	}
	childBox.Element = internaldom.NewElement(nil, "child", childBox)
	parentBox.AppendChild(childBox)

	resolver := styler.NewResolver(NewStyleSpec(nil))
	parentRO := render.NewBox(parentBox, parentBox)
	childRO := render.NewBox(childBox, childBox)

	parentComp := resolver.Resolve(parentRO, nil)
	childComp := resolver.Resolve(childRO, parentComp)

	// Mode and visual properties inherit.
	if childComp.Scrollbar.Mode != style.ScrollbarOverlay ||
		childComp.Scrollbar.Width != 6 ||
		childComp.Scrollbar.ThumbColor != style.Hex("#123456") ||
		childComp.Scrollbar.TrackColor != style.Hex("#fafafa") {
		t.Fatalf("child did not inherit scrollbar mode/visuals: %+v", childComp.Scrollbar)
	}
	// Visibility X/Y do NOT inherit.
	if !childComp.ScrollbarX || !childComp.ScrollbarY {
		t.Fatalf("ScrollbarX/Y must not inherit, got (%v, %v)", childComp.ScrollbarX, childComp.ScrollbarY)
	}

	// Overlay mode must not reserve layout scrollbar space.
	overlayLayout := LayoutStyle(childComp)
	if overlayLayout.ReserveScrollbarX || overlayLayout.AutoScrollbarX || overlayLayout.ReserveScrollbarY || overlayLayout.AutoScrollbarY {
		t.Fatalf("overlay mode must not reserve layout scrollbars: %+v", overlayLayout)
	}

	// Classic mode projects custom width to layout.
	classicBox := &styledBox{
		author: style.S().
			OverflowX(style.OverflowScroll).
			OverflowY(style.OverflowAuto).
			ScrollbarMode(style.ScrollbarClassic).
			ScrollbarWidth(16),
	}
	classicBox.Element = internaldom.NewElement(nil, "classic", classicBox)
	classicComp := resolver.Resolve(render.NewBox(classicBox, classicBox), nil)
	classicLayout := LayoutStyle(classicComp)
	if !classicLayout.ReserveScrollbarX || !classicLayout.AutoScrollbarY ||
		classicLayout.ScrollbarWidth != PxToUnit(16) || classicLayout.ScrollbarHeight != PxToUnit(16) {
		t.Fatalf("unexpected classic layout projection: %+v", classicLayout)
	}
}

type mediaInteraction struct {
	interaction
	media style.MediaContext
}

var _ MediaContextProvider = mediaInteraction{}

func (m mediaInteraction) MediaContext() style.MediaContext { return m.media }

func (interaction) MediaContext() style.MediaContext { return style.MediaContext{} }

func TestMediaQueriesResolutionAndCascade(t *testing.T) {
	lightHover := style.S().Background(style.Hex("#e0e0e0"))
	darkHover := style.S().Background(style.Hex("#202020"))
	darkSel := style.S().Background(style.Hex("#336699"))

	box := &styledBox{
		defaults: style.S().
			FontSize(13).
			Color(style.Black).
			Media(style.Q().MinWidth(600), style.S().FontSize(15)).
			Media(style.Q().ColorScheme(style.ColorSchemeDark), style.S().Color(style.White)),
		author: style.S().
			FlexDirection(style.FlexColumn).
			Background(style.White).
			Hover(&lightHover).
			Media(style.Q().MinWidth(640), style.S().
				FlexDirection(style.FlexRow).
				Padding(16)).
			Media(style.Q().ColorScheme(style.ColorSchemeDark), style.S().
				Background(style.Hex("#111111")).
				Hover(&darkHover).
				Selection(&darkSel)),
		intrinsic: style.S().Opacity(0.95),
	}
	box.Element = internaldom.NewElement(nil, "box", box)

	if !HasMediaRules(box) {
		t.Fatal("HasMediaRules should report true when media rules are present")
	}
	plain := &styledBox{author: style.S().Padding(4)}
	plain.Element = internaldom.NewElement(nil, "plain", plain)
	if HasMediaRules(plain) {
		t.Fatal("HasMediaRules should report false when no media rules exist")
	}
	defOnly := &styledBox{defaults: style.S().Media(style.Q().MinWidth(500), style.S().Padding(8))}
	defOnly.Element = internaldom.NewElement(nil, "def", defOnly)
	if !HasMediaRules(defOnly) {
		t.Fatal("HasMediaRules should report true for DefaultStyle media rules")
	}

	tests := []struct {
		name      string
		state     mediaInteraction
		wantDir   style.FlexDirection
		wantSize  float32
		wantColor style.Color
		wantBg    style.Color
		wantSel   style.Color
	}{
		{
			name:      "narrow light",
			state:     mediaInteraction{media: style.MediaContext{Viewport: geom.Size{Width: 480, Height: 600}, ColorScheme: style.ColorSchemeLight}},
			wantDir:   style.FlexColumn,
			wantSize:  13,
			wantColor: style.Black,
			wantBg:    style.White,
			wantSel:   style.DefaultSelectionBackground,
		},
		{
			name:      "narrow light hovered uses base hover",
			state:     mediaInteraction{interaction: interaction{hover: true}, media: style.MediaContext{Viewport: geom.Size{Width: 480, Height: 600}, ColorScheme: style.ColorSchemeLight}},
			wantDir:   style.FlexColumn,
			wantSize:  13,
			wantColor: style.Black,
			wantBg:    style.Hex("#e0e0e0"),
			wantSel:   style.DefaultSelectionBackground,
		},
		{
			name:      "wide light applies both default and raw breakpoints",
			state:     mediaInteraction{media: style.MediaContext{Viewport: geom.Size{Width: 800, Height: 600}, ColorScheme: style.ColorSchemeLight}},
			wantDir:   style.FlexRow,
			wantSize:  15,
			wantColor: style.Black,
			wantBg:    style.White,
			wantSel:   style.DefaultSelectionBackground,
		},
		{
			name:      "wide dark applies dark default, raw, and selection rules",
			state:     mediaInteraction{media: style.MediaContext{Viewport: geom.Size{Width: 800, Height: 600}, ColorScheme: style.ColorSchemeDark}},
			wantDir:   style.FlexRow,
			wantSize:  15,
			wantColor: style.White,
			wantBg:    style.Hex("#111111"),
			wantSel:   style.Hex("#336699"),
		},
		{
			name:      "wide dark hovered applies dark hover override",
			state:     mediaInteraction{interaction: interaction{hover: true}, media: style.MediaContext{Viewport: geom.Size{Width: 800, Height: 600}, ColorScheme: style.ColorSchemeDark}},
			wantDir:   style.FlexRow,
			wantSize:  15,
			wantColor: style.White,
			wantBg:    style.Hex("#202020"),
			wantSel:   style.Hex("#336699"),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			resolver := styler.NewResolver(NewStyleSpec(tc.state))
			got := resolver.Resolve(render.NewBox(box, box), nil)
			if got.FlexDirection != tc.wantDir ||
				got.FontSize != tc.wantSize ||
				got.Color != tc.wantColor ||
				got.Background != tc.wantBg ||
				got.SelectionBackground != tc.wantSel ||
				got.Opacity != 0.95 {
				t.Fatalf("got (dir=%v size=%g color=%v bg=%v sel=%v opacity=%g), want (dir=%v size=%g color=%v bg=%v sel=%v opacity=0.95)",
					got.FlexDirection, got.FontSize, got.Color, got.Background, got.SelectionBackground, got.Opacity,
					tc.wantDir, tc.wantSize, tc.wantColor, tc.wantBg, tc.wantSel)
			}
		})
	}

	doc := internaldom.NewDocument()
	provider := mediaInteraction{media: style.MediaContext{
		Viewport:    geom.Size{Width: 700, Height: 500},
		ColorScheme: style.ColorSchemeDark,
	}}
	fallbackBox := &styledBox{
		author: style.S().
			Background(style.White).
			Media(style.Q().MinWidth(640).ColorScheme(style.ColorSchemeDark), style.S().Background(style.Hex("#123456"))),
	}
	fallbackBox.Element = internaldom.NewElement(doc, "fallback", fallbackBox)
	ro := render.NewBox(fallbackBox, fallbackBox)
	resolver := styler.NewResolver(NewStyleSpec(provider))
	got := resolver.Resolve(ro, nil)
	if got.Background != style.Hex("#123456") {
		t.Fatalf("Injected media Background = %v, want #123456", got.Background)
	}
}

func TestPseudoRuleMediaRules(t *testing.T) {
	light, dark := style.Hex("#cbd5e1"), style.Hex("#334155")
	hover := style.S().
		Background(light).
		Media(style.Q().ColorScheme(style.ColorSchemeDark), style.S().Background(dark))
	box := &styledBox{author: style.S().Background(style.White).Hover(&hover)}
	box.Element = internaldom.NewElement(nil, "box", box)
	for _, tc := range []struct {
		name    string
		scheme  style.ColorScheme
		hovered bool
		want    style.Color
	}{
		{"light idle", style.ColorSchemeLight, false, style.White},
		{"light hover", style.ColorSchemeLight, true, light},
		{"dark idle", style.ColorSchemeDark, false, style.White},
		{"dark hover", style.ColorSchemeDark, true, dark},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state := mediaInteraction{
				interaction: interaction{hover: tc.hovered},
				media:       style.MediaContext{ColorScheme: tc.scheme},
			}
			got := styler.NewResolver(NewStyleSpec(state)).Resolve(render.NewBox(box, box), nil)
			if got.Background != tc.want {
				t.Errorf("Background = %v, want %v", got.Background, tc.want)
			}
		})
	}
}

func TestInteractionCascadeAndLayoutProjection(t *testing.T) {
	parentBox := &styledBox{
		author: style.S().
			Visibility(style.VisibilityHidden).
			PointerEvents(style.PointerEventsNone).
			UserSelect(style.UserSelectNone),
	}
	parentBox.Element = internaldom.NewElement(nil, "parent", parentBox)
	childBox := &styledBox{}
	childBox.Element = internaldom.NewElement(nil, "child", childBox)
	overrideBox := &styledBox{
		author: style.S().
			Visibility(style.VisibilityVisible).
			PointerEvents(style.PointerEventsAuto),
	}
	overrideBox.Element = internaldom.NewElement(nil, "override", overrideBox)

	resolver := styler.NewResolver(NewStyleSpec(nil))
	parent := resolver.Resolve(render.NewBox(parentBox, parentBox), nil)
	child := resolver.Resolve(render.NewBox(childBox, childBox), parent)
	override := resolver.Resolve(render.NewBox(overrideBox, overrideBox), parent)

	inherited := child.Visibility == style.VisibilityHidden &&
		child.PointerEvents == style.PointerEventsNone
	if !inherited {
		t.Errorf("child must inherit visibility and pointer-events, got %v/%v",
			child.Visibility, child.PointerEvents)
	}
	if child.UserSelect != style.UserSelectAuto {
		t.Errorf("user-select must not inherit, got %v", child.UserSelect)
	}
	if override.Visibility != style.VisibilityVisible ||
		override.PointerEvents != style.PointerEventsAuto {
		t.Errorf("descendant overrides were lost: %v/%v",
			override.Visibility, override.PointerEvents)
	}

	projected := LayoutStyle(parent)
	if projected.Visibility != layout.VisibilityHidden ||
		projected.PointerEvents != layout.PointerEventsNone ||
		projected.UserSelect != layout.UserSelectNone {
		t.Errorf("layout projection = %v/%v/%v",
			projected.Visibility, projected.PointerEvents, projected.UserSelect)
	}
	if LayoutStyle(child).UserSelect != layout.UserSelectAuto {
		t.Error("child layout style must report auto user-select")
	}

	if AffectsLayout(child, parent) || !AffectsPaint(child, override) {
		t.Error("interaction changes must be paint-only")
	}
}

func TestProjectInteractionRefreshesOnlyInteractionFields(t *testing.T) {
	computed := style.DefaultStyle()
	computed.Visibility = style.VisibilityHidden
	computed.PointerEvents = style.PointerEventsNone
	computed.UserSelect = style.UserSelectAll
	ls := layout.Style{Display: layout.DisplayFlex}

	ProjectInteraction(&computed, &ls)

	if ls.Display != layout.DisplayFlex {
		t.Error("ProjectInteraction must leave layout fields untouched")
	}
	if ls.Visibility != layout.VisibilityHidden ||
		ls.PointerEvents != layout.PointerEventsNone ||
		ls.UserSelect != layout.UserSelectAll {
		t.Errorf("projection = %v/%v/%v", ls.Visibility, ls.PointerEvents, ls.UserSelect)
	}
}
