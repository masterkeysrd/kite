package gputest

import (
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/backend"
)

func TestRecorderOwnsFrameData(t *testing.T) {
	var recorder Recorder
	scene := backend.NewDisplayList()
	bounds := geom.Rect{Size: geom.Size{Width: 30, Height: 20}}
	scene.SetViewport(bounds.Size, 2)
	scene.SetClearColor(backend.RGBA8(10, 20, 30, 255))
	scene.PushClip(bounds, backend.UniformRadii(3))
	scene.DrawBackdropFilter(backend.BackdropFilter{Bounds: bounds, BlurRadius: 4})
	scene.PushBlend(backend.BlendScreen)
	scene.DrawRect(backend.Rect{Bounds: bounds})
	scene.PopBlend()
	scene.DrawShadow(backend.Shadow{Bounds: bounds})
	scene.DrawGlyphs(backend.Glyph{Bounds: bounds})
	scene.DrawImage(backend.Image{Bounds: bounds})
	scene.PopClip()
	if err := recorder.Render(scene); err != nil {
		t.Fatal(err)
	}
	first, ok := recorder.LastFrame()
	if !ok {
		t.Fatal("missing first frame")
	}
	commands := slices.Clone(first.Commands)
	scene.Reset()
	scene.SetViewport(geom.Size{}, 1)
	scene.SetClearColor(backend.Color{})
	scene.DrawImage(backend.Image{})
	scene.DrawGlyphs(backend.Glyph{})
	scene.DrawShadow(backend.Shadow{})
	scene.DrawRect(backend.Rect{})
	scene.DrawBackdropFilter(backend.BackdropFilter{})
	scene.PushBlend(backend.BlendMultiply)
	scene.PopBlend()
	scene.PushClip(geom.Rect{}, backend.CornerRadii{})
	scene.PopClip()
	if err := recorder.Render(scene); err != nil {
		t.Fatal(err)
	}
	wantClear := backend.RGBA8(10, 20, 30, 255)
	if recorder.FrameCount() != 2 || first.Viewport != bounds.Size || first.ScaleFactor != 2 ||
		first.ClearColor != wantClear || !slices.Equal(first.Commands, commands) {
		t.Fatalf("first frame settings or commands changed: %+v", first)
	}
	wantKinds := []CommandKind{
		CmdPushClip, CmdBackdropFilter, CmdPushBlend, CmdRect, CmdPopBlend,
		CmdShadow, CmdGlyphs, CmdImage, CmdPopClip,
	}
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
		"clip":     boundsOf(first.Clips, func(c backend.Clip) geom.Rect { return c.Bounds }),
		"backdrop": boundsOf(first.BackdropFilters, func(f backend.BackdropFilter) geom.Rect { return f.Bounds }),
	} {
		if !slices.Equal(got, []geom.Rect{bounds}) {
			t.Errorf("first frame %s bounds = %v, want %v", name, got, bounds)
		}
	}
	if !slices.Equal(first.Blends, []backend.BlendMode{backend.BlendScreen}) {
		t.Errorf("first frame blends = %v, want [screen]", first.Blends)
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
	scene.PushClip(box, backend.UniformRadii(1))
	scene.DrawRect(backend.Rect{Bounds: box})
	scene.PopClip()
	if err := recorder.Render(scene); err != nil {
		t.Fatal(err)
	}
	scene.Reset()
	list, ok := recorder.LastList()
	if !ok || list == scene || list.Len() != 3 {
		t.Fatalf("recorded list = %v (len %d), present = %v", list, list.Len(), ok)
	}
	var got []backend.ItemKind
	for it := range list.Items() {
		got = append(got, it.Kind())
	}
	want := []backend.ItemKind{backend.ItemPushClip, backend.ItemRect, backend.ItemPopClip}
	if !slices.Equal(got, want) {
		t.Fatalf("kinds = %v, want %v", got, want)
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

func TestRecorderDriverCalls(t *testing.T) {
	var recorder Recorder
	if err := recorder.Resize(100, 200, 2); err != nil {
		t.Fatal(err)
	}
	uploads := []backend.TextureUpload{{Page: 3, Pixels: []byte{12}}}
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
