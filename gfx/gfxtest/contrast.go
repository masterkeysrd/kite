package gfxtest

import (
	"math"

	"github.com/masterkeysrd/kite/core/color"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/gpu/gputest"
)

// Each open group accumulates premultiplied channels before its opacity
// applies. Track full coverage separately so rounding cannot hide a gap.
type sampleLayer struct {
	id     backend.LayerID
	pixel  backend.Color
	opaque bool
}

// GetComputedStyle returns a copy of n's resolved style, or false if absent.
// The test goroutine steps the document loop and may refresh style and layout.
func (e *Environment) GetComputedStyle(n dom.Node) (style.Computed, bool) {
	return e.Window.GetComputedStyle(n)
}

// Contrast returns the WCAG 2 ratio of el's resolved text colour against
// its recorded background. Call it on the test goroutine after Flush.
// It returns false when either colour is unknown.
func (e *Environment) Contrast(el dom.Element) (float64, bool) {
	bg, ok := e.BackgroundColor(el)
	if !ok {
		return 0, false
	}

	computed, ok := e.GetComputedStyle(el)
	if !ok {
		return 0, false
	}

	return color.Ratio(computed.Color, bg), true
}

// BackgroundColor samples the last frame at the centre of el's content box
// on the test goroutine. Unlike PaintOf it includes underlying fills, borders
// and layer opacity. Incomplete coverage, images, filters, shadows and
// non-normal blending at the sample point make the result unknown.
func (e *Environment) BackgroundColor(el dom.Element) (style.Color, bool) {
	doc := e.Window.Document()
	if el == nil || el.OwnerDocument() != doc {
		return style.Color{}, false
	}

	box, ok := e.contentBox(el)
	if !ok || box.Size.Width <= 0 || box.Size.Height <= 0 {
		return style.Color{}, false
	}

	centre := geom.Point{
		X: box.Origin.X + box.Size.Width/2,
		Y: box.Origin.Y + box.Size.Height/2,
	}

	return e.LastScene().backgroundAt(centre)
}

// contentBox derives el's content rectangle from CSSOM View box metrics and
// computed padding without reaching into internal layout state.
func (e *Environment) contentBox(el dom.Element) (geom.Rect, bool) {
	rect, ok := el.GetBoundingClientRect()
	if !ok {
		return geom.Rect{}, false
	}

	computed, ok := e.GetComputedStyle(el)
	if !ok {
		return geom.Rect{}, false
	}

	paddingBox := geom.Rect{
		Origin: geom.Point{
			X: rect.Origin.X + el.ClientLeft(),
			Y: rect.Origin.Y + el.ClientTop(),
		},
		Size: geom.Size{
			Width:  el.ClientWidth(),
			Height: el.ClientHeight(),
		},
	}

	return paddingBox.Inset(geom.Edges{
		Top:    computed.Padding.Top,
		Right:  computed.Padding.Right,
		Bottom: computed.Padding.Bottom,
		Left:   computed.Padding.Left,
	}), true
}

func (s SceneSnapshot) backgroundAt(point geom.Point) (style.Color, bool) {
	stack := []sampleLayer{{}}
	for _, cmd := range s.Commands {
		if cmd.Kind == DrawGlyphs || !s.clipContains(cmd.Clip, point) {
			continue
		}

		fill, ok := s.fillAt(cmd, point)
		if !ok {
			return style.Color{}, false
		}
		if fill.A == 0 {
			continue
		}

		chain := s.LayerChain(cmd.Layer)
		for _, id := range chain {
			if s.Layers[id].Options.Blend != backend.BlendNormal {
				return style.Color{}, false
			}
		}

		stack = s.switchLayers(stack, chain)
		stack[len(stack)-1].add(sampleLayer{pixel: fill.Premultiplied(), opaque: fill.A == 1})
	}

	s.switchLayers(stack, nil)
	if !stack[0].opaque {
		return style.Color{}, false
	}

	pixel := stack[0].pixel
	channel := func(v float32) uint8 {
		return uint8(math.Round(float64(v) * math.MaxUint8))
	}

	return style.RGB(channel(pixel.R), channel(pixel.G), channel(pixel.B)), true
}

