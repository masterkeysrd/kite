package gfxtest

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/png"
	"strings"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/internal/gpu"
	"github.com/masterkeysrd/kite/internal/gpu/gputest"
)

// CommandKind identifies an operation in a recorded frame's command list.
type CommandKind = gpu.CommandKind

const (
	// PushClip restricts subsequent drawing to a clip region.
	PushClip = gpu.CmdPushClip
	// PopClip restores the previous clip region.
	PopClip = gpu.CmdPopClip
	// DrawQuad draws a box with its background and border.
	DrawQuad = gpu.CmdQuad
	// DrawShadow draws a box shadow.
	DrawShadow = gpu.CmdShadow
	// DrawGlyphs draws a run of glyphs from the atlas.
	DrawGlyphs = gpu.CmdGlyphs
	// DrawImage draws an image from the atlas.
	DrawImage = gpu.CmdImage
)

// Recorder is an in-memory GFX driver. Its zero value is ready to use.
type Recorder struct{ gputest.Recorder }

var _ gfx.Driver = (*Recorder)(nil)
var _ gfx.Surface = (*Recorder)(nil)

// LastScene returns the most recently recorded frame, or a zero snapshot if none was recorded.
func (r *Recorder) LastScene() SceneSnapshot {
	frame, _ := r.LastFrame()
	return SceneSnapshot{frame, len(frame.Commands)}
}

// DumpSVG returns the last recorded scene as SVG without advancing the engine.
func (e *Environment) DumpSVG() string {
	return e.recorder.DumpSVG()
}

type texelOrigin struct {
	page, x, y uint16
}

type textureKey struct {
	origin texelOrigin
	tint   gpu.Color
}

type svgWriter struct {
	strings.Builder
	textures map[texelOrigin]gpu.AtlasUpload
	ids      map[textureKey]string
}

// DumpSVG converts the last recorded frame to SVG, embedding atlas textures
// so glyphs and images can be viewed without external assets.
func (r *Recorder) DumpSVG() string {
	frame := r.LastScene()
	w := svgWriter{
		textures: make(map[texelOrigin]gpu.AtlasUpload),
		ids:      make(map[textureKey]string),
	}
	for _, upload := range r.Uploads() {
		origin := texelOrigin{upload.Page, upload.X, upload.Y}
		w.textures[origin] = upload
	}

	w.beginFrame(frame.Viewport, frame.ClearColor)
	for _, cmd := range frame.Commands {
		w.drawCommand(&frame, cmd)
	}
	w.WriteString("</svg>")
	return w.String()
}

func (w *svgWriter) beginFrame(viewport geom.Size, background gpu.Color) {
	fmt.Fprintf(w,
		`<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink"`+
			` width="%g" height="%g" viewBox="0 0 %g %g">`,
		viewport.Width, viewport.Height, viewport.Width, viewport.Height,
	)
	w.fill(roundedPath(geom.Rect{Size: viewport}, gpu.CornerRadii{}), background)
}

func (w *svgWriter) drawCommand(frame *SceneSnapshot, cmd gpu.Command) {
	switch cmd.Kind {
	case gpu.CmdQuad:
		w.quad(frame.Quads[cmd.Index])
	case gpu.CmdShadow:
		w.shadow(frame.Shadows[cmd.Index], cmd.Index)
	case gpu.CmdPushClip:
		clip := frame.Clips[cmd.Index]
		w.clip(fmt.Sprintf("clip%d", cmd.Index), clip.Bounds, clip.Radii)
	case gpu.CmdPopClip:
		w.WriteString("</g>")
	case gpu.CmdGlyphs:
		for _, glyph := range frame.Glyphs[cmd.Index : cmd.Index+cmd.Count] {
			w.texture(glyph.Region, glyph.Bounds, glyph.Color, 1)
		}
	case gpu.CmdImage:
		w.drawImage(frame.Images[cmd.Index], cmd.Index)
	}
}

func (w *svgWriter) drawImage(img gpu.ImageQuad, index int) {
	if !img.CornerRadii.IsZero() {
		w.clip(fmt.Sprintf("imageClip%d", index), img.Bounds, img.CornerRadii)
		defer w.WriteString("</g>")
	}
	w.texture(img.Region, img.Bounds, img.Tint, img.Opacity)
}

func roundedPath(b geom.Rect, r gpu.CornerRadii) string {
	r = r.Clamp(min(b.Size.Width, b.Size.Height) / 2)
	left, top := b.Origin.X, b.Origin.Y
	right, bottom := left+b.Size.Width, top+b.Size.Height

	var path strings.Builder
	fmt.Fprintf(&path, "M%g %g", left+r.TopLeft, top)
	fmt.Fprintf(&path, " H%g Q%g %g %g %g",
		right-r.TopRight, right, top, right, top+r.TopRight)
	fmt.Fprintf(&path, " V%g Q%g %g %g %g",
		bottom-r.BottomRight, right, bottom, right-r.BottomRight, bottom)
	fmt.Fprintf(&path, " H%g Q%g %g %g %g",
		left+r.BottomLeft, left, bottom, left, bottom-r.BottomLeft)
	fmt.Fprintf(&path, " V%g Q%g %g %g %g Z",
		top+r.TopLeft, left, top, left+r.TopLeft, top)
	return path.String()
}

