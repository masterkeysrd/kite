//go:build js && wasm

package webgl

import (
	"math"
	"slices"
	"syscall/js"
	"testing"

	"github.com/masterkeysrd/kite/gfx/backend"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/internal/gpu"
	gpubatch "github.com/masterkeysrd/kite/internal/gpu/batch"
	"github.com/masterkeysrd/kite/internal/gpu/gputest"
)

var (
	bounds     = gputest.Rect
	mixedScene = gputest.MixedScene
)

func recordingCanvas() js.Value {
	return js.Global().Get("Function").New(`
		const recordedCalls = new Map();
		const context = new Proxy({}, {
			get(target, name) {
				if (name === 'drawingBufferWidth' || name === 'drawingBufferHeight') {
					return name === 'drawingBufferWidth' ? canvas.width : canvas.height;
				}
				return (...args) => {
					if (name === 'texImage2D' && args[8] instanceof Float32Array) {
						args[8] = args[8].slice();
					}

					if (!recordedCalls.has(name)) {
						recordedCalls.set(name, []);
					}
					recordedCalls.get(name).push(args);

					switch (name) {
					case 'getParameter':
						return 4;
					case 'getUniformLocation':
						return args[1];
					default:
						return {};
					}
				};
			}
		});

		const canvas = {
			width: 0,
			height: 0,
			getContext: () => context,
			calls: name => recordedCalls.get(name) ?? []
		};
		return canvas;
	`).Invoke()
}

func TestDriverCalls(t *testing.T) {
	canvas := recordingCanvas()
	driver, err := NewCanvasDriver(canvas)
	if err != nil {
		t.Fatal(err)
	}

	if err := driver.Resize(126, 129, 1.25); err != nil {
		t.Fatal(err)
	}

	pages := []pageKey{
		{format: backend.FormatR8, page: 2},
		{format: backend.FormatR8, page: 3},
		{format: backend.FormatRGBA8, page: 3},
	}
	for _, page := range pages {
		upload := backend.TextureUpload{
			Format:     page.format,
			Page:       page.page,
			PageWidth:  8,
			PageHeight: 8,
			Width:      3,
			Height:     1,
			Pixels:     make([]byte, 3*page.format.BytesPerPixel()),
		}
		if err := driver.UploadAtlas([]backend.TextureUpload{upload}); err != nil {
			t.Fatal(err)
		}
	}

	scene := mixedScene()
	scene.SetViewport(geom.Size{Width: 101, Height: 103}, 1.25)
	if err := gputest.DrawAndPresent(driver, scene); err != nil {
		t.Fatal(err)
	}
	uniform2f := canvas.Call("calls", "uniform2f")
	var viewports []string
	for i := range uniform2f.Length() {
		viewports = append(viewports, uniform2f.Index(i).Call("join", ",").String())
	}
	if !slices.Equal(viewports, []string{"uViewport,101,103", "uBackingSize,126,129"}) {
		t.Errorf("viewport uniforms: %v", viewports)
	}
	for range 2 {
		if err := driver.Close(); err != nil {
			t.Fatal(err)
		}
	}

	wantCallCounts := map[string]int{
		"drawArraysInstanced": 4,
		"texSubImage2D":       3,
		"deleteTexture":       4,
		"deleteVertexArray":   1,
		"deleteProgram":       1,
	}
	for name, want := range wantCallCounts {
		if got := canvas.Call("calls", name).Length(); got != want {
			t.Fatalf("%s: got %d calls, want %d", name, got, want)
		}
	}

	draws := canvas.Call("calls", "drawArraysInstanced")
	for index, wantCount := range []int{4, 1, 1, 1} {
		args := draws.Index(index)
		if args.Index(0).Int() != 5 || args.Index(2).Int() != 4 || args.Index(3).Int() != wantCount {
			t.Errorf("draw %d: %s", index, args.Call("join", ",").String())
		}
	}

	var baseInstances []int
	uniforms := canvas.Call("calls", "uniform1i")
	for index := range uniforms.Length() {
		args := uniforms.Index(index)
		if args.Index(0).String() == "uBaseInstance" {
			baseInstances = append(baseInstances, args.Index(1).Int())
		}
	}
	if !slices.Equal(baseInstances, []int{0, 0, 1, 2}) {
		t.Errorf("base instances: %v", baseInstances)
	}

	uploads := canvas.Call("calls", "texImage2D")
	var rowCounts []int
	for index := range uploads.Length() {
		args := uploads.Index(index)
		pixels := args.Index(8)
		if args.Index(2).Int() != rgba32f || pixels.IsNull() {
			continue
		}
		if args.Index(3).Int() != instanceColumns {
			t.Errorf("instance texture width: %v", args.Index(3))
		}
		if len(rowCounts) == 0 && pixels.Index(40).Float() != float64(gpubatch.KindShadow) {
			t.Errorf("first instance kind: %v", pixels.Index(40))
		}
		rowCounts = append(rowCounts, args.Index(4).Int())
	}
	if !slices.Equal(rowCounts, []int{4, 3}) {
		t.Errorf("instance texture heights: %v", rowCounts)
	}

	alignment := canvas.Call("calls", "pixelStorei").Index(0).Index(1).Int()
	if alignment != 1 {
		t.Errorf("unpack alignment: %d", alignment)
	}
}

