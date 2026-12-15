package offscreen

import (
	"context"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/backend/skyglow"
	"github.com/masterkeysrd/kite/internal/gfx/host"
)

// Default viewport used when [Config.Width] or [Config.Height] is not set.
const (
	DefaultWidth  = 800
	DefaultHeight = 600
)

// Config describes an offscreen engine. The zero value is a valid 800×600
// headless engine with embedded fonts, no clipboard and the default theme.
type Config struct {
	// Width and Height are the viewport size in logical pixels. Zero means
	// [DefaultWidth] and [DefaultHeight].
	Width, Height float32
	// ScaleFactor is the number of device pixels per logical pixel. Zero or
	// a negative value means 1.
	ScaleFactor float32
	// Fonts supplies the fonts used for text shaping and rendering. Nil means
	// the embedded fonts.
	Fonts *gfx.FontRegistry
	// Clipboard is the clipboard provider. Nil means no clipboard.
	Clipboard gfx.Clipboard
	// ColorScheme is the operating system's preferred scheme.
	ColorScheme gfx.ColorScheme
	// Theme is the initial theme snapshot.
	Theme gfx.Theme
	// ColorSchemePreference is the app-level scheme override.
	ColorSchemePreference gfx.Preference
	// Backdrop is the initial semantic backdrop; BackdropActive reports
	// whether a native translucent backdrop is active.
	Backdrop       gfx.Backdrop
	BackdropActive bool
	// AppMenu is the initial application menu.
	AppMenu menu.Menu
	// Tray is the system tray bound to the engine.
	Tray tray.Tray
	// Hidden starts the engine hidden (not visible).
	Hidden bool
	// Frames receives display lists including texture definitions. Nil discards them.
	Frames Frames
	// Traits are the platform conventions the engine follows. The zero value
	// means the conventions of the running OS.
	Traits backend.Traits
}

// Frames receives the frames of one window. The engine defines textures on
// the surface from BeginFrame before calling EndFrame. A surface that also
// implements SetViewport(geom.Size, float32) is sized by the engine before
// painting. A recorder for golden tests or SVG export implements it.
type Frames interface {
	// BeginFrame provides a recording target on the host goroutine. All
	// canvas pixels are painted in-frame; there is no native background.
	BeginFrame() backend.Surface
	// EndFrame finishes that recording on the host and reports any error.
	EndFrame() error
}

type document = host.Window

// Window owns an offscreen document and its frame target.
type Window struct{ *document }

var _ gfx.Window = (*Window)(nil)

// Body returns the element that owns the offscreen viewport.
func (w *Window) Body() dom.Element { return w.Document().Body() }

// Capabilities reports the capabilities of this offscreen target.
func (w *Window) Capabilities() backend.Caps { return w.Caps() }

// New creates a window without a native surface or GPU. Run drives the
// document loop; Flush steps it manually for tests and exporters.
func New(cfg Config) *Window {
	if cfg.Width <= 0 {
		cfg.Width = DefaultWidth
	}
	if cfg.Height <= 0 {
		cfg.Height = DefaultHeight
	}
	if cfg.ScaleFactor <= 0 {
		cfg.ScaleFactor = 1
	}
	traits := cfg.Traits
	if traits == (backend.Traits{}) {
		traits = skyglow.DefaultTraits()
	}
	eng := host.New(host.Options{
		Width:                 cfg.Width,
		Height:                cfg.Height,
		ScaleFactor:           cfg.ScaleFactor,
		Fonts:                 cfg.Fonts,
		Clipboard:             cfg.Clipboard,
		ColorScheme:           cfg.ColorScheme,
		Theme:                 cfg.Theme,
		ColorSchemePreference: cfg.ColorSchemePreference,
		Backdrop:              cfg.Backdrop,
		BackdropActive:        cfg.BackdropActive,
		AppMenu:               cfg.AppMenu.Clone(),
		Tray:                  cfg.Tray,
		Hidden:                cfg.Hidden,
		Host:                  loop{},
		Traits:                traits,
	})
	if cfg.Frames != nil {
		eng.Bind(cfg.Frames)
	}
	return &Window{document: eng}
}

// loop drives the same document turns as a native window without presentation pacing.
type loop struct{}

var _ host.Host = loop{}

func (loop) Run(ctx context.Context, eng *host.Window) error {
	err := host.Loop(eng).Run(ctx)
	if ctx.Err() != nil && err == ctx.Err() {
		return nil
	}
	return err
}
