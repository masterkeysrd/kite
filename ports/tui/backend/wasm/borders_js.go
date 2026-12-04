//go:build js && wasm

package wasm

import "math"

func (r *renderer) paintBorder(p pixelRect, glyph border, color string) {
	weight := max(1, math.Round(r.scale))
	if glyph.style == heavy {
		weight *= 2
	}
	cx := p.x + math.Floor((p.w-weight)/2) + weight/2
	cy := p.y + math.Floor((p.h-weight)/2) + weight/2
	ctx := r.ctx
	r.setState("strokeStyle", color, &r.lastStroke)
	ctx.Set("lineWidth", weight)
	ctx.Call("beginPath")

	switch glyph.style {
	case rounded:
		edgeX, edgeY := p.x, p.y
		if glyph.arms&east != 0 {
			edgeX += p.w
		}
		if glyph.arms&south != 0 {
			edgeY += p.h
		}
		ctx.Call("moveTo", edgeX, cy)
		ctx.Call("quadraticCurveTo", cx, cy, cx, edgeY)
	case double:
		for _, dx := range []float64{-weight, weight} {
			for _, dy := range []float64{-weight, weight} {
				r.doubleCorner(p, glyph.arms, cx, cy, dx, dy)
			}
		}
	default:
		for _, arm := range []arms{west, east, north, south} {
			if glyph.arms&arm == 0 {
				continue
			}
			edgeX, edgeY := cx, cy
			switch arm {
			case west:
				edgeX = p.x
			case east:
				edgeX = p.x + p.w
			case north:
				edgeY = p.y
			case south:
				edgeY = p.y + p.h
			}
			ctx.Call("moveTo", cx, cy)
			ctx.Call("lineTo", edgeX, edgeY)
		}
	}
	ctx.Call("stroke")
}

func (r *renderer) doubleCorner(p pixelRect, a arms, cx, cy, dx, dy float64) {
	horizontal, vertical := west, north
	edgeX, edgeY := p.x, p.y
	if dx > 0 {
		horizontal, edgeX = east, p.x+p.w
	}
	if dy > 0 {
		vertical, edgeY = south, p.y+p.h
	}

	hasH, hasV := a&horizontal != 0, a&vertical != 0
	x, y := cx+dx, cy+dy
	if hasH {
		r.ctx.Call("moveTo", edgeX, y)
		if !hasV {
			x = cx - dx
		}
		r.ctx.Call("lineTo", x, y)
	}
	if hasV {
		r.ctx.Call("moveTo", cx+dx, edgeY)
		if !hasH {
			y = cy - dy
		}
		r.ctx.Call("lineTo", cx+dx, y)
	}
}
