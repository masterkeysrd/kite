package wasm

import "image/color"

type config struct {
	Cols, Rows                        int
	FontFamily                        string
	FontSizePx, LineHeight, PaddingPx float64
	DefaultFG, DefaultBG, CursorColor string
}

// Option configures a canvas backend before its first frame.
type Option func(*config)

// WithSize sets the initial grid size in cells.
func WithSize(cols, rows int) Option {
	return func(c *config) {
		c.Cols = cols
		c.Rows = rows
	}
}

// WithFont sets the CSS font family list and size in CSS pixels.
func WithFont(family string, sizePx float64) Option {
	return func(c *config) {
		c.FontFamily = family
		c.FontSizePx = sizePx
	}
}

// WithLineHeight sets the cell height as a multiple of the font size.
func WithLineHeight(factor float64) Option {
	return func(c *config) {
		c.LineHeight = factor
	}
}

// WithPadding sets the space around the grid in CSS pixels.
func WithPadding(px float64) Option {
	return func(c *config) {
		c.PaddingPx = px
	}
}

// WithDefaultColors sets fallback cell colors. Nil leaves a color unchanged.
func WithDefaultColors(fg, bg color.Color) Option {
	return func(c *config) {
		c.DefaultFG = formatColor(fg, c.DefaultFG)
		c.DefaultBG = formatColor(bg, c.DefaultBG)
	}
}

// WithCursorColor sets the default hardware cursor color.
func WithCursorColor(cursor color.Color) Option {
	return func(c *config) {
		c.CursorColor = formatColor(cursor, c.CursorColor)
	}
}
