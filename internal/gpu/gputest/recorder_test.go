package gputest

import (
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/internal/blend"
	"github.com/masterkeysrd/kite/internal/gpu"
)

func TestRecorderOwnsFrameData(t *testing.T) {
	var recorder Recorder
	scene := gpu.NewScene()
	bounds := geom.Rect{Size: geom.Size{Width: 30, Height: 20}}
	scene.SetViewport(bounds.Size, 2)
	scene.SetClearColor(gpu.RGBA8(10, 20, 30, 255))
	scene.PushClip(bounds, gpu.UniformRadii(3))
	scene.DrawBackdropFilter(gpu.BackdropFilterCmd{Bounds: bounds, BlurRadius: 4})
	scene.PushBlend(blend.Screen)
	scene.DrawQuad(gpu.Quad{Bounds: bounds})
	scene.PopBlend()
	scene.DrawShadow(gpu.Shadow{Bounds: bounds})
	scene.DrawGlyphs(gpu.GlyphInstance{Bounds: bounds})
	scene.DrawImage(gpu.ImageQuad{Bounds: bounds})
	scene.PopClip()
	if err := recorder.Render(scene); err != nil {
		t.Fatal(err)
	}
	first, ok := recorder.LastFrame()
	if !ok {
		t.Fatal("missing first frame")
	}
	commands := slices.Clone(scene.Commands())
	scene.Reset()
	scene.SetViewport(geom.Size{}, 1)
	scene.SetClearColor(gpu.Color{})
	scene.DrawImage(gpu.ImageQuad{})
	scene.DrawGlyphs(gpu.GlyphInstance{})
	scene.DrawShadow(gpu.Shadow{})
	scene.DrawQuad(gpu.Quad{})
	scene.DrawBackdropFilter(gpu.BackdropFilterCmd{})
	scene.PushBlend(blend.Multiply)
	scene.PopBlend()
	scene.PushClip(geom.Rect{}, gpu.CornerRadii{})
	scene.PopClip()
	if err := recorder.Render(scene); err != nil {
		t.Fatal(err)
	}
	if recorder.FrameCount() != 2 || first.Viewport != bounds.Size || first.ScaleFactor != 2 || first.ClearColor != gpu.RGBA8(10, 20, 30, 255) || !slices.Equal(first.Commands, commands) {
		t.Fatalf("first frame settings or commands changed: %+v", first)
	}
	for name, got := range map[string][]geom.Rect{
		"quad":     boundsOf(first.Quads, func(q gpu.Quad) geom.Rect { return q.Bounds }),
		"shadow":   boundsOf(first.Shadows, func(s gpu.Shadow) geom.Rect { return s.Bounds }),
		"glyph":    boundsOf(first.Glyphs, func(g gpu.GlyphInstance) geom.Rect { return g.Bounds }),
		"image":    boundsOf(first.Images, func(i gpu.ImageQuad) geom.Rect { return i.Bounds }),
		"clip":     boundsOf(first.Clips, func(c gpu.Clip) geom.Rect { return c.Bounds }),
		"backdrop": boundsOf(first.BackdropFilters, func(f gpu.BackdropFilterCmd) geom.Rect { return f.Bounds }),
	} {
		if !slices.Equal(got, []geom.Rect{bounds}) {
			t.Errorf("first frame %s bounds = %v, want %v", name, got, bounds)
		}
	}
	if !slices.Equal(first.Blends, []blend.Mode{blend.Screen}) {
		t.Errorf("first frame blends = %v, want [screen]", first.Blends)
	}
}

func boundsOf[T any](items []T, bounds func(T) geom.Rect) []geom.Rect {
	var result []geom.Rect
	for _, item := range items {
		result = append(result, bounds(item))
	}
	return result
}

func TestRecorderDriverCalls(t *testing.T) {
	var recorder Recorder
	if err := recorder.Resize(100, 200, 2); err != nil {
		t.Fatal(err)
	}
	uploads := []gpu.AtlasUpload{{Page: 3, Pixels: []byte{12}}}
	if err := recorder.UploadAtlas(uploads); err != nil {
		t.Fatal(err)
	}
	uploads[0].Page = 0
	uploads[0].Pixels[0] = 255
	if got := recorder.Uploads(); len(got) != 1 || got[0].Page != 3 || !slices.Equal(got[0].Pixels, []byte{12}) {
		t.Fatalf("recorded uploads = %+v", got)
	}
	if !slices.Equal(recorder.Resizes(), []ResizeCall{{100, 200, 2}}) {
		t.Fatalf("recorded resizes = %v", recorder.Resizes())
	}
	if err := recorder.Close(); err != nil || !recorder.Closed() {
		t.Fatal("close was not recorded")
	}
	recorder.Reset()
	if _, ok := recorder.LastFrame(); ok || recorder.Closed() || len(recorder.Resizes()) != 0 || len(recorder.Uploads()) != 0 {
		t.Fatal("reset retained driver state")
	}
}
