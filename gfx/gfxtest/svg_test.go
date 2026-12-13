package gfxtest_test

import (
	"encoding/base64"
	"encoding/xml"
	"image/color"
	"image/png"
	"slices"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/gfx/backend"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
)

func TestDumpSVGDrawOrderAndClipping(t *testing.T) {
	bounds := geom.Rect{Size: geom.Size{Width: 10, Height: 10}}
	red := backend.Color{R: 1, A: 1}
	blue := backend.Color{B: 1, A: 1}
	redQuad := backend.Rect{Bounds: bounds, Background: red}
	blueQuad := backend.Rect{Bounds: bounds, Background: blue}

	draw := func(scene backend.Surface) {
		outer := scene.Clip(bounds, backend.CornerRadii{})
		inner := outer.Clip(geom.Rect{Size: geom.Size{Width: 5, Height: 5}}, backend.CornerRadii{})
		scene.DrawRect(redQuad)
		outer.DrawShadow(backend.Shadow{Bounds: bounds, Color: blue})
		inner.DrawRect(redQuad)
		outer.DrawRect(blueQuad)
		scene.DrawRect(redQuad)
	}

	var root svgNode
	decodeScene(t, bounds.Size, draw, &root)
	want := []string{
		"#ff0000",
		"define clip1", "url(#clip1)", "#0000ff", "pop",
		"define clip2", "url(#clip2)", "#ff0000", "pop",
		"define clip3", "url(#clip3)", "#0000ff", "pop",
		"#ff0000",
	}
	if got := root.drawOrder(); !slices.Equal(got, want) {
		t.Fatalf("draw order = %v, want %v", got, want)
	}
}

func TestDumpSVGRoundedClipsNestAndLayersGroup(t *testing.T) {
	bounds := geom.Rect{Size: geom.Size{Width: 10, Height: 10}}
	red := backend.Rect{Bounds: bounds, Background: backend.Color{R: 1, A: 1}}
	blue := backend.Rect{Bounds: bounds, Background: backend.Color{B: 1, A: 1}}

	draw := func(scene backend.Surface) {
		rounded := scene.
			Clip(bounds, backend.UniformRadii(4)).
			Clip(geom.Rect{Size: geom.Size{Width: 8, Height: 8}}, backend.UniformRadii(2))
		rounded.DrawRect(red)
		layer := scene.Layer(backend.LayerOptions{Transparency: 0.5})
		layer.DrawRect(red)
		layer.DrawRect(blue)
		scene.DrawRect(blue)
	}

	var root svgNode
	decodeScene(t, bounds.Size, draw, &root)
	want := []string{
		"define clip1", "url(#clip1)",
		"define clip2", "url(#clip2)",
		"define clip3", "url(#clip3)",
		"#ff0000", "pop", "pop", "pop",
		"opacity 0.5", "#ff0000", "#0000ff", "pop",
		"#0000ff",
	}
	if got := root.drawOrder(); !slices.Equal(got, want) {
		t.Fatalf("draw order = %v, want %v", got, want)
	}
}

