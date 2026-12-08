package style

import (
	"encoding/json"
	"fmt"
)

// String formats Dimension as a human-readable CSS-like length string.
func (d Dimension) String() string {
	switch d.kind {
	case KindPx:
		return fmt.Sprintf("%gpx", d.value)
	case KindPercent:
		return fmt.Sprintf("%g%%", d.value)
	case KindFr:
		return fmt.Sprintf("%gfr", d.value)
	case KindContent:
		return "content"
	case KindMaxContent:
		return "max-content"
	default:
		return "auto"
	}
}

// MarshalJSON serializes Dimension as a human-readable string for DevTools inspection.
func (d Dimension) MarshalJSON() ([]byte, error) {
	return json.Marshal(d.String())
}

// String formats Color as hex (#rrggbb) when opaque or rgba(r, g, b, a) otherwise.
func (c Color) String() string {
	if c.A == 0 && c.R == 0 && c.G == 0 && c.B == 0 {
		return "transparent"
	}
	if c.A == 255 {
		return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
	}
	return fmt.Sprintf("rgba(%d, %d, %d, %d)", c.R, c.G, c.B, c.A)
}

// MarshalJSON serializes Color as a readable CSS-like string for DevTools inspection.
func (c Color) MarshalJSON() ([]byte, error) {
	return json.Marshal(c.String())
}

// MarshalJSON serializes only the explicitly set properties of Style.
func (s Style) MarshalJSON() ([]byte, error) {
	m := make(map[string]any)
	if s.display.IsSet() {
		m["Display"] = s.display.Value()
	}
	if s.listStyleType.IsSet() {
		m["ListStyleType"] = s.listStyleType.Value()
	}
	if s.flexDirection.IsSet() {
		m["FlexDirection"] = s.flexDirection.Value()
	}
	if s.flexWrap.IsSet() {
		m["FlexWrap"] = s.flexWrap.Value()
	}
	if s.justifyContent.IsSet() {
		m["JustifyContent"] = s.justifyContent.Value()
	}
	if s.alignItems.IsSet() {
		m["AlignItems"] = s.alignItems.Value()
	}
	if s.alignContent.IsSet() {
		m["AlignContent"] = s.alignContent.Value()
	}
	if s.alignSelf.IsSet() {
		m["AlignSelf"] = s.alignSelf.Value()
	}
	if s.gap.IsSet() {
		m["Gap"] = s.gap.Value()
	}
	if s.gridGap.IsSet() {
		m["GridGap"] = s.gridGap.Value()
	}
	if s.flex.IsSet() {
		m["Flex"] = s.flex.Value()
	}
	if s.order.IsSet() {
		m["Order"] = s.order.Value()
	}
	if s.gridTemplateColumns.IsSet() {
		m["GridTemplateColumns"] = s.gridTemplateColumns.Value()
	}
	if s.gridTemplateRows.IsSet() {
		m["GridTemplateRows"] = s.gridTemplateRows.Value()
	}
	if s.gridColumn.IsSet() {
		m["GridColumn"] = s.gridColumn.Value()
	}
	if s.gridRow.IsSet() {
		m["GridRow"] = s.gridRow.Value()
	}
	if s.width.IsSet() {
		m["Width"] = s.width.Value()
	}
	if s.height.IsSet() {
		m["Height"] = s.height.Value()
	}
	if s.minWidth.IsSet() {
		m["MinWidth"] = s.minWidth.Value()
	}
	if s.maxWidth.IsSet() {
		m["MaxWidth"] = s.maxWidth.Value()
	}
	if s.minHeight.IsSet() {
		m["MinHeight"] = s.minHeight.Value()
	}
	if s.maxHeight.IsSet() {
		m["MaxHeight"] = s.maxHeight.Value()
	}
	if s.padding.IsSet() {
		m["Padding"] = s.padding.Value()
	}
	if s.margin.IsSet() {
		m["Margin"] = s.margin.Value()
	}
	if s.textAlign.IsSet() {
		m["TextAlign"] = s.textAlign.Value()
	}
	if s.textWrap.IsSet() {
		m["TextWrap"] = s.textWrap.Value()
	}
	if s.textOverflow.IsSet() {
		m["TextOverflow"] = s.textOverflow.Value()
	}
	if s.whiteSpace.IsSet() {
		m["WhiteSpace"] = s.whiteSpace.Value()
	}
	if s.wordBreak.IsSet() {
		m["WordBreak"] = s.wordBreak.Value()
	}
	if s.overflowWrap.IsSet() {
		m["OverflowWrap"] = s.overflowWrap.Value()
	}
	if s.overflowX.IsSet() {
		m["OverflowX"] = s.overflowX.Value()
	}
	if s.overflowY.IsSet() {
		m["OverflowY"] = s.overflowY.Value()
	}
	if s.scrollbar.IsSet() {
		m["Scrollbar"] = s.scrollbar.Value()
	}
	if s.fontFamily.IsSet() {
		m["FontFamily"] = s.fontFamily.Value()
	}
	if s.fontSize.IsSet() {
		m["FontSize"] = s.fontSize.Value()
	}
	if s.lineHeight.IsSet() {
		m["LineHeight"] = s.lineHeight.Value()
	}
	if s.fontWeight.IsSet() {
		m["FontWeight"] = s.fontWeight.Value()
	}
	if s.fontStyle.IsSet() {
		m["FontStyle"] = s.fontStyle.Value()
	}
	if s.color.IsSet() {
		m["Color"] = s.color.Value()
	}
	if s.background.IsSet() {
		m["Background"] = s.background.Value()
	}
	if s.border.IsSet() {
		m["Border"] = s.border.Value()
	}
	if s.borderCollapse.IsSet() {
		m["BorderCollapse"] = s.borderCollapse.Value()
	}
	if s.boxShadow.IsSet() {
		m["BoxShadow"] = s.boxShadow.Value()
	}
	if s.outline.IsSet() {
		m["Outline"] = s.outline.Value()
	}
	if s.transform.IsSet() {
		m["Transform"] = s.transform.Value()
	}
	if s.animation.IsSet() {
		m["Animation"] = s.animation.Value()
	}
	if s.opacity.IsSet() {
		m["Opacity"] = s.opacity.Value()
	}
	if s.cursor.IsSet() {
		m["Cursor"] = s.cursor.Value()
	}
	if s.mixBlendMode.IsSet() {
		m["MixBlendMode"] = s.mixBlendMode.Value()
	}
	if s.backdropFilter.IsSet() {
		m["BackdropFilter"] = s.backdropFilter.Value()
	}
	var pseudo map[string]*Style
	addPseudo := func(sel string, opt Optional[*Style]) {
		if v := opt.Value(); v != nil {
			if pseudo == nil {
				pseudo = make(map[string]*Style)
			}
			pseudo[sel] = v
		}
	}
	addPseudo(":hover", s.hover)
	addPseudo(":focus", s.focus)
	addPseudo(":focus-visible", s.focusVisible)
	addPseudo(":focus-within", s.focusWithin)
	addPseudo(":active", s.active)
	addPseudo(":checked", s.checked)
	addPseudo(":indeterminate", s.indeterminate)
	addPseudo(":disabled", s.disabled)
	addPseudo("::selection", s.selection)
	if len(pseudo) > 0 {
		m["Pseudo"] = pseudo
	}
	return json.Marshal(m)
}
