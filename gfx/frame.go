package gfx

import (
	"context"
	"image"
	"maps"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/promise"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/paint"
)

// Frame is an independent recording. Treat its contents as read-only when shared.
type Frame struct {
	// List includes all textures needed to replay the recording.
	List *backend.DisplayList
	// Image contains device pixels, or nil without backend.CapCapture.
	Image *image.RGBA
}

// SVG serializes the recording with embedded textures on the calling goroutine.
func (f Frame) SVG() string {
	if f.List == nil {
		return ""
	}

	return paint.SVG(f.List, maps.Collect(f.List.Defines()))
}

// Capture queues a fresh recording on the document loop from any goroutine.
// Native surfaces include overlays; an overlay popup captures only its own subtree.
// Closed or destroyed surfaces and hidden or detached overlay popups reject.
func (s *surface) Capture() *promise.Promise[Frame] {
	result, done := promise.Deferred[Frame](context.Background())
	owner := s
	if s.popup != nil {
		if parent := s.popup.owner.Load(); parent != nil {
			owner = parent
		}
	}
	if s.destroyed.Load() {
		done(Frame{}, ErrDestroyed)

		return result
	}
	session := owner.currentSession()
	if session == nil || session.ctx.Err() != nil {
		done(Frame{}, errNotRunning)

		return result
	}
	stop := context.AfterFunc(session.ctx, func() { done(Frame{}, errNotRunning) })
	owner.host.PostMacro(func() {
		if !stop() {
			return
		}
		if s.destroyed.Load() {
			done(Frame{}, ErrDestroyed)

			return
		}
		win := session.win
		if session.ctx.Err() != nil {
			done(Frame{}, errNotRunning)

			return
		}
		var root dom.Element
		var size geom.Size
		if owner != s {
			p := s.popup
			if !p.showing || p.overlay == nil || p.overlay.Root().Parent() == nil {
				done(Frame{}, errNotRunning)

				return
			}
			p.syncPopupSize()
			root, size = p.overlay.Root(), p.bounds.Size
		}
		list := owner.host.Record(root, size)
		if list == nil {
			done(Frame{}, errNotRunning)

			return
		}
		if !win.Capabilities().Has(backend.CapCapture) {
			done(Frame{List: list}, nil)

			return
		}
		s.app.be.Capture(backend.CaptureRequest{
			List: list,
			Done: func(img *image.RGBA, err error) {
				done(Frame{List: list, Image: img}, err)
			},
		})
	})

	return result
}