func TestGlyphTexelAlignment(t *testing.T) {
	document := js.Global().Get("document")
	if !document.Truthy() {
		t.Skip("requires a browser with WebGL2")
	}
	canvas := document.Call("createElement", "canvas")
	driver, err := NewCanvasDriver(canvas)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = driver.Close() })

	atlas := gpu.NewAtlas(16)
	if _, err := atlas.Insert(gpu.GlyphAtlasKey(1, 1, 0), backend.FormatR8, 1, 1, []byte{255}); err != nil {
		t.Fatal(err)
	}
	const side = 5
	const patch = side + 2
	mask := []byte{
		0, 0, 0, 0, 0,
		0, 255, 64, 0, 0,
		0, 0, 255, 128, 0,
		0, 255, 0, 255, 0,
		0, 0, 0, 0, 0,
	}
	region, err := atlas.Insert(gpu.GlyphAtlasKey(1, 2, 1), backend.FormatR8, side, side, mask)
	if err != nil {
		t.Fatal(err)
	}
	if err := driver.UploadAtlas(atlas.PendingUploads()); err != nil {
		t.Fatal(err)
	}

	viewport := geom.Size{Width: 101, Height: 103}
	white := backend.RGBA8(255, 255, 255, 255)
	for _, tc := range []struct {
		name  string
		scale float32
	}{
		{"1x", 1},
		{"1.25x", 1.25},
		{"2x", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			width := int(math.Round(float64(viewport.Width * tc.scale)))
			height := int(math.Round(float64(viewport.Height * tc.scale)))
			if err := driver.Resize(width, height, tc.scale); err != nil {
				t.Fatal(err)
			}
			x, y := width-side-4, height-side-4
			scene := backend.NewDisplayList()
			scene.SetViewport(viewport, tc.scale)
			scene.DrawGlyphs(backend.Glyph{
				Bounds: bounds(float32(x)/tc.scale, float32(y)/tc.scale, side/tc.scale, side/tc.scale),
				Region: region,
				Color:  white,
			})
			if err := gputest.DrawAndPresent(driver, scene); err != nil {
				t.Fatal(err)
			}

			buffer := js.Global().Get("Uint8Array").New(patch * patch * 4)
			driver.gl.Call("readPixels", x-1, height-y-side-1, patch, patch, rgba, unsignedByte, buffer)
			if err := driver.gl.Call("getError").Int(); err != 0 {
				t.Fatalf("WebGL error %#x", err)
			}
			pixels := make([]byte, buffer.Length())
			js.CopyBytesToGo(pixels, buffer)
			var got, want [patch][patch]byte
			for row := range patch {
				for col := range patch {
					got[row][col] = pixels[((patch-1-row)*patch+col)*4]
					if row > 0 && row <= side && col > 0 && col <= side {
						want[row][col] = mask[(row-1)*side+col-1]
					}
				}
			}
			t.Logf("%dx%d backing pixels, red channel: %v", width, height, got)
			for row := range patch {
				for col := range patch {
					if delta := int(got[row][col]) - int(want[row][col]); delta < -1 || delta > 1 {
						t.Errorf("pixel (%d,%d) = %d, want %d", x+col-1, y+row-1, got[row][col], want[row][col])
					}
				}
			}
		})
	}
}

func noopCanvas() js.Value {
	return js.Global().Get("Function").New(`
		const dummy = {};
		const noop = () => dummy;
		const getParam = () => 4;
		const getUniform = (_, name) => name;
		const context = new Proxy({}, {
			get(target, name) {
				if (name === 'drawingBufferWidth') return canvas.width;
				if (name === 'drawingBufferHeight') return canvas.height;
				if (name === 'getParameter') return getParam;
				if (name === 'getUniformLocation') return getUniform;
				return noop;
			}
		});
		const canvas = {
			width: 0,
			height: 0,
			getContext: () => context
		};
		return canvas;
	`).Invoke()
}