func TestDumpSVGTextures(t *testing.T) {
	bounds := geom.Rect{Size: geom.Size{Width: 2, Height: 3}}
	glyph := backend.Glyph{Bounds: bounds, Color: backend.Color{R: 1, A: 0.5}}
	draw := func(scene backend.Surface) {
		scene.DefineTexture(glyph.Texture, backend.TextureData{
			Format: backend.FormatR8, Width: 1, Height: 1, Pixels: []byte{128},
		})
		scene.DefineTexture(backend.ImageTextureID(1), backend.TextureData{
			Format: backend.FormatRGBA8, Width: 1, Height: 1,
			Pixels: []byte{100, 60, 40, 200},
		})
		scene.DrawGlyphs(glyph)
		glyph.Bounds.Origin.X = 4
		scene.DrawGlyphs(glyph)
		glyph.Color = backend.Color{B: 1, A: 1}
		scene.DrawGlyphs(glyph)
		scene.DrawImage(backend.Image{
			Bounds:       bounds,
			Texture:      backend.ImageTextureID(1),
			Tint:         backend.Color{R: 0.5, G: 1, B: 0.25, A: 0.5},
			Transparency: 0.75,
		})
	}

	var doc textureDocument
	decodeScene(t, geom.Size{Width: 8, Height: 8}, draw, &doc)
	if got := len(doc.Images); got != 3 {
		t.Fatalf("texture definitions = %d, want 3", got)
	}
	pixels := make(map[string]color.NRGBA)
	for _, def := range doc.Images {
		pixels["#"+def.ID] = def.firstPixel(t)
	}

	const origin = "translate(0 0) scale(2 3)"
	const shifted = "translate(4 0) scale(2 3)"
	red := color.NRGBA{R: 255, A: 64}
	blue := color.NRGBA{B: 255, A: 128}
	tinted := color.NRGBA{R: 50, G: 60, B: 10, A: 100}
	want := []struct {
		pixel     color.NRGBA
		transform string
		opacity   float32
	}{
		{red, origin, 1},
		{red, shifted, 1},
		{blue, shifted, 1},
		{tinted, origin, 0.25},
	}
	if len(doc.Uses) != len(want) {
		t.Fatalf("placements = %d, want %d", len(doc.Uses), len(want))
	}
	if doc.Uses[0].Href != doc.Uses[1].Href {
		t.Error("repeated glyph did not reuse its texture")
	}
	for i, use := range doc.Uses {
		if got := pixels[use.Href]; got != want[i].pixel {
			t.Errorf("placement %d: pixel = %v, want %v", i, got, want[i].pixel)
		}
		if use.Transform != want[i].transform {
			t.Errorf("placement %d: transform = %q, want %q", i, use.Transform, want[i].transform)
		}
		if use.Opacity != want[i].opacity {
			t.Errorf("placement %d: opacity = %g, want %g", i, use.Opacity, want[i].opacity)
		}
	}
}

func decodeScene(
	t *testing.T,
	viewport geom.Size,
	draw func(backend.Surface),
	dst any,
) {
	t.Helper()
	var recorder gfxtest.Recorder
	recorder.SetViewport(viewport, 1)
	draw(recorder.BeginFrame())
	if err := recorder.EndFrame(); err != nil {
		t.Fatal(err)
	}
	frame := recorder.LastScene()
	for _, glyph := range frame.Glyphs {
		if _, ok := recorder.Definitions()[glyph.Texture]; !ok {
			t.Fatalf("missing glyph definition %v", glyph.Texture)
		}
	}
	for _, img := range frame.Images {
		if _, ok := recorder.Definitions()[img.Texture]; !ok {
			t.Fatalf("missing image definition %v", img.Texture)
		}
	}
	if err := xml.Unmarshal([]byte(recorder.DumpSVG()), dst); err != nil {
		t.Fatal(err)
	}
}

type svgNode struct {
	XMLName  xml.Name
	ID       string    `xml:"id,attr"`
	Clip     string    `xml:"clip-path,attr"`
	Opacity  string    `xml:"opacity,attr"`
	Fill     string    `xml:"fill,attr"`
	Children []svgNode `xml:",any"`
}

func (n svgNode) drawOrder() []string {
	var steps []string
	switch n.XMLName.Local {
	case "path":
		if n.Fill != "" {
			steps = append(steps, n.Fill)
		}
	case "clipPath":
		steps = append(steps, "define "+n.ID)
	case "g":
		if n.Clip != "" {
			steps = append(steps, n.Clip)
		}
		if n.Opacity != "" {
			steps = append(steps, "opacity "+n.Opacity)
		}
	}
	for _, child := range n.Children {
		steps = append(steps, child.drawOrder()...)
	}
	if n.XMLName.Local == "g" {
		steps = append(steps, "pop")
	}
	return steps
}

type textureDocument struct {
	Images []svgImage `xml:"defs>image"`
	Uses   []struct {
		Href      string  `xml:"http://www.w3.org/1999/xlink href,attr"`
		Transform string  `xml:"transform,attr"`
		Opacity   float32 `xml:"opacity,attr"`
	} `xml:"use"`
}

type svgImage struct {
	ID   string `xml:"id,attr"`
	Href string `xml:"http://www.w3.org/1999/xlink href,attr"`
}

func (def svgImage) firstPixel(t *testing.T) color.NRGBA {
	t.Helper()
	data, ok := strings.CutPrefix(def.Href, "data:image/png;base64,")
	if !ok {
		t.Fatalf("missing embedded PNG for %q", def.ID)
	}
	decoded := base64.NewDecoder(base64.StdEncoding, strings.NewReader(data))
	img, err := png.Decode(decoded)
	if err != nil {
		t.Fatalf("decoding texture %q: %v", def.ID, err)
	}
	return color.NRGBAModel.Convert(img.At(0, 0)).(color.NRGBA)
}
