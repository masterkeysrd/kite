package style

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/masterkeysrd/kite/internal/blend"
)

type backdropFilterKind uint8

const (
	filterBrightness backdropFilterKind = iota + 1
	filterContrast
	filterGrayscale
	filterSaturate
	filterInvert
	filterSepia
	filterHueRotate
)

type backdropFilterOp struct {
	kind  backdropFilterKind
	value float32
}

func (op backdropFilterOp) matrix() blend.Matrix {
	switch op.kind {
	case filterBrightness:
		return blend.Brightness(op.value)
	case filterContrast:
		return blend.Contrast(op.value)
	case filterGrayscale:
		return blend.Grayscale(op.value)
	case filterSaturate:
		return blend.Saturate(op.value)
	case filterInvert:
		return blend.Invert(op.value)
	case filterSepia:
		return blend.Sepia(op.value)
	case filterHueRotate:
		return blend.HueRotate(op.value)
	default:
		return blend.Identity()
	}
}

func (op backdropFilterOp) String() string {
	switch op.kind {
	case filterBrightness:
		return fmt.Sprintf("brightness(%g)", op.value)
	case filterContrast:
		return fmt.Sprintf("contrast(%g)", op.value)
	case filterGrayscale:
		return fmt.Sprintf("grayscale(%g)", op.value)
	case filterSaturate:
		return fmt.Sprintf("saturate(%g)", op.value)
	case filterInvert:
		return fmt.Sprintf("invert(%g)", op.value)
	case filterSepia:
		return fmt.Sprintf("sepia(%g)", op.value)
	case filterHueRotate:
		return fmt.Sprintf("hue-rotate(%gdeg)", op.value)
	default:
		return ""
	}
}

// BackdropFilter is an ordered chain of CSS color-space filter operations
// applied cell-by-cell to the existing terminal backdrop behind an element.
//
// Only color-matrix filters are supported on a terminal cell grid (there is no
// spatial blur). Chain filters left-to-right starting from [BF] or one of the
// Backdrop* constructors.
type BackdropFilter struct {
	ops []backdropFilterOp
}

var (
	_ fmt.Stringer   = BackdropFilter{}
	_ json.Marshaler = BackdropFilter{}
)

// BF returns an empty [BackdropFilter] ready for fluent filter chaining.
func BF() BackdropFilter { return BackdropFilter{} }

// BackdropBrightness returns a [BackdropFilter] with CSS brightness(amount).
func BackdropBrightness(amount float32) BackdropFilter {
	return BackdropFilter{}.Brightness(amount)
}

// BackdropContrast returns a [BackdropFilter] with CSS contrast(amount).
func BackdropContrast(amount float32) BackdropFilter {
	return BackdropFilter{}.Contrast(amount)
}

// BackdropGrayscale returns a [BackdropFilter] with CSS grayscale(amount).
func BackdropGrayscale(amount float32) BackdropFilter {
	return BackdropFilter{}.Grayscale(amount)
}

// BackdropSaturate returns a [BackdropFilter] with CSS saturate(amount).
func BackdropSaturate(amount float32) BackdropFilter {
	return BackdropFilter{}.Saturate(amount)
}

// BackdropInvert returns a [BackdropFilter] with CSS invert(amount).
func BackdropInvert(amount float32) BackdropFilter {
	return BackdropFilter{}.Invert(amount)
}

// BackdropSepia returns a [BackdropFilter] with CSS sepia(amount).
func BackdropSepia(amount float32) BackdropFilter {
	return BackdropFilter{}.Sepia(amount)
}

// BackdropHueRotate returns a [BackdropFilter] with CSS hue-rotate(degrees).
func BackdropHueRotate(degrees float32) BackdropFilter {
	return BackdropFilter{}.HueRotate(degrees)
}

func (f BackdropFilter) withOp(kind backdropFilterKind, value float32) BackdropFilter {
	ops := make([]backdropFilterOp, len(f.ops)+1)
	copy(ops, f.ops)
	ops[len(f.ops)] = backdropFilterOp{kind: kind, value: value}
	return BackdropFilter{ops: ops}
}

// Brightness appends a CSS brightness(amount) filter (0 = black, 1 = unchanged).
func (f BackdropFilter) Brightness(amount float32) BackdropFilter {
	return f.withOp(filterBrightness, amount)
}

// Contrast appends a CSS contrast(amount) filter (0 = flat gray, 1 = unchanged).
func (f BackdropFilter) Contrast(amount float32) BackdropFilter {
	return f.withOp(filterContrast, amount)
}

// Grayscale appends a CSS grayscale(amount) filter (0 = unchanged, 1 = full gray).
func (f BackdropFilter) Grayscale(amount float32) BackdropFilter {
	return f.withOp(filterGrayscale, amount)
}

// Saturate appends a CSS saturate(amount) filter (0 = grayscale, 1 = unchanged).
func (f BackdropFilter) Saturate(amount float32) BackdropFilter {
	return f.withOp(filterSaturate, amount)
}

// Invert appends a CSS invert(amount) filter (0 = unchanged, 1 = full inverse).
func (f BackdropFilter) Invert(amount float32) BackdropFilter {
	return f.withOp(filterInvert, amount)
}

// Sepia appends a CSS sepia(amount) filter (0 = unchanged, 1 = full sepia).
func (f BackdropFilter) Sepia(amount float32) BackdropFilter {
	return f.withOp(filterSepia, amount)
}

// HueRotate appends a CSS hue-rotate(degrees) filter.
func (f BackdropFilter) HueRotate(degrees float32) BackdropFilter {
	return f.withOp(filterHueRotate, degrees)
}

// Matrix returns the composed 4x5 color matrix equivalent to applying f's
// filter chain left-to-right. An empty filter returns [blend.Identity].
func (f BackdropFilter) Matrix() blend.Matrix {
	if len(f.ops) == 0 {
		return blend.Identity()
	}
	m := f.ops[0].matrix()
	for _, op := range f.ops[1:] {
		m = m.Then(op.matrix())
	}
	return m
}

// IsZero reports whether f has no filter operations or resolves to the
// identity color matrix.
func (f BackdropFilter) IsZero() bool {
	return len(f.ops) == 0 || f.Matrix().IsIdentity()
}

// Equal reports whether f and other contain the same filter operations in order.
func (f BackdropFilter) Equal(other BackdropFilter) bool {
	return slices.Equal(f.ops, other.ops)
}

// String returns the CSS filter list representation of f (or "none" when empty).
func (f BackdropFilter) String() string {
	if len(f.ops) == 0 {
		return "none"
	}
	parts := make([]string, len(f.ops))
	for i, op := range f.ops {
		parts[i] = op.String()
	}
	return strings.Join(parts, " ")
}

// MarshalJSON serializes f as a CSS filter-function list string.
func (f BackdropFilter) MarshalJSON() ([]byte, error) {
	return json.Marshal(f.String())
}
