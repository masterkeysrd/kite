//go:build js && wasm

package wasm

import (
	"fmt"
	"image/color"
	"math"
	"syscall/js"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/ports/tui/backend"
)

type cursorState struct {
	pos     geom.CellPoint
	shape   backend.CursorShape
	color   string
	visible bool
}

type renderer struct {
	ctx                            js.Value
	config                         config
	metrics                        CellMetrics
	scale, width, height           float64
	cssWidth, cssHeight            float64
	baseFont                       string
	boldFont                       string
	italicFont                     string
	boldItalicFont                 string
	lastFont, lastFill, lastStroke string
	colorCache                     map[color.NRGBA]string
	batcher                        rowBatcher
}

func newRenderer(ctx js.Value, c config) *renderer {
	ctx.Set("font", fmt.Sprintf("%gpx %s", c.FontSizePx, c.FontFamily))
	metrics := CellMetrics{
		CellWidth:  ctx.Call("measureText", "M").Get("width").Float(),
		CellHeight: math.Ceil(c.FontSizePx * c.LineHeight),
		PaddingX:   c.PaddingPx,
		PaddingY:   c.PaddingPx,
	}
	return &renderer{
		ctx:        ctx,
		config:     c,
		metrics:    metrics,
		colorCache: make(map[color.NRGBA]string, 32),
	}
}

func (r *renderer) resize(canvas js.Value, size geom.CellSize) {
	r.metrics.Cols, r.metrics.Rows = size.Width, size.Height
	r.scale = 1
	if ratio := js.Global().Get("devicePixelRatio"); ratio.Type() == js.TypeNumber && finitePositive(ratio.Float()) {
		r.scale = ratio.Float()
	}

	width := 2*r.metrics.PaddingX + float64(size.Width)*r.metrics.CellWidth
	height := 2*r.metrics.PaddingY + float64(size.Height)*r.metrics.CellHeight
	r.width, r.height = math.Round(width*r.scale), math.Round(height*r.scale)
	r.cssWidth, r.cssHeight = r.width/r.scale, r.height/r.scale
	canvas.Set("width", r.width)
	canvas.Set("height", r.height)
	css := canvas.Get("style")
	css.Set("width", fmt.Sprintf("%gpx", r.cssWidth))
	css.Set("height", fmt.Sprintf("%gpx", r.cssHeight))

	r.lastFill, r.lastStroke, r.lastFont = "", "", ""
	r.baseFont = fmt.Sprintf("%gpx %s", r.config.FontSizePx*r.scale, r.config.FontFamily)
	r.boldFont = "bold " + r.baseFont
	r.italicFont = "italic " + r.baseFont
	r.boldItalicFont = "italic bold " + r.baseFont
	r.ctx.Set("textBaseline", "middle")
}

func (r *renderer) setState(property, value string, cached *string) {
	if *cached != value {
		r.ctx.Set(property, value)
		*cached = value
	}
}

func (r *renderer) fontForStyle(style backend.CellStyle) string {
	bold := style&backend.CellBold != 0
	italic := style&backend.CellItalic != 0
	switch {
	case bold && italic:
		return r.boldItalicFont
	case bold:
		return r.boldFont
	case italic:
		return r.italicFont
	default:
		return r.baseFont
	}
}

func (r *renderer) resolveCSSColor(c resolvedColor) string {
	switch c.slot {
	case colorDefaultFG:
		return r.config.DefaultFG
	case colorDefaultBG:
		return r.config.DefaultBG
	default:
		nrgba := toNRGBA(c.color)
		if cached, ok := r.colorCache[nrgba]; ok {
			return cached
		}
		if len(r.colorCache) >= 512 {
			clear(r.colorCache)
		}
		formatted := formatNRGBA(nrgba)
		r.colorCache[nrgba] = formatted
		return formatted
	}
}

type pixelRect struct {
	x, y, w, h float64
}

func (r *renderer) rect(x, y, span int) pixelRect {
	m := r.metrics
	left := math.Round((m.PaddingX + float64(x)*m.CellWidth) * r.scale)
	top := math.Round((m.PaddingY + float64(y)*m.CellHeight) * r.scale)
	right := math.Round((m.PaddingX + float64(x+span)*m.CellWidth) * r.scale)
	bottom := math.Round((m.PaddingY + float64(y+1)*m.CellHeight) * r.scale)
	return pixelRect{left, top, right - left, bottom - top}
}

