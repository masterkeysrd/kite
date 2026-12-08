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
	if s.box.set != 0 {
		s.box.marshalJSON(m)
	}
	if s.flex.set != 0 {
		s.flex.marshalJSON(m)
	}
	if s.text.set != 0 {
		s.text.marshalJSON(m)
	}
	if s.visual.set != 0 {
		s.visual.marshalJSON(m)
	}
	if s.grid != nil && s.grid.set != 0 {
		s.grid.marshalJSON(m)
	}
	if s.effects != nil && s.effects.set != 0 {
		s.effects.marshalJSON(m)
	}
	if s.scrollbar != nil {
		m["Scrollbar"] = *s.scrollbar
	}
	if s.pseudo != nil && s.pseudo.set != 0 {
		s.pseudo.marshalJSON(m)
	}
	if len(s.mediaRules) > 0 {
		m["Media"] = s.mediaRules
	}
	return json.Marshal(m)
}
