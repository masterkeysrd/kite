package offscreen

import (
	"context"

	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/gfx/engine"
	"github.com/masterkeysrd/kite/internal/gfx/platform/host"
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
	// ClearColor is the color frames are cleared to. The zero value means
	// "use the theme".
	ClearColor style.Color
	// AppMenu is the initial application menu.
	AppMenu menu.Menu
	// Tray is the system tray bound to the engine.
	Tray tray.Tray
	// Hidden starts the engine hidden (not visible).
	Hidden bool
	// Frames receives the engine's texture uploads and presented display
	// lists. Nil discards both.
	Frames Frames
	// Traits are the platform conventions the engine follows. The zero value
	// means the conventions of the running OS.
	Traits backend.Traits
}

// Frames is where an offscreen engine sends what it draws: the texture
// updates of the app and the frames of its single window, which it paints into
// the surface from BeginFrame before calling EndFrame. A surface that also
// implements SetViewport(geom.Size, float32) is sized by the engine before
// painting. A recorder for golden tests or SVG export implements it.
type Frames interface {
	UploadTextures(uploads []backend.TextureUpload) error
	BeginFrame() backend.Surface
	EndFrame() error
}

// New returns an engine configured by cfg. It opens nothing: no window, no
// GPU. [gfx.Engine.Run] steps frames as they are requested until its context
// is cancelled or [gfx.Engine.Close] is called; tests and exporters usually
// call [gfx.Engine.Flush] instead.
func New(cfg Config) *gfx.Engine {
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
		traits = host.DefaultTraits()
	}
	eng := engine.New(engine.Options{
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
		ClearColor:            cfg.ClearColor,
		AppMenu:               cfg.AppMenu.Clone(),
		Tray:                  cfg.Tray,
		Hidden:                cfg.Hidden,
		Host:                  loop{},
		Traits:                traits,
	})
	if cfg.Frames != nil {
		eng.Bind(cfg.Frames, cfg.Frames)
	}
	return eng
}

// loop is the [engine.Host] that steps frames on demand.
type loop struct{}

var _ engine.Host = loop{}

func (loop) Run(ctx context.Context, eng *engine.Engine) error {
	wake := make(chan struct{}, 1)
	eng.SetWaker(func() {
		select {
		case wake <- struct{}{}:
		default:
		}
	})
	defer eng.SetWaker(nil)
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-eng.Stopping():
			return nil
		case <-wake:
			eng.StepFrame()
			if err := eng.Err(); err != nil {
				return err
			}
		}
	}
}
