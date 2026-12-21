package style

import "image/color"

// Computed holds the resolved style after the cascade. Relative and intrinsic
// dimensions are still resolved during layout.
type Computed struct {
	GridTemplateColumns GridTracks        // Sizes of the explicit grid columns.
	GridTemplateRows    GridTracks        // Sizes of the explicit grid rows.
	GridColumn          GridPlacement     // Column placement within the parent grid.
	GridRow             GridPlacement     // Row placement within the parent grid.
	FontFamily          string            // Requested font family.
	Order               int               // Flex item sort key; smaller values come first.
	Animation           *Animation        // Optional paint-only animation, compared by identity.
	Scrollbar           ScrollbarStyle    // Resolved scrollbar mode and visuals (zero means defaults).
	BackdropFilter      BackdropFilterRef // Optional backdrop filter applied behind the box.
	Anchor              AnchorSpec        // Interned anchor positioning (zero means none).

	Gap        Gap       // Spacing in a flex container.
	GridGap    Gap       // Spacing between grid tracks.
	Flex       FlexItem  // Sizing rules for this flex item.
	Width      Dimension // Preferred box width.
	Height     Dimension // Preferred box height.
	MinWidth   Dimension // Lower bound on the box width.
	MaxWidth   Dimension // Upper bound on the box width.
	MinHeight  Dimension // Lower bound on the box height.
	MaxHeight  Dimension // Upper bound on the box height.
	Padding    Edges     // Space between the border and content.
	Margin     Edges     // Space outside the border.
	FontSize   float32   // Font size in pixels.
	LineHeight float32   // Line height in pixels; a nonpositive value uses font metrics.
	Color      Color     // Foreground text color.
	Background Color     // Box fill color.
	// SelectionBackground fills the area under selected text. It is resolved
	// from the element's Selection rule (or inherited from an ancestor that
	// declared one) and defaults to DefaultSelectionBackground (ADR-036).
	SelectionBackground Color
	Border              Border    // Box stroke and corner shape.
	BoxShadow           BoxShadow // Shadow cast by the box.
	Outline             Outline   // Ring drawn outside the border edge; never affects layout.
	Transform           Transform // Paint-time translation; never affects layout.
	Opacity             float32   // Opacity multiplier for the element and its descendants; 1 is opaque.

	FontWeight     FontWeight         // Requested font weight.
	Display        Display            // Layout mode of the element.
	ListStyleType  ListStyleType      // Marker for list items.
	FlexDirection  FlexDirection      // Main-axis direction of a flex container.
	FlexWrap       FlexWrap           // Whether items can form multiple flex lines.
	JustifyContent Justify            // Distribution of free space along the main axis.
	AlignItems     Align              // Default cross-axis alignment of items.
	AlignContent   Align              // Cross-axis alignment of flex lines.
	AlignSelf      Align              // Overrides the container's AlignItems for this item.
	TextAlign      TextAlign          // Horizontal alignment of inline content.
	TextWrap       TextWrap           // Requested soft-wrapping mode.
	TextOverflow   TextOverflow       // How overflowing text is marked.
	WhiteSpace     WhiteSpace         // How whitespace and wrapping are handled.
	WordBreak      WordBreak          // Requested rules for breaks within words.
	OverflowWrap   OverflowWrap       // Fallback breaks for long unbreakable runs.
	OverflowX      Overflow           // Horizontal overflow behavior.
	OverflowY      Overflow           // Vertical overflow behavior.
	ScrollbarX     bool               // Enables a horizontal scrollbar in a scrollable overflow mode.
	ScrollbarY     bool               // Enables a vertical scrollbar in a scrollable overflow mode.
	FontStyle      FontStyle          // Requested upright or italic face.
	Cursor         CursorShape        // Pointer shape over the element.
	BorderCollapse BorderCollapseMode // Table border model (separate or collapse).
	BackgroundClip BackgroundClip     // Painting area for the background fill.
	MixBlendMode   MixBlendMode       // CSS separable blend mode for compositing onto the backdrop.
	Visibility     Visibility         // Paint, focus and hit eligibility; inherited.
	PointerEvents  PointerEvents      // Pointer hit-test eligibility; inherited.
	UserSelect     UserSelect         // Text selectability; not inherited.
}

// ScrollbarStyle returns the resolved scrollbar styling for c, falling back to
// the default palette and geometry when c is nil or c.Scrollbar is the zero
// value.
func (c *Computed) ScrollbarStyle() ScrollbarStyle {
	if c == nil || c.Scrollbar == (ScrollbarStyle{}) {
		return defaultScrollbar
	}
	return c.Scrollbar
}

func scrollbarOrDefault(s ScrollbarStyle) ScrollbarStyle {
	if s == (ScrollbarStyle{}) {
		return defaultScrollbar
	}
	return s
}

func scrollbarLayoutDiff(a, b ScrollbarStyle) bool {
	if a == b {
		return false
	}
	sa, sb := scrollbarOrDefault(a), scrollbarOrDefault(b)
	return sa.Mode != sb.Mode || (sa.Mode == ScrollbarClassic && sa.Width != sb.Width)
}

