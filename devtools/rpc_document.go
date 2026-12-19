package devtools

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/png"
	"math"
	"strings"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/promise"
	"github.com/masterkeysrd/kite/devtools/inspector"
	"github.com/masterkeysrd/kite/devtools/kdp"
	"github.com/masterkeysrd/kite/devtools/protocol"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/backend"
	gfxruntime "github.com/masterkeysrd/kite/internal/gfx/runtime"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/internal/term/paint"
	termruntime "github.com/masterkeysrd/kite/internal/term/runtime"
	tb "github.com/masterkeysrd/kite/term/backend"
)

type frameWaits struct {
	target  inspector.Target
	pending map[*rpcCall]frameWait
}

type frameWait struct {
	before uint64
	stop   func() bool
	done   func(kdp.DocumentWaitIdleResult)
}

// gfxSurface is the recording contract shared by all three GFX surface roles.
type gfxSurface interface {
	gfx.Host
	// Capture records the surface asynchronously from any goroutine.
	Capture() *promise.Promise[gfx.Frame]
}

var (
	_ gfxSurface = (*gfx.WindowHandle)(nil)
	_ gfxSurface = (*gfx.PanelHandle)(nil)
	_ gfxSurface = (*gfx.PopupHandle)(nil)
)

// DocumentWaitIdle requires a fresh commit, not on-screen presentation.
func (call *rpcCall) DocumentWaitIdle(
	params kdp.DocumentWaitIdleParams,
	done func(kdp.DocumentWaitIdleResult),
) {
	if params.TimeoutMs < 0 {
		call.invalid()

		return
	}

	waits := call.idle
	if waits.pending == nil {
		waits.pending = make(map[*rpcCall]frameWait)
		waits.target.OnFrameRendered(waits.afterFrame)
	}

	before, _ := waits.target.InspectionFrame()
	stop := context.AfterFunc(call.ctx, func() {
		waits.target.PostMacro(func() { delete(waits.pending, call) })
	})
	waits.pending[call] = frameWait{before: before, stop: stop, done: done}
	waits.target.Repaint()
}

func (waits *frameWaits) afterFrame() {
	if len(waits.pending) == 0 {
		return
	}

	count, idle := waits.target.InspectionFrame()
	for call, wait := range waits.pending {
		if !idle || count <= wait.before {
			continue
		}

		delete(waits.pending, call)
		if wait.stop() && call.ctx.Err() == nil {
			wait.done(kdp.DocumentWaitIdleResult{Idle: true})
		}
	}

	if len(waits.pending) > 0 {
		waits.target.Repaint()
	}
}

// DocumentCaptureScreenshot captures the viewport or one element.
func (call *rpcCall) DocumentCaptureScreenshot(
	params kdp.DocumentCaptureScreenshotParams,
	done func(kdp.DocumentCaptureScreenshotResult),
) {
	var crop *geom.Rect
	if params.Node != 0 {
		el := call.resolve(params.Node)
		if el == nil {
			return
		}

		rectangle, ok := el.GetBoundingClientRect()
		if !ok {
			call.invalid()

			return
		}
		crop = &rectangle
	}

	switch engine := call.eng.(type) {
	case *termruntime.Terminal:
		data := cells(engine, crop)
		if data == "" {
			call.invalid()

			return
		}
		done(kdp.DocumentCaptureScreenshotResult{Format: "text", Data: data})
	case *gfxruntime.Window:
		call.captureWindow(engine, crop, done)
	default:
		call.unsupported()
	}
}

// captureWindow posts both completion paths to the document loop.
func (call *rpcCall) captureWindow(
	window *gfxruntime.Window,
	crop *geom.Rect,
	done func(kdp.DocumentCaptureScreenshotResult),
) {
	if !window.Caps().Has(backend.CapCapture) {
		call.unsupported()

		return
	}

	surface := gfx.HostOf(window.Document()).(gfxSurface)
	surface.Capture().Then(
		func(frame gfx.Frame) {
			call.eng.PostMacro(func() { call.replyPNG(frame, crop, done) })
		},
		func(err error) {
			call.eng.PostMacro(func() { call.fail(protocol.InternalError, err.Error()) })
		},
	)
}

// replyPNG avoids encoding a late frame or a recording without pixel data.
func (call *rpcCall) replyPNG(
	frame gfx.Frame,
	crop *geom.Rect,
	done func(kdp.DocumentCaptureScreenshotResult),
) {
	if call.ctx.Err() != nil {
		return
	}
	if frame.Image == nil || frame.List == nil {
		call.unsupported()

		return
	}

	data, err := encodePNG(frame, crop)
	if err != nil {
		call.fail(protocol.InternalError, err.Error())

		return
	}

	done(kdp.DocumentCaptureScreenshotResult{Format: "png", Data: data})
}

// bounds rounds outward to whole pixels and clips to the frame.
func bounds(crop *geom.Rect, scale float32, full image.Rectangle) image.Rectangle {
	if crop == nil {
		return full
	}

	x, y := crop.Origin.X, crop.Origin.Y

	return image.Rect(
		int(math.Floor(float64(x*scale))),
		int(math.Floor(float64(y*scale))),
		int(math.Ceil(float64((x+crop.Size.Width)*scale))),
		int(math.Ceil(float64((y+crop.Size.Height)*scale))),
	).Intersect(full)
}

// cells repaints on a private canvas without acquiring a backend frame.
func cells(engine *termruntime.Terminal, crop *geom.Rect) string {
	engine.EnsureFreshLayout()
	root := engine.RenderView()
	size := root.ViewportSize()
	width, height := int(size.Width), int(size.Height)
	if width <= 0 || height <= 0 || root.Fragment() == nil {
		return ""
	}

	var canvas paint.Canvas
	canvas.Bind(tb.NewBuffer(width, height))
	canvas.SetColorScheme(engine.ColorScheme())

	offset := root.Offset()
	if engine.IsInline() {
		offset.Y -= max(0, root.Fragment().Size.Height-layout.Unit(height))
	}

	painter := engine.PaintEngine()
	painter.PaintFragment(nil, root.Fragment(), offset, &canvas)
	for _, overlay := range root.Overlays() {
		painter.PaintFragment(nil, overlay.Fragment(), overlay.Offset(), &canvas)
	}
	painter.ResolveBorders(nil, &canvas)

	area := bounds(crop, 1, image.Rect(0, 0, width, height))

	return cellText(&canvas, area)
}

// cellText preserves blank cells and a trailing newline for each row.
func cellText(canvas *paint.Canvas, area image.Rectangle) string {
	var text strings.Builder

	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			content := canvas.CellAt(x, y).Content
			if content == "" {
				content = " "
			}
			text.WriteString(content)
		}
		text.WriteByte('\n')
	}

	return text.String()
}

// encodePNG maps a logical crop to pixels and encodes it for JSON.
func encodePNG(frame gfx.Frame, crop *geom.Rect) (string, error) {
	_, scale := frame.List.Viewport()
	area := bounds(crop, scale, frame.Image.Bounds())

	var buf bytes.Buffer
	if err := png.Encode(&buf, frame.Image.SubImage(area)); err != nil {
		return "", err
	}

	return base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}
