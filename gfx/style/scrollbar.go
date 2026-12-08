package style

import (
	"encoding/json"
	"math"
)

// ScrollbarMode selects how scrollbars occupy space relative to container content.
// The default is [ScrollbarClassic].
type ScrollbarMode uint8

const (
	// ScrollbarClassic reserves layout gutter space along the scroll edge so
	// scrollbars never overlap content, while painting flush inside the border-box.
	// This is the default mode.
	ScrollbarClassic ScrollbarMode = iota
	// ScrollbarOverlay paints scrollbars flush inside the border-box overlaying
	// the padding or edge content without reserving layout gutter space.
	ScrollbarOverlay
)

// String returns the canonical lowercase name of the scrollbar mode.
func (m ScrollbarMode) String() string {
	switch m {
	case ScrollbarOverlay:
		return "overlay"
	default:
		return "classic"
	}
}

// MarshalJSON serializes ScrollbarMode as a human-readable string.
func (m ScrollbarMode) MarshalJSON() ([]byte, error) {
	return json.Marshal(m.String())
}

// Default scrollbar geometry and palette values.
const (
	DefaultScrollbarWidth  float32 = 10
	DefaultScrollbarRadius float32 = 4
	DefaultScrollbarInset  float32 = 1
)

var (
	DefaultScrollbarTrackColor       = RGB(238, 242, 244)
	DefaultScrollbarTrackBorderColor = RGB(220, 228, 232)
	DefaultScrollbarThumbColor       = RGB(168, 180, 186)
	DefaultScrollbarThumbHoverColor  = deriveThumbHover(DefaultScrollbarThumbColor)
	DefaultScrollbarThumbActiveColor = deriveThumbActive(DefaultScrollbarThumbColor)
)

// Scrollbar defines sparse visibility, layout mode, and visual styling for a
// container's scrollbars.
//
// Visibility fields (X, Y) are non-inherited; Mode and visual properties inherit
// to descendant elements like CSS scrollbar-color and scrollbar-width.
type Scrollbar struct {
	// X enables the horizontal scrollbar on scrollable axes (non-inherited).
	X Optional[bool]
	// Y enables the vertical scrollbar on scrollable axes (non-inherited).
	Y Optional[bool]

	// Mode selects classic gutter-reserving or floating overlay scrollbars (inherited).
	Mode Optional[ScrollbarMode]

	// Width sets the scrollbar lane thickness in logical pixels (inherited).
	Width Optional[float32]
	// Radius sets the scrollbar track corner radius in logical pixels (inherited).
	Radius Optional[float32]
	// Inset sets the perpendicular margin inside the scrollbar lane in logical pixels (inherited).
	Inset Optional[float32]

	// TrackColor sets the scrollbar track background color (inherited).
	TrackColor Optional[Color]
	// TrackBorderColor sets the scrollbar track border color (inherited).
	TrackBorderColor Optional[Color]
	// ThumbColor sets the resting scrollbar thumb color (inherited).
	ThumbColor Optional[Color]
	// ThumbHoverColor sets the scrollbar thumb color while hovered (inherited).
	ThumbHoverColor Optional[Color]
	// ThumbActiveColor sets the scrollbar thumb color while dragged/active (inherited).
	ThumbActiveColor Optional[Color]
}

// Merge returns a new [Scrollbar] where each set field in override overlays
// the corresponding field in s.
func (s Scrollbar) Merge(override Scrollbar) Scrollbar {
	return Scrollbar{
		X:                s.X.Merge(override.X),
		Y:                s.Y.Merge(override.Y),
		Mode:             s.Mode.Merge(override.Mode),
		Width:            s.Width.Merge(override.Width),
		Radius:           s.Radius.Merge(override.Radius),
		Inset:            s.Inset.Merge(override.Inset),
		TrackColor:       s.TrackColor.Merge(override.TrackColor),
		TrackBorderColor: s.TrackBorderColor.Merge(override.TrackBorderColor),
		ThumbColor:       s.ThumbColor.Merge(override.ThumbColor),
		ThumbHoverColor:  s.ThumbHoverColor.Merge(override.ThumbHoverColor),
		ThumbActiveColor: s.ThumbActiveColor.Merge(override.ThumbActiveColor),
	}
}

// Equal reports whether s and other have identical declared scrollbar fields.
func (s Scrollbar) Equal(other Scrollbar) bool {
	return s == other
}

