package contract

import (
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/style"
	internalevent "github.com/masterkeysrd/kite/internal/event"
)

type WindowOptions struct {
	CanvasID            string
	Title               string
	Width, Height       float32
	MinWidth, MinHeight float32
	Resizable           bool
	Frameless           bool
}

func DefaultWindowOptions() WindowOptions {
	return WindowOptions{
		Title:     "Kite",
		Width:     800,
		Height:    600,
		Resizable: true,
	}
}

type Handler struct {
	OnResize         func(width, height, scaleFactor float32)
	OnInput          func(internalevent.RawInput)
	OnFrame          func()
	OnCloseRequested func() bool
}

type Window interface {
	SurfaceHandle() uintptr
	Size() (width, height, scaleFactor float32)
	SetTitle(string)
	SetCursor(style.CursorShape)
	ColorScheme() event.ColorScheme
	Wake()
	Run(Handler) error
	Close()
}

// IMETarget is an optional interface implemented by native windows that
// position OS input-method (IME) candidate windows near the active text caret.
type IMETarget interface {
	SetIMECaretRect(rect geom.Rect, active bool)
}
