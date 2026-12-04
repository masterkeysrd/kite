package contract

import (
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/desktop/style"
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