// Close each completed group once, retaining the shared ancestor prefix.
func (s SceneSnapshot) switchLayers(stack []sampleLayer, chain []backend.LayerID) []sampleLayer {
	shared := 0
	for shared < len(chain) && shared+1 < len(stack) && stack[shared+1].id == chain[shared] {
		shared++
	}

	for len(stack) > shared+1 {
		last := len(stack) - 1
		group := stack[last]
		stack = stack[:last]
		transparency := s.Layers[group.id].Options.Transparency
		opacity := 1 - transparency
		group.pixel.R *= opacity
		group.pixel.G *= opacity
		group.pixel.B *= opacity
		group.pixel.A *= opacity
		group.opaque = group.opaque && transparency == 0
		stack[last-1].add(group)
	}

	for _, id := range chain[shared:] {
		stack = append(stack, sampleLayer{id: id})
	}

	return stack
}

func (l *sampleLayer) add(group sampleLayer) {
	top := group.pixel
	remaining := 1 - top.A
	l.pixel.R = top.R + l.pixel.R*remaining
	l.pixel.G = top.G + l.pixel.G*remaining
	l.pixel.B = top.B + l.pixel.B*remaining
	l.pixel.A = top.A + l.pixel.A*remaining
	l.opaque = l.opaque || group.opaque
}

func (s SceneSnapshot) clipContains(id backend.ClipID, point geom.Point) bool {
	clip := s.Clips[id]
	if !clip.Bounds.Contains(point) {
		return false
	}

	for _, shape := range clip.Rounded {
		if !covers(shape, point) {
			return false
		}
	}

	return true
}

func (s SceneSnapshot) fillAt(cmd Command, point geom.Point) (backend.Color, bool) {
	switch cmd.Kind {
	case DrawRect:
		return rectColor(s.RectFor(cmd), point), true
	case DrawImage:
		img := s.Images[cmd.Index]

		return backend.Color{}, !covers(backend.NewClip(img.Bounds, img.CornerRadii), point)
	case DrawShadow:
		shadow := s.Shadows[cmd.Index]
		caster := backend.NewClip(shadow.Bounds, shadow.CornerRadii)
		if covers(caster, point) {
			return backend.Color{}, true
		}

		const blurExtent = 3
		pad := shadow.SpreadRadius + blurExtent*max(0, shadow.BlurRadius)
		bounds := shadow.Bounds
		bounds.Origin.X += shadow.Offset.X - pad
		bounds.Origin.Y += shadow.Offset.Y - pad
		bounds.Size.Width += 2 * pad
		bounds.Size.Height += 2 * pad

		return backend.Color{}, !bounds.Contains(point)
	case gputest.CmdBackdropFilter:
		filter := s.BackdropFilters[cmd.Index]
		shape := backend.NewClip(filter.Bounds, filter.CornerRadii)

		return backend.Color{}, !covers(shape, point)
	default:
		return backend.Color{}, false
	}
}

func rectColor(rect backend.Rect, point geom.Point) backend.Color {
	r := rect.CornerRadii
	if !covers(backend.NewClip(rect.Bounds, r), point) {
		return backend.Color{}
	}

	w := rect.BorderWidths
	if w.IsZero() {
		return rect.Background
	}

	inner := rect.Bounds.Inset(geom.Edges(w))
	r.TopLeft -= max(w.Top, w.Left)
	r.TopRight -= max(w.Top, w.Right)
	r.BottomLeft -= max(w.Bottom, w.Left)
	r.BottomRight -= max(w.Bottom, w.Right)
	if covers(backend.NewClip(inner, r), point) {
		return rect.Background
	}

	return rect.BorderColor
}

func covers(shape backend.Clip, point geom.Point) bool {
	box := shape.Bounds
	if !box.Contains(point) {
		return false
	}

	left := point.X - box.Origin.X
	top := point.Y - box.Origin.Y
	right := box.Size.Width - left
	bottom := box.Size.Height - top
	inside := func(x, y, radius float32) bool {
		dx, dy := max(0, radius-x), max(0, radius-y)

		return dx*dx+dy*dy <= radius*radius
	}

	r := shape.Radii

	return inside(left, top, r.TopLeft) && inside(right, top, r.TopRight) &&
		inside(left, bottom, r.BottomLeft) && inside(right, bottom, r.BottomRight)
}
