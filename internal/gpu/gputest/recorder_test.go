package gputest

import (
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gpu"
)

func TestRecorderOwnsFrameData(t *testing.T) {
	var recorder Recorder
	scene := backend.NewDisplayList()
	bounds := geom.Rect{Size: geom.Size{Width: 30, Height: 20}}
	scene.SetViewport(bounds.Size, 2)
	clip := scene.Clip(bounds, backend.UniformRadii(3))
	clip.DrawBackdropFilter(backend.BackdropFilter{Bounds: bounds, BlurRadius: 4})
	layer := clip.Layer(backend.LayerOptions{Blend: backend.BlendScreen})
	layer.DrawRect(backend.Rect{Bounds: bounds})
	clip.DrawShadow(backend.Shadow{Bounds: bounds})
	clip.DrawGlyphs(backend.Glyph{Bounds: bounds})
	clip.DrawImage(backend.Image{Bounds: bounds})
	if err := DrawAndPresent(&recorder, scene); err != nil {
		t.Fatal(err)
	}
	first, ok := recorder.LastFrame()
	if !ok {
		t.Fatal("missing first frame")
	}
	commands := slices.Clone(first.Commands)
	scene.Reset()
	scene.SetViewport(geom.Size{}, 1)
	scene.DrawImage(backend.Image{})
	scene.DrawGlyphs(backend.Glyph{})
	scene.DrawShadow(backend.Shadow{})
	scene.DrawRect(backend.Rect{})
	scene.DrawBackdropFilter(backend.BackdropFilter{})
	scene.Clip(geom.Rect{}, backend.CornerRadii{}).DrawRect(backend.Rect{Bounds: bounds})
	if err := DrawAndPresent(&recorder, scene); err != nil {
		t.Fatal(err)
	}
	if recorder.FrameCount() != 2 || first.Viewport != bounds.Size || first.ScaleFactor != 2 ||
		!slices.Equal(first.Commands, commands) {
		t.Fatalf("first frame settings or commands changed: %+v", first)
	}
	wantKinds := []CommandKind{CmdBackdropFilter, CmdRect, CmdShadow, CmdGlyphs, CmdImage}
	var kinds []CommandKind
	for _, c := range first.Commands {
		kinds = append(kinds, c.Kind)
	}
	if !slices.Equal(kinds, wantKinds) {
		t.Errorf("first frame kinds = %v, want %v", kinds, wantKinds)
	}
	for name, got := range map[string][]geom.Rect{
		"quad":     boundsOf(first.Rects, func(q backend.Rect) geom.Rect { return q.Bounds }),
		"shadow":   boundsOf(first.Shadows, func(s backend.Shadow) geom.Rect { return s.Bounds }),
		"glyph":    boundsOf(first.Glyphs, func(g backend.Glyph) geom.Rect { return g.Bounds }),
		"image":    boundsOf(first.Images, func(i backend.Image) geom.Rect { return i.Bounds }),
		"backdrop": boundsOf(first.BackdropFilters, func(f backend.BackdropFilter) geom.Rect { return f.Bounds }),
	} {
		if !slices.Equal(got, []geom.Rect{bounds}) {
			t.Errorf("first frame %s bounds = %v, want %v", name, got, bounds)
		}
	}
	for _, c := range first.Commands {
		info := first.Clips[c.Clip]
		if c.Clip == backend.NoClip || info.Bounds != bounds || len(info.Rounded) != 1 ||
			info.Rounded[0].Radii != backend.UniformRadii(3) {
			t.Errorf("command %+v clip = %+v", c, info)
		}
	}
	rect := first.Commands[1]
	chain := first.LayerChain(rect.Layer)
	if len(chain) != 1 || first.Layers[chain[0]].Options.Blend != backend.BlendScreen ||
		first.Layers[chain[0]].Clip != rect.Clip || !first.HasLayerEffect() {
		t.Errorf("rect layers = %v of %+v", chain, first.Layers)
	}
}

func TestRecorderFrameSource(t *testing.T) {
	var recorder Recorder
	recorder.SetViewport(geom.Size{Width: 10, Height: 5}, 3)
	surf := recorder.BeginFrame()
	surf.DrawRect(backend.Rect{Bounds: geom.Rect{Size: geom.Size{Width: 1, Height: 1}}})
	if err := recorder.EndFrame(); err != nil {
		t.Fatal(err)
	}
	frame, ok := recorder.LastFrame()
	if !ok || len(frame.Rects) != 1 || frame.ScaleFactor != 3 || frame.Viewport.Width != 10 {
		t.Fatalf("recorded frame = %+v, present = %v", frame, ok)
	}
	recorder.BeginFrame()
	if err := recorder.EndFrame(); err != nil {
		t.Fatal(err)
	}
	if frame, _ = recorder.LastFrame(); len(frame.Rects) != 0 {
		t.Fatalf("second frame kept %d rects from the first", len(frame.Rects))
	}
}

