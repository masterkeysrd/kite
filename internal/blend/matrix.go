package blend

import (
	"image/color"
	"math"
)

// Matrix is a row-major 4x5 RGBA color matrix matching CSS Filter Effects
// Level 1 (feColorMatrix) where channel values are normalized to [0, 1]:
//
//	r' = m[0]*r  + m[1]*g  + m[2]*b  + m[3]*a  + m[4]
//	g' = m[5]*r  + m[6]*g  + m[7]*b  + m[8]*a  + m[9]
//	b' = m[10]*r + m[11]*g + m[12]*b + m[13]*a + m[14]
//	a' = m[15]*r + m[16]*g + m[17]*b + m[18]*a + m[19]
type Matrix [20]float32

var identityMatrix = Matrix{
	1, 0, 0, 0, 0,
	0, 1, 0, 0, 0,
	0, 0, 1, 0, 0,
	0, 0, 0, 1, 0,
}

// Identity returns the 4x5 identity color matrix.
func Identity() Matrix {
	return identityMatrix
}

// IsIdentity reports whether m leaves all colors unchanged.
func (m Matrix) IsIdentity() bool {
	return m == identityMatrix
}

// Then returns the composed matrix equivalent to applying m first, followed by
// next (matching CSS left-to-right filter chains).
func (m Matrix) Then(next Matrix) Matrix {
	var out Matrix
	for row := range 4 {
		nr := row * 5
		for col := range 4 {
			out[nr+col] = next[nr+0]*m[0+col] +
				next[nr+1]*m[5+col] +
				next[nr+2]*m[10+col] +
				next[nr+3]*m[15+col]
		}
		out[nr+4] = next[nr+0]*m[4] +
			next[nr+1]*m[9] +
			next[nr+2]*m[14] +
			next[nr+3]*m[19] +
			next[nr+4]
	}
	return out
}

// Brightness returns a CSS brightness(amount) matrix (0 = black, 1 = unchanged).
func Brightness(amount float32) Matrix {
	if amount < 0 {
		amount = 0
	}
	return Matrix{
		amount, 0, 0, 0, 0,
		0, amount, 0, 0, 0,
		0, 0, amount, 0, 0,
		0, 0, 0, 1, 0,
	}
}

// Contrast returns a CSS contrast(amount) matrix (0 = flat gray, 1 = unchanged).
func Contrast(amount float32) Matrix {
	if amount < 0 {
		amount = 0
	}
	t := 0.5 * (1 - amount)
	return Matrix{
		amount, 0, 0, 0, t,
		0, amount, 0, 0, t,
		0, 0, amount, 0, t,
		0, 0, 0, 1, 0,
	}
}

// Grayscale returns a CSS grayscale(amount) matrix (0 = unchanged, 1 = full gray).
func Grayscale(amount float32) Matrix {
	amount = clamp01(amount)
	u := 1 - amount
	return Matrix{
		0.2126 + 0.7874*u, 0.7152 - 0.7152*u, 0.0722 - 0.0722*u, 0, 0,
		0.2126 - 0.2126*u, 0.7152 + 0.2848*u, 0.0722 - 0.0722*u, 0, 0,
		0.2126 - 0.2126*u, 0.7152 - 0.7152*u, 0.0722 + 0.9278*u, 0, 0,
		0, 0, 0, 1, 0,
	}
}

// Saturate returns a CSS saturate(amount) matrix (0 = grayscale, 1 = unchanged).
func Saturate(amount float32) Matrix {
	if amount < 0 {
		amount = 0
	}
	return Matrix{
		0.2126 + 0.7874*amount, 0.7152 - 0.7152*amount, 0.0722 - 0.0722*amount, 0, 0,
		0.2126 - 0.2126*amount, 0.7152 + 0.2848*amount, 0.0722 - 0.0722*amount, 0, 0,
		0.2126 - 0.2126*amount, 0.7152 - 0.7152*amount, 0.0722 + 0.9278*amount, 0, 0,
		0, 0, 0, 1, 0,
	}
}

// Invert returns a CSS invert(amount) matrix (0 = unchanged, 1 = full inverse).
func Invert(amount float32) Matrix {
	amount = clamp01(amount)
	s := 1 - 2*amount
	return Matrix{
		s, 0, 0, 0, amount,
		0, s, 0, 0, amount,
		0, 0, s, 0, amount,
		0, 0, 0, 1, 0,
	}
}

// Sepia returns a CSS sepia(amount) matrix (0 = unchanged, 1 = full sepia).
func Sepia(amount float32) Matrix {
	amount = clamp01(amount)
	u := 1 - amount
	return Matrix{
		0.393 + 0.607*u, 0.769 - 0.769*u, 0.189 - 0.189*u, 0, 0,
		0.349 - 0.349*u, 0.686 + 0.314*u, 0.168 - 0.168*u, 0, 0,
		0.272 - 0.272*u, 0.534 - 0.534*u, 0.131 + 0.869*u, 0, 0,
		0, 0, 0, 1, 0,
	}
}

// HueRotate returns a CSS hue-rotate(degrees) matrix matching SVG/CSS feColorMatrix.
func HueRotate(degrees float32) Matrix {
	rad := float64(degrees) * math.Pi / 180
	c := float32(math.Cos(rad))
	s := float32(math.Sin(rad))
	return Matrix{
		0.213 + 0.787*c - 0.213*s, 0.715 - 0.715*c - 0.715*s, 0.072 - 0.072*c + 0.928*s, 0, 0,
		0.213 - 0.213*c + 0.143*s, 0.715 + 0.285*c + 0.140*s, 0.072 - 0.072*c - 0.283*s, 0, 0,
		0.213 - 0.213*c - 0.787*s, 0.715 - 0.715*c + 0.715*s, 0.072 + 0.928*c + 0.072*s, 0, 0,
		0, 0, 0, 1, 0,
	}
}

// ApplyNRGBA transforms a straight-alpha color through m, clamping each output
// channel to [0, 255].
func (m Matrix) ApplyNRGBA(c color.NRGBA) color.NRGBA {
	r := float32(c.R) / 255
	g := float32(c.G) / 255
	b := float32(c.B) / 255
	a := float32(c.A) / 255

	nr := m[0]*r + m[1]*g + m[2]*b + m[3]*a + m[4]
	ng := m[5]*r + m[6]*g + m[7]*b + m[8]*a + m[9]
	nb := m[10]*r + m[11]*g + m[12]*b + m[13]*a + m[14]
	na := m[15]*r + m[16]*g + m[17]*b + m[18]*a + m[19]

	return color.NRGBA{
		R: clampByte(nr),
		G: clampByte(ng),
		B: clampByte(nb),
		A: clampByte(na),
	}
}

func clamp01(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
