package style

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
)

// DimensionKind identifies which variant of [Dimension] is active.
type DimensionKind uint8

const (
	// KindAuto lets the layout engine determine the dimension.
	KindAuto DimensionKind = iota
	// KindCells is a fixed number of terminal cells.
	KindCells
	// KindPercent is a percentage of the parent's dimension.
	KindPercent
	// KindContent sizes the element to fit its content, capped at the available width.
	KindContent
	// KindFr is a fractional unit used in flex/grid contexts.
	KindFr
	// KindMaxContent sizes the element to its unconstrained max-content width,
	// ignoring the available width limit. Used internally by UA shadow subtrees
	// (e.g. the inner div of <input>) that must be able to overflow their clip
	// container so that the host's programmatic scroll offset can pan the content.
	KindMaxContent
)

// Dimension is a tagged union representing a layout dimension. Use the
// constructor functions [Cells], [Percent], [Fr] and the package variables
// [Auto] and [Content] to create values; do not construct Dimension literals
// directly.
type Dimension struct {
	raw  uint64 // int bits for KindCells, float32 bits for KindPercent/KindFr
	kind DimensionKind
}

// Kind returns which variant is active.
func (d Dimension) Kind() DimensionKind { return d.kind }

// Cells returns a Dimension measured in a fixed number of terminal cells.
func Cells(n int) Dimension { return Dimension{kind: KindCells, raw: uint64(n)} }

// Percent returns a Dimension measured as a percentage of the parent dimension.
// For example Percent(50) means 50 %.
func Percent(pct float32) Dimension {
	if pct == 0 {
		pct = 0
	}
	return Dimension{kind: KindPercent, raw: uint64(math.Float32bits(pct))}
}

// Fr returns a Dimension measured in fractional units (for flex/grid layouts).
func Fr(f float32) Dimension {
	if f == 0 {
		f = 0
	}
	return Dimension{kind: KindFr, raw: uint64(math.Float32bits(f))}
}

// Auto is a Dimension that lets the layout engine choose the size.
var Auto = Dimension{kind: KindAuto}

// Content is a Dimension that sizes the element to fit its content, capped
// at the available width.
var Content = Dimension{kind: KindContent}

// MaxContent is a Dimension that sizes the element to its unconstrained
// max-content width, not capped by the available width. Used for UA shadow
// subtree inner elements that need to overflow a clip container.
var MaxContent = Dimension{kind: KindMaxContent}

// CellsValue returns the fixed cell count. Only valid when Kind() == KindCells;
// returns 0 otherwise.
func (d Dimension) CellsValue() int {
	if d.kind != KindCells {
		return 0
	}
	return int(d.raw)
}

// PercentValue returns the percentage. Only valid when Kind() == KindPercent;
// returns 0 otherwise.
func (d Dimension) PercentValue() float32 {
	if d.kind != KindPercent {
		return 0
	}
	return math.Float32frombits(uint32(d.raw))
}

// FrValue returns the fractional value. Only valid when Kind() == KindFr;
// returns 0 otherwise.
func (d Dimension) FrValue() float32 {
	if d.kind != KindFr {
		return 0
	}
	return math.Float32frombits(uint32(d.raw))
}

// String returns a human-readable representation of the dimension.
func (d Dimension) String() string {
	switch d.kind {
	case KindAuto:
		return "auto"
	case KindCells:
		return fmt.Sprintf("%dpx", d.CellsValue())
	case KindPercent:
		return fmt.Sprintf("%g%%", d.PercentValue())
	case KindContent:
		return "content"
	case KindFr:
		return fmt.Sprintf("%gfr", d.FrValue())
	case KindMaxContent:
		return "max-content"
	default:
		return "auto"
	}
}

// MarshalJSON serializes Dimension as a human-readable string (e.g. "auto", "20px", "100%", "1fr", "content", "max-content").
func (d Dimension) MarshalJSON() ([]byte, error) {
	return json.Marshal(d.String())
}

// UnmarshalJSON parses a Dimension from its string or object JSON representation.
func (d *Dimension) UnmarshalJSON(data []byte) error {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "null" || trimmed == "{}" {
		*d = Auto
		return nil
	}
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		*d = Auto
		return nil
	}
	switch s {
	case "", "auto":
		*d = Auto
	case "content":
		*d = Content
	case "max-content":
		*d = MaxContent
	default:
		if strings.HasSuffix(s, "px") {
			var n int
			if _, err := fmt.Sscanf(s, "%dpx", &n); err == nil {
				*d = Cells(n)
				return nil
			}
		}
		if strings.HasSuffix(s, "%") {
			var pct float32
			if _, err := fmt.Sscanf(s, "%f%%", &pct); err == nil {
				*d = Percent(pct)
				return nil
			}
		}
		if strings.HasSuffix(s, "fr") {
			var fr float32
			if _, err := fmt.Sscanf(s, "%ffr", &fr); err == nil {
				*d = Fr(fr)
				return nil
			}
		}
		*d = Auto
	}
	return nil
}