func (w *svgWriter) clip(id string, bounds geom.Rect, radii gpu.CornerRadii) {
	fmt.Fprintf(w, `<defs><clipPath id="%s"><path d="%s"/></clipPath></defs>`,
		id, roundedPath(bounds, radii))
	fmt.Fprintf(w, `<g clip-path="url(#%s)">`, id)
}

func channel(v float32) uint8 {
	return uint8(max(0, min(1, v))*255 + 0.5)
}

func (w *svgWriter) fill(path string, c gpu.Color) {
	if c.IsTransparent() {
		return
	}
	fmt.Fprintf(w,
		`<path d="%s" fill="#%02x%02x%02x" fill-opacity="%g" fill-rule="evenodd"/>`,
		path, channel(c.R), channel(c.G), channel(c.B), c.A,
	)
}

func (w *svgWriter) quad(q gpu.Quad) {
	outer := roundedPath(q.Bounds, q.CornerRadii)
	w.fill(outer, q.Background)
	if q.BorderWidths.IsZero() {
		return
	}
	b := q.BorderWidths
	r := q.CornerRadii
	inner := gpu.CornerRadii{
		TopLeft:     max(0, r.TopLeft-max(b.Top, b.Left)),
		TopRight:    max(0, r.TopRight-max(b.Top, b.Right)),
		BottomLeft:  max(0, r.BottomLeft-max(b.Bottom, b.Left)),
		BottomRight: max(0, r.BottomRight-max(b.Bottom, b.Right)),
	}
	w.fill(outer+roundedPath(q.Bounds.Inset(geom.Edges(b)), inner), q.BorderColor)
}

func (w *svgWriter) shadow(s gpu.Shadow, index int) {
	b := s.Bounds
	spread := s.SpreadRadius
	b.Origin.X += s.Offset.X - spread
	b.Origin.Y += s.Offset.Y - spread
	b.Size.Width = max(0, b.Size.Width+2*spread)
	b.Size.Height = max(0, b.Size.Height+2*spread)
	if s.BlurRadius > 0 {
		w.beginBlur(index, b, s.BlurRadius)
		defer w.WriteString("</g>")
	}
	w.fill(roundedPath(b, s.CornerRadii), s.Color)
}

func (w *svgWriter) beginBlur(index int, bounds geom.Rect, radius float32) {
	pad := 2 * radius
	fmt.Fprintf(w,
		`<defs><filter id="blur%d" filterUnits="userSpaceOnUse"`+
			` x="%g" y="%g" width="%g" height="%g">`,
		index, bounds.Origin.X-pad, bounds.Origin.Y-pad,
		bounds.Size.Width+2*pad, bounds.Size.Height+2*pad,
	)
	fmt.Fprintf(w, `<feGaussianBlur stdDeviation="%g"/></filter></defs>`, radius/2)
	fmt.Fprintf(w, `<g filter="url(#blur%d)">`, index)
}

func (w *svgWriter) texture(region gpu.AtlasRegion, b geom.Rect, tint gpu.Color, opacity float32) {
	id, ok := w.textureID(textureKey{texelOrigin{region.Page, region.X, region.Y}, tint})
	if !ok {
		return
	}
	fmt.Fprintf(w,
		`<use xlink:href="#%s" transform="translate(%g %g) scale(%g %g)" opacity="%g"/>`,
		id, b.Origin.X, b.Origin.Y, b.Size.Width, b.Size.Height, opacity,
	)
}

func (w *svgWriter) textureID(key textureKey) (string, bool) {
	if id, ok := w.ids[key]; ok {
		return id, true
	}
	upload, ok := w.textures[key.origin]
	if !ok {
		return "", false
	}
	data, err := encodeTexturePNG(upload, key.tint)
	if err != nil {
		return "", false
	}
	id := fmt.Sprintf("texture%d", len(w.ids))
	fmt.Fprintf(w,
		`<defs><image id="%s" width="1" height="1" preserveAspectRatio="none"`+
			` xlink:href="data:image/png;base64,%s"/></defs>`,
		id, base64.StdEncoding.EncodeToString(data),
	)
	w.ids[key] = id
	return id, true
}

func encodeTexturePNG(u gpu.AtlasUpload, tint gpu.Color) ([]byte, error) {
	img := image.NewNRGBA(image.Rect(0, 0, int(u.Width), int(u.Height)))
	if u.Format == gpu.FormatR8 {
		r, g, b := channel(tint.R), channel(tint.G), channel(tint.B)
		for i := 0; i < len(img.Pix); i += 4 {
			img.Pix[i], img.Pix[i+1], img.Pix[i+2] = r, g, b
			img.Pix[i+3] = uint8(float32(u.Pixels[i/4])*tint.A + 0.5)
		}
	} else {
		factors := [...]float32{tint.R, tint.G, tint.B, tint.A}
		for i := range img.Pix {
			img.Pix[i] = uint8(float32(u.Pixels[i])*factors[i%4] + 0.5)
		}
	}
	var data bytes.Buffer
	err := png.Encode(&data, img)
	return data.Bytes(), err
}
