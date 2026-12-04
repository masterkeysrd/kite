package style

// FontWeight describes stroke thickness on the CSS numeric weight scale.
type FontWeight uint16

// Named font weights, from thinnest to heaviest.
const (
	FontWeightThin     FontWeight = 100
	FontWeightLight    FontWeight = 300
	FontWeightNormal   FontWeight = 400
	FontWeightMedium   FontWeight = 500
	FontWeightSemiBold FontWeight = 600
	FontWeightBold     FontWeight = 700
	FontWeightBlack    FontWeight = 900
)

// FontStyle selects an upright or italic face.
type FontStyle uint8

const (
	FontStyleNormal FontStyle = iota // Upright face.
	FontStyleItalic                  // Italic face.
)