func BenchmarkDriverRender(b *testing.B) {
	canvas := noopCanvas()
	driver, err := NewCanvasDriver(canvas)
	if err != nil {
		b.Fatal(err)
	}
	defer driver.Close()

	if err := driver.Resize(800, 600, 1); err != nil {
		b.Fatal(err)
	}
	for _, page := range []pageKey{
		{format: backend.FormatR8, page: 2},
		{format: backend.FormatR8, page: 3},
		{format: backend.FormatRGBA8, page: 3},
	} {
		upload := backend.TextureUpload{
			Format:     page.format,
			Page:       page.page,
			PageWidth:  64,
			PageHeight: 64,
			Width:      4,
			Height:     4,
			Pixels:     make([]byte, 16*page.format.BytesPerPixel()),
		}
		if err := driver.UploadAtlas([]backend.TextureUpload{upload}); err != nil {
			b.Fatal(err)
		}
	}

	scene := mixedScene()
	scene.SetViewport(geom.Size{Width: 800, Height: 600}, 1)
	if err := gputest.DrawAndPresent(driver, scene); err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	for b.Loop() {
		if err := gputest.DrawAndPresent(driver, scene); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkDriverUploadAtlas(b *testing.B) {
	canvas := noopCanvas()
	driver, err := NewCanvasDriver(canvas)
	if err != nil {
		b.Fatal(err)
	}
	defer driver.Close()

	uploads := []backend.TextureUpload{{
		Format:     backend.FormatR8,
		Page:       0,
		PageWidth:  256,
		PageHeight: 256,
		X:          8,
		Y:          8,
		Width:      16,
		Height:     16,
		Pixels:     make([]byte, 16*16),
	}}
	if err := driver.UploadAtlas(uploads); err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	for b.Loop() {
		if err := driver.UploadAtlas(uploads); err != nil {
			b.Fatal(err)
		}
	}
}

func feedbackCheckingCanvas() js.Value {
	return js.Global().Get("Function").New(`
		let nextID = 1;
		let activeUnit = 0;
		const boundTex = new Map();
		let boundFBO = null;
		const fboAttachments = new Map();
		const feedbackErrors = [];

		const context = new Proxy({}, {
			get(target, name) {
				if (name === 'drawingBufferWidth' || name === 'drawingBufferHeight') {
					return name === 'drawingBufferWidth' ? canvas.width : canvas.height;
				}
				return (...args) => {
					switch (name) {
					case 'getParameter':
						return 1024;
					case 'getUniformLocation':
						return args[1];
					case 'createTexture':
						return { id: nextID++ };
					case 'createFramebuffer':
						return { id: nextID++ };
					case 'activeTexture':
						activeUnit = args[0] - 0x84C0;
						return undefined;
					case 'bindTexture':
						boundTex.set(activeUnit, args[1] ?? null);
						return undefined;
					case 'bindFramebuffer':
						boundFBO = args[1] ?? null;
						return undefined;
					case 'framebufferTexture2D':
						if (boundFBO) {
							fboAttachments.set(boundFBO, args[3] ?? null);
						}
						return undefined;
					case 'drawArraysInstanced':
						if (boundFBO) {
							const attached = fboAttachments.get(boundFBO);
							if (attached) {
								for (const [unit, tex] of boundTex.entries()) {
									if (tex === attached) {
										feedbackErrors.push('unit ' + unit + ' samples active FBO attachment ' + attached.id);
									}
								}
							}
						}
						return undefined;
					default:
						return {};
					}
				};
			}
		});

		const canvas = {
			width: 0,
			height: 0,
			getContext: () => context,
			feedbackErrors: () => feedbackErrors,
		};
		return canvas;
	`).Invoke()
}

func TestRenderEffects_NoFramebufferTextureFeedbackLoop(t *testing.T) {
	canvas := feedbackCheckingCanvas()
	driver, err := NewCanvasDriver(canvas)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()

	if err := driver.Resize(200, 120, 1); err != nil {
		t.Fatal(err)
	}

	buildEffectScene := func(blurRadius float32) *backend.DisplayList {
		s := backend.NewDisplayList()
		s.SetViewport(geom.Size{Width: 200, Height: 120}, 1)
		s.DrawRect(backend.Rect{
			Bounds:     bounds(0, 0, 200, 120),
			Background: backend.RGBA8(40, 80, 160, 255),
		})
		s.DrawBackdropFilter(backend.BackdropFilter{
			Bounds:     bounds(10, 10, 80, 60),
			BlurRadius: blurRadius,
			HasMatrix:  true,
		})
		multiply := s.Layer(backend.LayerOptions{Blend: backend.BlendMultiply})
		multiply.DrawRect(backend.Rect{
			Bounds:     bounds(30, 20, 60, 40),
			Background: backend.RGBA8(220, 90, 90, 255),
		})
		exclusion := multiply.Layer(backend.LayerOptions{
			Blend:        backend.BlendExclusion,
			Transparency: 0.25,
		})
		exclusion.DrawRect(backend.Rect{
			Bounds:     bounds(40, 25, 30, 20),
			Background: backend.RGBA8(90, 220, 120, 255),
		})
		return s
	}

	// Render multiple frames toggling blur vs matrix-only backdrop filters so
	// pooled FBO targets and sceneTarget are reused across frames.
	for _, blur := range []float32{0, 6, 0, 8} {
		if err := gputest.DrawAndPresent(driver, buildEffectScene(blur)); err != nil {
			t.Fatal(err)
		}
	}

	errs := canvas.Call("feedbackErrors")
	if errs.Length() > 0 {
		var msgs []string
		for i := range errs.Length() {
			msgs = append(msgs, errs.Index(i).String())
		}
		t.Fatalf("WebGL feedback loops detected:\n%v", msgs)
	}
}
