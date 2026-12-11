package gfxtest

import (
	"bytes"
	"fmt"
	"image"
	"image/png"

	"github.com/masterkeysrd/kite/gfx/backend"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/internal/svg"
)

type texelOrigin struct {
	page, x, y uint16
}

type textureKey struct {
	origin texelOrigin
	tint   backend.Color
}

func channel(v float32) uint8 {
	return uint8(max(0, min(1, v))*255 + 0.5)
}

func (w *svgWriter) texture(
	region backend.TextureRegion,
	b geom.Rect,
	tint backend.Color,
	opacity float32,
) {
	if opacity <= 0 {
		return
	}
	id, ok := w.textureID(textureKey{texelOrigin{region.Page, region.X, region.Y}, tint})
	if !ok {
		return
	}
	w.Use(id, svg.Attrs{
		Opacity: float64(opacity),
		Transform: svg.Transform{
			X:      float64(b.Origin.X),
			Y:      float64(b.Origin.Y),
			ScaleX: float64(b.Size.Width),
			ScaleY: float64(b.Size.Height),
			Scaled: true,
		},
	})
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
	w.Defs()
	w.Image(0, 0, 1, 1, data, svg.Attrs{ID: id})
	w.End()
	w.ids[key] = id
	return id, true
}

func encodeTexturePNG(u backend.TextureUpload, tint backend.Color) ([]byte, error) {
	img := image.NewNRGBA(image.Rect(0, 0, int(u.Width), int(u.Height)))
	if u.Format == backend.FormatR8 {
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
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	err := enc.Encode(&data, img)
	return data.Bytes(), err
}