func scrollbarPaintDiff(a, b ScrollbarStyle) bool {
	if a == b {
		return false
	}
	return scrollbarOrDefault(a) != scrollbarOrDefault(b)
}

// DefaultSelectionBackground is the translucent system highlight painted
// under selected text when no Selection rule overrides it.
var DefaultSelectionBackground = RGBA(60, 130, 240, 110)

// DefaultStyle returns the GFX defaults before inheritance and element styles are applied.
func DefaultStyle() Computed {
	return Computed{
		Display:             DisplayBlock,
		Color:               RGB(17, 24, 39),
		SelectionBackground: DefaultSelectionBackground,
		FontFamily:          "sans-serif",
		FontSize:            14,
		FontWeight:          FontWeightNormal,
		Opacity:             1,
		ScrollbarX:          true,
		ScrollbarY:          true,
		Scrollbar:           defaultScrollbar,
		AlignItems:          AlignStretch,
		AlignContent:        AlignStretch,
		Flex:                FlexItem{Shrink: 1},
		MaxWidth:            Content,
		MaxHeight:           Content,
	}
}

// SelectionColors returns the highlight colors used when painting a text
// selection over this element. The foreground is the element's own text
// color; the background comes from the resolved Selection rule.
func (c *Computed) SelectionColors() (color.Color, color.Color) {
	return c.Color, c.SelectionBackground
}

// AffectsLayout reports whether layout-relevant properties differ, including
// font metrics and border widths. Identical pointers compare equal; a nil
// style differs from a non-nil style.
func (c *Computed) AffectsLayout(other *Computed) bool {
	if c == other {
		return false
	}
	if c == nil || other == nil {
		return true
	}
	return c.Display != other.Display ||
		c.ListStyleType != other.ListStyleType ||
		c.FlexDirection != other.FlexDirection ||
		c.FlexWrap != other.FlexWrap ||
		c.JustifyContent != other.JustifyContent ||
		c.AlignItems != other.AlignItems ||
		c.AlignContent != other.AlignContent ||
		c.AlignSelf != other.AlignSelf ||
		c.Gap != other.Gap ||
		c.GridGap != other.GridGap ||
		c.Flex != other.Flex ||
		c.Order != other.Order ||
		c.GridTemplateColumns != other.GridTemplateColumns ||
		c.GridTemplateRows != other.GridTemplateRows ||
		c.GridColumn != other.GridColumn ||
		c.GridRow != other.GridRow ||
		c.Width != other.Width ||
		c.Height != other.Height ||
		c.MinWidth != other.MinWidth ||
		c.MaxWidth != other.MaxWidth ||
		c.MinHeight != other.MinHeight ||
		c.MaxHeight != other.MaxHeight ||
		c.Padding != other.Padding ||
		c.Margin != other.Margin ||
		c.TextAlign != other.TextAlign ||
		c.TextWrap != other.TextWrap ||
		c.TextOverflow != other.TextOverflow ||
		c.WhiteSpace != other.WhiteSpace ||
		c.WordBreak != other.WordBreak ||
		c.OverflowWrap != other.OverflowWrap ||
		c.OverflowX != other.OverflowX ||
		c.OverflowY != other.OverflowY ||
		c.ScrollbarX != other.ScrollbarX ||
		c.ScrollbarY != other.ScrollbarY ||
		scrollbarLayoutDiff(c.Scrollbar, other.Scrollbar) ||
		c.FontFamily != other.FontFamily ||
		c.FontSize != other.FontSize ||
		c.LineHeight != other.LineHeight ||
		c.FontWeight != other.FontWeight ||
		c.FontStyle != other.FontStyle ||
		c.Border.Widths != other.Border.Widths ||
		c.BorderCollapse != other.BorderCollapse ||
		c.Anchor != other.Anchor
}

// AffectsPaint reports whether paint or cursor properties differ, independently
// of layout changes. Identical pointers compare equal; a nil style differs
// from a non-nil style.
func (c *Computed) AffectsPaint(other *Computed) bool {
	if c == other {
		return false
	}
	if c == nil || other == nil {
		return true
	}
	return c.Color != other.Color ||
		c.Background != other.Background ||
		c.BackgroundClip != other.BackgroundClip ||
		c.SelectionBackground != other.SelectionBackground ||
		c.BoxShadow != other.BoxShadow ||
		c.Outline != other.Outline ||
		c.Transform != other.Transform ||
		c.Animation != other.Animation ||
		c.Opacity != other.Opacity ||
		c.Border != other.Border ||
		c.Cursor != other.Cursor ||
		c.MixBlendMode != other.MixBlendMode ||
		c.Visibility != other.Visibility ||
		c.PointerEvents != other.PointerEvents ||
		c.UserSelect != other.UserSelect ||
		c.BackdropFilter != other.BackdropFilter ||
		scrollbarPaintDiff(c.Scrollbar, other.Scrollbar) ||
		c.ScrollbarX != other.ScrollbarX ||
		c.ScrollbarY != other.ScrollbarY
}
