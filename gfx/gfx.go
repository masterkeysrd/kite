package gfx

import (
	"github.com/masterkeysrd/kite/core/clipboard"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/internal/gfx/engine"
	"github.com/masterkeysrd/kite/internal/gpu"
)

// Engine handles input, lays out the document, and renders frames through a [Driver].
type Engine = engine.Engine

// Options holds the engine settings that [New] passes to each [Option].
type Options = engine.Options

// Driver receives texture atlas updates and renders scenes to a GFX target.
type Driver = gpu.Driver

// Scene holds the ordered drawing commands and rendering data for a frame.
type Scene = gpu.Scene

// AtlasUpload describes a pixel update to a texture atlas page.
type AtlasUpload = gpu.AtlasUpload

// Document is the root of the engine's DOM tree.
type Document = dom.Document

// Key describes keyboard input, including its code, modifiers, and text.
type Key = key.Key

// Point is a position in logical coordinates.
type Point = geom.Point

// Size is a width and height in logical units.
type Size = geom.Size

// Rect is an axis-aligned rectangle in logical coordinates.
type Rect = geom.Rect

// Edges holds the inset on each side of a rectangle.
type Edges = geom.Edges

// Clipboard provides access to clipboard data.
type Clipboard = clipboard.Clipboard

// ColorScheme is the host's preferred background appearance.
type ColorScheme = event.ColorScheme

// The color schemes a host can report.
const (
	// ColorSchemeUnknown means the host did not report a preference.
	ColorSchemeUnknown = event.ColorSchemeUnknown
	// ColorSchemeDark means the host prefers a dark appearance.
	ColorSchemeDark = event.ColorSchemeDark
	// ColorSchemeLight means the host prefers a light appearance.
	ColorSchemeLight = event.ColorSchemeLight
)

// KeyEvent reports a key press, key down, or key up.
type KeyEvent = event.KeyEvent

// MouseEvent reports mouse movement, button activity, or a click.
type MouseEvent = event.MouseEvent

// WheelEvent reports scroll wheel input.
type WheelEvent = event.WheelEvent

// FocusEvent reports that an element gained or lost keyboard focus.
type FocusEvent = event.FocusEvent

// InputEvent reports each user edit to a text control's value.
type InputEvent = event.InputEvent

// ChangeEvent reports a change to a control's value.
type ChangeEvent = event.ChangeEvent

// ScrollEvent reports a change to an element's scroll offset.
type ScrollEvent = event.ScrollEvent

// ClipboardEvent represents a copy, cut, or paste operation.
type ClipboardEvent = event.ClipboardEvent

// Option configures an engine before [New] constructs it.
type Option func(*Options)

// New returns an engine that renders through host. The host supplies the
// viewport, fonts, clipboard and clear color defaults, and options apply in
// order after those defaults. Creating the engine opens nothing: [Window]
// opens its window when [Engine.Run] starts.
func New(host Host, opts ...Option) *Engine {
	if host == nil {
		panic("gfx.New: nil host")
	}
	o := Options{Width: 800, Height: 600, ScaleFactor: 1, Host: host}
	host.configure(&o)
	for _, opt := range opts {
		if opt != nil {
			opt(&o)
		}
	}
	return engine.New(host.driver(), o)
}

// WithScaleFactor sets the number of device pixels per logical pixel for
// [Headless] and [Custom] hosts. Nonpositive values use a scale factor of 1.
// A [Window] reports its own scale factor and ignores this option.
func WithScaleFactor(scale float32) Option {
	return func(o *Options) {
		o.ScaleFactor = scale
	}
}

// WithFontRegistry sets the fonts used for text shaping and rendering.
// If f is nil, the engine uses embedded fonts.
func WithFontRegistry(f *FontRegistry) Option {
	return func(o *Options) {
		o.Fonts = f
	}
}

// WithClipboard sets the clipboard provider for the engine.
func WithClipboard(c Clipboard) Option {
	return func(o *Options) { o.Clipboard = c }
}

// WithColorScheme sets the preferred color scheme for [Headless] and [Custom]
// hosts. A [Window] reports its own scheme and ignores this option.
func WithColorScheme(s ColorScheme) Option {
	return func(o *Options) { o.ColorScheme = s }
}

// WithProfiler controls whether the engine starts profiling at creation.
func WithProfiler(v bool) Option {
	return func(o *Options) { o.Profiler = v }
}
