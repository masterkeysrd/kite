package runtime

import (
	"github.com/masterkeysrd/kite/core/datatransfer"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/mouse"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/engine"
	port "github.com/masterkeysrd/kite/internal/gfx"
	"github.com/masterkeysrd/kite/internal/render"
)

// OutboundDragTarget is the native window that can run a drag over other
// applications. It is the [backend.Window] command of the same name.
type OutboundDragTarget interface {
	StartOutboundDrag(backend.OutboundDrag, func(backend.DragEffect))
}

// BindOutboundDrag lets a drag that leaves e's viewport continue in target.
// The drag stays in the app while the window lacks [backend.CapOutboundDrag],
// which is checked when the drag leaves. It runs on the document loop.
func BindOutboundDrag(e *Window, target OutboundDragTarget) {
	e.drag.Outbound = func(
		req engine.OutboundDragRequest,
		finish func(datatransfer.DropEffect),
	) bool {
		if !e.Caps().Has(backend.CapOutboundDrag) {
			return false
		}

		drag, ok := outboundDragOf(req, e.ScaleFactor())
		if !ok {
			return false
		}

		e.attachDragPreview(&drag, req)

		target.StartOutboundDrag(drag, func(effect backend.DragEffect) {
			e.PostMacro(func() { e.finishOutboundDrag(req.Position, finish, effect) })
		})

		return true
	}
}

// attachDragPreview rasterizes the drag preview element into drag.Image. The
// bitmap may be smaller than the element at the window scale, so Scale is
// set to the device pixels per logical unit it actually has. A preview that
// cannot be drawn leaves the platform default.
func (e *Window) attachDragPreview(
	drag *backend.OutboundDrag,
	req engine.OutboundDragRequest,
) {
	var ro render.Object
	if req.Element != nil {
		ro = e.pipeline.RenderObject(req.Element)
	}

	if ro == nil && req.Source != nil {
		ro = e.pipeline.RenderObject(req.Source)
	}

	if ro == nil || ro.Fragment() == nil {
		return
	}

	bitmap := e.painter.DragPreview(ro, drag.Scale, req.Opacity, e.Now())
	if bitmap == nil {
		return
	}

	logicalWidth := port.UnitToPx(ro.Fragment().Size.Width)

	drag.Image = bitmap
	drag.Scale = float32(bitmap.Bounds().Dx()) / logicalWidth
}

// dragViewport reports the logical size the drag session tests the pointer
// against. An unmeasured window reports an empty size, which keeps the drag
// in the app.
func (e *Window) dragViewport() geom.Size {
	width, height, _ := ViewportSize(e)

	return geom.Size{Width: width, Height: height}
}

// finishOutboundDrag ends the drag with the effect the OS reported. The OS
// swallowed the button release, so it replays one at the position the drag
// left, which resets the pointer state without reaching the document.
func (e *Window) finishOutboundDrag(
	at geom.Point,
	finish func(datatransfer.DropEffect),
	effect backend.DragEffect,
) {
	finish(dropEffectOf(effect))

	if e.drag.AwaitsRelease() {
		e.SendMouse(at.X, at.Y, mouse.ButtonLeft, mouse.ActionUp)
	}

	e.RequestFrame()
}

// outboundDragOf translates the engine's request into the backend contract.
// It reports false when nothing can be offered to the OS.
func outboundDragOf(req engine.OutboundDragRequest, scale float32) (backend.OutboundDrag, bool) {
	allowed := dragEffectsOf(req.Allowed)
	items := outboundItemsOf(req.Entries)

	if allowed == backend.DragEffectNone || len(items) == 0 {
		return backend.OutboundDrag{}, false
	}

	return backend.OutboundDrag{
		Position: req.Position,
		Items:    items,
		Allowed:  allowed,
		Hotspot:  req.Hotspot,
		Scale:    scale,
	}, true
}

// outboundItemsOf converts store entries to items the OS can carry. A file
// without a path travels by value; one that cannot be read is dropped.
func outboundItemsOf(entries []datatransfer.Entry) []backend.OutboundDragItem {
	items := make([]backend.OutboundDragItem, 0, len(entries))

	for _, entry := range entries {
		switch entry.Kind {
		case datatransfer.KindString:
			items = append(items, backend.OutboundDragItem{Type: entry.Type, Data: entry.Data})
		case datatransfer.KindFile:
			if item, ok := outboundFileOf(entry); ok {
				items = append(items, item)
			}
		}
	}

	return items
}

// outboundFileOf converts a file entry.
func outboundFileOf(entry datatransfer.Entry) (backend.OutboundDragItem, bool) {
	if entry.File == nil {
		return backend.OutboundDragItem{}, false
	}

	file := backend.DroppedFile{
		Name: entry.File.Name(),
		Type: entry.File.Type(),
		Path: entry.File.Path(),
	}

	if file.Path == "" {
		data, err := entry.File.Bytes()
		if err != nil {
			return backend.OutboundDragItem{}, false
		}

		file.Data = data
	}

	return backend.OutboundDragItem{File: file, IsFile: true}, true
}

// dragEffectsOf maps effectAllowed to the operations the OS may perform. An
// uninitialized effectAllowed allows everything, as in browsers.
func dragEffectsOf(allowed datatransfer.EffectAllowed) backend.DragEffect {
	switch allowed {
	case datatransfer.EffectAllowedNone:
		return backend.DragEffectNone
	case datatransfer.EffectAllowedCopy:
		return backend.DragEffectCopy
	case datatransfer.EffectAllowedCopyLink:
		return backend.DragEffectCopy | backend.DragEffectLink
	case datatransfer.EffectAllowedCopyMove:
		return backend.DragEffectCopy | backend.DragEffectMove
	case datatransfer.EffectAllowedLink:
		return backend.DragEffectLink
	case datatransfer.EffectAllowedLinkMove:
		return backend.DragEffectLink | backend.DragEffectMove
	case datatransfer.EffectAllowedMove:
		return backend.DragEffectMove
	default:
		return backend.DragEffectAll
	}
}

// dropEffectOf maps the operation a receiver performed to dropEffect. When the
// OS reports several, copy wins over move over link.
func dropEffectOf(effect backend.DragEffect) datatransfer.DropEffect {
	switch {
	case effect.Has(backend.DragEffectCopy):
		return datatransfer.DropEffectCopy
	case effect.Has(backend.DragEffectMove):
		return datatransfer.DropEffectMove
	case effect.Has(backend.DragEffectLink):
		return datatransfer.DropEffectLink
	default:
		return datatransfer.DropEffectNone
	}
}