// MarshalJSON serializes only the explicitly set fields of Scrollbar.
func (s Scrollbar) MarshalJSON() ([]byte, error) {
	m := make(map[string]any)
	if s.X.IsSet() {
		m["X"] = s.X.Value()
	}
	if s.Y.IsSet() {
		m["Y"] = s.Y.Value()
	}
	if s.Mode.IsSet() {
		m["Mode"] = s.Mode.Value()
	}
	if s.Width.IsSet() {
		m["Width"] = s.Width.Value()
	}
	if s.Radius.IsSet() {
		m["Radius"] = s.Radius.Value()
	}
	if s.Inset.IsSet() {
		m["Inset"] = s.Inset.Value()
	}
	if s.TrackColor.IsSet() {
		m["TrackColor"] = s.TrackColor.Value()
	}
	if s.TrackBorderColor.IsSet() {
		m["TrackBorderColor"] = s.TrackBorderColor.Value()
	}
	if s.ThumbColor.IsSet() {
		m["ThumbColor"] = s.ThumbColor.Value()
	}
	if s.ThumbHoverColor.IsSet() {
		m["ThumbHoverColor"] = s.ThumbHoverColor.Value()
	}
	if s.ThumbActiveColor.IsSet() {
		m["ThumbActiveColor"] = s.ThumbActiveColor.Value()
	}
	return json.Marshal(m)
}

// ScrollbarStyle holds the resolved, non-optional scrollbar mode and visual
// properties on [Computed].
type ScrollbarStyle struct {
	Mode             ScrollbarMode // Classic (reserve layout gutter) or Overlay (float without reserving).
	Width            float32       // Scrollbar lane width in logical pixels.
	Radius           float32       // Scrollbar track corner radius in logical pixels.
	Inset            float32       // Margin inside the scrollbar lane in logical pixels.
	TrackColor       Color         // Track background fill color.
	TrackBorderColor Color         // Track border stroke color.
	ThumbColor       Color         // Resting thumb color.
	ThumbHoverColor  Color         // Thumb color while hovered.
	ThumbActiveColor Color         // Thumb color while active/dragged.
}

var defaultScrollbar = defaultScrollbarStyle()

func (s Scrollbar) hasVisualOverrides() bool {
	return s.Mode.IsSet() ||
		s.Width.IsSet() ||
		s.Radius.IsSet() ||
		s.Inset.IsSet() ||
		s.TrackColor.IsSet() ||
		s.TrackBorderColor.IsSet() ||
		s.ThumbColor.IsSet() ||
		s.ThumbHoverColor.IsSet() ||
		s.ThumbActiveColor.IsSet()
}

func defaultScrollbarStyle() ScrollbarStyle {
	return ScrollbarStyle{
		Mode:             ScrollbarClassic,
		Width:            DefaultScrollbarWidth,
		Radius:           DefaultScrollbarRadius,
		Inset:            DefaultScrollbarInset,
		TrackColor:       DefaultScrollbarTrackColor,
		TrackBorderColor: DefaultScrollbarTrackBorderColor,
		ThumbColor:       DefaultScrollbarThumbColor,
		ThumbHoverColor:  DefaultScrollbarThumbHoverColor,
		ThumbActiveColor: DefaultScrollbarThumbActiveColor,
	}
}

func mergeOptionalScrollbar(base, override Optional[Scrollbar]) Optional[Scrollbar] {
	if !override.IsSet() {
		return base
	}
	if !base.IsSet() {
		return override
	}
	return Some(base.Value().Merge(override.Value()))
}

func equalOptionalScrollbar(a, b Optional[Scrollbar]) bool {
	if a.set != b.set {
		return false
	}
	if !a.set {
		return true
	}
	return a.value.Equal(b.value)
}

func deriveThumbHover(c Color) Color {
	return deriveThumbTint(c, 0.18, 35)
}

func deriveThumbActive(c Color) Color {
	return deriveThumbTint(c, 0.32, 70)
}

func deriveThumbTint(c Color, amount float64, alphaBoost uint8) Color {
	if c.IsTransparent() {
		return c
	}
	lum := 0.299*float64(c.R) + 0.587*float64(c.G) + 0.114*float64(c.B)
	target := float64(0)
	if lum < 128 {
		target = 255
	}
	mix := func(ch uint8) uint8 {
		return uint8(math.Round(float64(ch) + (target-float64(ch))*amount))
	}
	a := c.A
	if a < 255 && alphaBoost > 0 {
		if int(a)+int(alphaBoost) > 255 {
			a = 255
		} else {
			a += alphaBoost
		}
	}
	return Color{R: mix(c.R), G: mix(c.G), B: mix(c.B), A: a}
}