func (r *renderer) fill(p pixelRect, color string) {
	r.setState("fillStyle", color, &r.lastFill)
	r.ctx.Call("fillRect", p.x, p.y, p.w, p.h)
}

func (r *renderer) commit(frame, previous *Surface, full bool, old, cursor cursorState) {
	if full {
		previous = nil
		r.ctx.Call("clearRect", 0, 0, r.width, r.height)
		r.fill(pixelRect{w: r.width, h: r.height}, r.config.DefaultBG)
	}

	var damage []geom.CellPoint
	if old != cursor {
		if old.visible {
			damage = append(damage, old.pos)
		}
		if cursor.visible {
			damage = append(damage, cursor.pos)
		}
	}

	thickness := max(1, math.Round(r.scale))
	paintCursor := false

	r.batcher.diffRows(frame, previous, damage, func(bgRuns []bgRun, fgRuns []fgRun, textBuf []byte) {
		for _, run := range bgRuns {
			p := r.rect(run.x, run.y, run.span)
			bg := r.resolveCSSColor(run.bg)
			if bg[0] != '#' {
				r.ctx.Call("clearRect", p.x, p.y, p.w, p.h)
				if bg != r.config.DefaultBG {
					r.fill(p, r.config.DefaultBG)
				}
			}
			r.fill(p, bg)

			if cursor.visible && cursor.pos.Y == run.y && run.x <= cursor.pos.X && cursor.pos.X < run.x+run.span {
				paintCursor = true
			}
		}

		for _, run := range fgRuns {
			p := r.rect(run.x, run.y, run.span)
			fg := r.resolveCSSColor(run.fg)
			faint := run.style&backend.CellFaint != 0
			if faint {
				r.ctx.Set("globalAlpha", 0.5)
			}

			switch run.kind {
			case fgPlainText:
				r.setState("font", r.fontForStyle(run.style), &r.lastFont)
				r.setState("fillStyle", fg, &r.lastFill)
				r.ctx.Call("fillText", string(textBuf[run.textStart:run.textEnd]), p.x, p.y+p.h/2, p.w)
			case fgGlyph:
				r.paintClippedText(p, run.rawText, run.style, fg)
			case fgBorder:
				r.paintBorder(p, run.glyph, fg)
			case fgDecoration:
				// Underline/strikethrough painted below.
			}

			if run.style&backend.CellUnderline != 0 {
				r.fill(pixelRect{p.x, p.y + p.h - thickness, p.w, thickness}, fg)
			}
			if run.style&backend.CellStrikethrough != 0 {
				r.fill(pixelRect{p.x, p.y + math.Floor(p.h/2), p.w, thickness}, fg)
			}
			if faint {
				r.ctx.Set("globalAlpha", 1)
			}
		}
	})

	if paintCursor {
		r.paintCursor(cursor)
	}
}

func (r *renderer) paintClippedText(p pixelRect, text string, style backend.CellStyle, fg string) {
	r.setState("font", r.fontForStyle(style), &r.lastFont)
	r.setState("fillStyle", fg, &r.lastFill)
	r.ctx.Call("save")
	r.ctx.Call("beginPath")
	r.ctx.Call("rect", p.x, p.y, p.w, p.h)
	r.ctx.Call("clip")
	r.ctx.Call("fillText", text, p.x, p.y+p.h/2, p.w)
	r.ctx.Call("restore")
}

func (r *renderer) paintCursor(c cursorState) {
	p := r.rect(c.pos.X, c.pos.Y, 1)
	thickness := max(1, math.Round(2*r.scale))
	switch c.shape {
	case backend.CursorUnderline:
		p.y += p.h - thickness
		p.h = thickness
	case backend.CursorBar:
		p.w = thickness
	default:
		r.ctx.Set("globalAlpha", 0.55)
		defer r.ctx.Set("globalAlpha", 1)
	}
	r.fill(p, c.color)
}
