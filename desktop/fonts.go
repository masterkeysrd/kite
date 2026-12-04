package desktop

import "github.com/masterkeysrd/kite/internal/desktop/text"

// FontRegistry stores font faces and resolves them by family, weight, and italic style.
type FontRegistry = text.FontRegistry

// FontID identifies a font face within its [FontRegistry].
type FontID = text.FontID

// NewFontRegistry returns a registry preloaded with the Go sans-serif and monospace fonts.
func NewFontRegistry() *FontRegistry {
	return text.NewFontRegistry()
}

func NewSystemFontRegistry() *FontRegistry {
	return text.NewSystemFontRegistry()
}
