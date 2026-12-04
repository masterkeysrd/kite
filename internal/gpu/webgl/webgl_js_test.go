//go:build js && wasm

package webgl

import (
	"slices"
	"syscall/js"
	"testing"

	"github.com/masterkeysrd/kite/internal/gpu"
)

func recordingCanvas() js.Value {
	return js.Global().Get("Function").New(`
		const recordedCalls = new Map();
		const context = new Proxy({}, {
			get(target, name) {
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

		return {
			width: 0,
			height: 0,
			getContext: () => context,
			calls: name => recordedCalls.get(name) ?? []
		};
	`).Invoke()
}

func TestDriverCalls(t *testing.T) {
	canvas := recordingCanvas()
	handle := RegisterCanvas(canvas)
	driver, err := NewWindowDriver(handle)
	UnregisterCanvas(handle)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewWindowDriver(handle); err == nil {
		t.Fatal("stale handle resolved")
	}

	if err := driver.Resize(200, 160, 2); err != nil {
		t.Fatal(err)
	}

	pages := []pageKey{
		{format: gpu.FormatR8, page: 2},
		{format: gpu.FormatR8, page: 3},
		{format: gpu.FormatRGBA8, page: 3},
	}
	for _, page := range pages {
		upload := gpu.AtlasUpload{
			Format:     page.format,
			Page:       page.page,
			PageWidth:  8,
			PageHeight: 8,
			Width:      3,
			Height:     1,
			Pixels:     make([]byte, 3*page.format.BytesPerPixel()),
		}
		if err := driver.UploadAtlas([]gpu.AtlasUpload{upload}); err != nil {
			t.Fatal(err)
		}
	}

	if err := driver.Render(mixedScene()); err != nil {
		t.Fatal(err)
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
		if args.Index(3).Int() != 11 {
			t.Errorf("instance texture width: %v", args.Index(3))
		}
		if len(rowCounts) == 0 && pixels.Index(40).Float() != float64(KindShadow) {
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