func TestRecorderKeepsIndependentDisplayLists(t *testing.T) {
	var recorder Recorder
	if _, ok := recorder.LastList(); ok {
		t.Fatal("empty recorder returned a list")
	}
	box := geom.Rect{Size: geom.Size{Width: 4, Height: 4}}
	scene := backend.NewDisplayList()
	scene.SetViewport(box.Size, 2)
	clip := scene.Clip(box, backend.UniformRadii(1))
	clip.DrawRect(backend.Rect{Bounds: box})
	clip.Layer(backend.LayerOptions{Transparency: 0.5}).DrawRect(backend.Rect{Bounds: box})
	if err := DrawAndPresent(&recorder, scene); err != nil {
		t.Fatal(err)
	}
	scene.Reset()
	list, ok := recorder.LastList()
	if !ok || list == scene || list.Len() != 2 {
		t.Fatalf("recorded list = %v, present = %v", list, ok)
	}
	var got []backend.ItemKind
	var layers []backend.LayerOptions
	for it := range list.Items() {
		got = append(got, it.Kind())
		opts, _, _ := list.LayerInfo(it.Layer())
		layers = append(layers, opts)
		if list.ClipBounds(it.Clip()) != box {
			t.Fatalf("clip bounds = %v", list.ClipBounds(it.Clip()))
		}
		if n := len(slices.Collect(list.RoundedClips(it.Clip()))); n == 0 {
			t.Fatal("rounded clip lost in the copy")
		}
	}
	want := []backend.ItemKind{backend.ItemRect, backend.ItemRect}
	if !slices.Equal(got, want) {
		t.Fatalf("kinds = %v, want %v", got, want)
	}
	if layers[0] != (backend.LayerOptions{}) || layers[1].Transparency != 0.5 {
		t.Fatalf("layers = %+v", layers)
	}
	if size, scale := list.Viewport(); size != box.Size || scale != 2 {
		t.Fatalf("viewport = %v @%v", size, scale)
	}
}

func boundsOf[T any](items []T, bounds func(T) geom.Rect) []geom.Rect {
	var result []geom.Rect
	for _, item := range items {
		result = append(result, bounds(item))
	}
	return result
}

func TestRecorderDefinitions(t *testing.T) {
	ids := []backend.TextureID{backend.GlyphTextureID(1, 2, 3), backend.ImageTextureID(4)}
	for _, id := range ids {
		var recorder Recorder
		for _, value := range []byte{12, 99} {
			s := recorder.BeginFrame()
			s.DefineTexture(id, backend.TextureData{Width: 1, Height: 1, Pixels: []byte{value}})
			if err := recorder.EndFrame(); err != nil {
				t.Fatal(err)
			}
			list, ok := recorder.LastList()
			if !ok {
				t.Fatal("missing list")
			}
			count := 0
			for key, data := range list.Defines() {
				count++
				if key != id || !slices.Equal(data.Pixels, []byte{value}) {
					t.Fatalf("list definition = %v, %+v", key, data)
				}
			}
			if count != 1 || !slices.Equal(recorder.Definitions()[id].Pixels, []byte{12}) {
				t.Fatal("definition missing or overwritten")
			}
		}
		recorder.Reset()
		if len(recorder.Definitions()) != 0 {
			t.Fatal("reset retained texture data")
		}
	}
}

func TestRecorderDriverCalls(t *testing.T) {
	var recorder Recorder
	if err := recorder.Resize(100, 200, 2); err != nil {
		t.Fatal(err)
	}
	uploads := []gpu.Upload{{Page: 3, Pixels: []byte{12}}}
	if err := recorder.UploadAtlas(nil, uploads); err != nil {
		t.Fatal(err)
	}
	uploads[0].Page = 0
	uploads[0].Pixels[0] = 255
	got := DeviceWrites(&recorder)
	if len(got) != 1 || got[0].Page != 3 || !slices.Equal(got[0].Pixels, []byte{12}) {
		t.Fatalf("recorded uploads = %+v", got)
	}
	if !slices.Equal(recorder.Resizes(), []ResizeCall{{100, 200, 2}}) {
		t.Fatalf("recorded resizes = %v", recorder.Resizes())
	}
	if err := recorder.Close(); err != nil || !recorder.Closed() {
		t.Fatal("close was not recorded")
	}
	recorder.Reset()
	if _, ok := recorder.LastFrame(); ok || recorder.Closed() ||
		len(recorder.Resizes()) != 0 || len(DeviceWrites(&recorder)) != 0 {
		t.Fatal("reset retained driver state")
	}
}
