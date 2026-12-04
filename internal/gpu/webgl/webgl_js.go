//go:build js && wasm

package webgl

import (
	"errors"
	"fmt"
	"syscall/js"
	"unsafe"

	"github.com/masterkeysrd/kite/internal/gpu"
)

const (
	vertexShader     = 0x8B31
	fragmentShader   = 0x8B30
	compileStatus    = 0x8B81
	linkStatus       = 0x8B82
	maxTextureSize   = 0x0D33
	blend            = 0x0BE2
	oneMinusSrcAlpha = 0x0303
	unpackAlignment  = 0x0CF5
	textureMinFilter = 0x2801
	textureMagFilter = 0x2800
	textureWrapS     = 0x2802
	textureWrapT     = 0x2803
	colorBufferBit   = 0x4000
	triangleStrip    = 5

	texture2D    = 0x0DE1
	texture0     = 0x84C0
	nearest      = 0x2600
	linear       = 0x2601
	clampEdge    = 0x812F
	rgba32f      = 0x8814
	rgba8        = 0x8058
	r8           = 0x8229
	red          = 0x1903
	rgba         = 0x1908
	unsignedByte = 0x1401
	floatType    = 0x1406
)

type pageKey struct {
	format gpu.TextureFormat
	page   uint16
}

type Driver struct {
	canvas      js.Value
	gl          js.Value
	program     js.Value
	vao         js.Value
	instances   js.Value
	viewport    js.Value
	backingSize js.Value
	scale       js.Value
	base        js.Value
	scratch     js.Value
	scratchSize int
	maxRows     int
	pages       map[pageKey]js.Value
	batcher     Batcher
}

var _ gpu.Driver = (*Driver)(nil)

var errClosed = errors.New("webgl: driver closed")

func NewCanvasDriver(canvas js.Value) (*Driver, error) {
	if !canvas.Truthy() || canvas.Get("getContext").Type() != js.TypeFunction {
		return nil, errors.New("webgl: expected a canvas")
	}
	gl := canvas.Call("getContext", "webgl2", map[string]any{
		"alpha":              false,
		"antialias":          false,
		"depth":              false,
		"stencil":            false,
		"premultipliedAlpha": true,
	})
	if !gl.Truthy() {
		return nil, errors.New("webgl: WebGL 2 unavailable")
	}

	program := gl.Call("createProgram")
	stages := []struct {
		kind   int
		source string
	}{
		{vertexShader, vertexSource},
		{fragmentShader, fragmentSource},
	}

	for _, stage := range stages {
		shader := gl.Call("createShader", stage.kind)
		gl.Call("shaderSource", shader, stage.source)
		gl.Call("compileShader", shader)
		if !gl.Call("getShaderParameter", shader, compileStatus).Truthy() {
			log := gl.Call("getShaderInfoLog", shader)
			gl.Call("deleteShader", shader)
			gl.Call("deleteProgram", program)
			return nil, fmt.Errorf("webgl: shader compilation: %s", log.String())
		}
		gl.Call("attachShader", program, shader)
		gl.Call("deleteShader", shader)
	}

	gl.Call("linkProgram", program)
	if !gl.Call("getProgramParameter", program, linkStatus).Truthy() {
		log := gl.Call("getProgramInfoLog", program)
		gl.Call("deleteProgram", program)
		return nil, fmt.Errorf("webgl: program link: %s", log.String())
	}
	gl.Call("useProgram", program)
	uniform := func(name string) js.Value {
		return gl.Call("getUniformLocation", program, name)
	}
	d := &Driver{
		canvas:      canvas,
		gl:          gl,
		program:     program,
		vao:         gl.Call("createVertexArray"),
		viewport:    uniform("uViewport"),
		backingSize: uniform("uBackingSize"),
		scale:       uniform("uScale"),
		base:        uniform("uBaseInstance"),
		maxRows:     gl.Call("getParameter", maxTextureSize).Int(),
		pages:       make(map[pageKey]js.Value),
	}
	if d.maxRows <= 0 {
		_ = d.Close()
		return nil, errors.New("webgl: no texture storage available")
	}
	gl.Call("bindVertexArray", d.vao)
	gl.Call("enable", blend)
	gl.Call("blendFunc", 1, oneMinusSrcAlpha)
	gl.Call("pixelStorei", unpackAlignment, 1)
	for unit, name := range []string{"uInstances", "uGlyphs", "uImages"} {
		gl.Call("uniform1i", uniform(name), unit)
	}
	d.instances = d.newTexture(0, nearest)
	gl.Call("texImage2D", texture2D, 0, rgba32f, 11, 1, 0, rgba, floatType, js.Null())
	return d, nil
}

func (d *Driver) newTexture(unit, filter int) js.Value {
	gl := d.gl
	texture := gl.Call("createTexture")
	gl.Call("activeTexture", texture0+unit)
	gl.Call("bindTexture", texture2D, texture)
	gl.Call("texParameteri", texture2D, textureMinFilter, filter)
	gl.Call("texParameteri", texture2D, textureMagFilter, filter)
	gl.Call("texParameteri", texture2D, textureWrapS, clampEdge)
	gl.Call("texParameteri", texture2D, textureWrapT, clampEdge)
	return texture
}

func (d *Driver) Resize(widthPx, heightPx int, _ float32) error {
	if !d.gl.Truthy() {
		return errClosed
	}
	if d.canvas.Get("width").Int() != widthPx {
		d.canvas.Set("width", widthPx)
	}
	if d.canvas.Get("height").Int() != heightPx {
		d.canvas.Set("height", heightPx)
	}
	d.gl.Call("viewport", 0, 0, widthPx, heightPx)
	return nil
}

func (d *Driver) copyBytes(data []byte) js.Value {
	if len(data) > d.scratchSize {
		d.scratch = js.Global().Get("Uint8Array").New(len(data))
		d.scratchSize = len(data)
	}
	js.CopyBytesToJS(d.scratch, data)
	return d.scratch
}

func (d *Driver) UploadAtlas(uploads []gpu.AtlasUpload) error {
	if !d.gl.Truthy() {
		return errClosed
	}
	for _, u := range uploads {
		internal, format, unit := r8, red, 1
		if u.Format == gpu.FormatRGBA8 {
			internal, format, unit = rgba8, rgba, 2
		}
		bytesPerPixel := u.Format.BytesPerPixel()
		expectedBytes := int(u.Width) * int(u.Height) * bytesPerPixel
		outsidePage := int(u.X)+int(u.Width) > int(u.PageWidth) ||
			int(u.Y)+int(u.Height) > int(u.PageHeight)
		if bytesPerPixel == 0 || expectedBytes == 0 || len(u.Pixels) != expectedBytes || outsidePage {
			return errors.New("webgl: invalid atlas upload")
		}
		key := pageKey{u.Format, u.Page}
		texture, exists := d.pages[key]
		if !exists {
			d.pages[key] = d.newTexture(unit, linear)
			d.gl.Call("texImage2D", texture2D, 0, internal,
				u.PageWidth, u.PageHeight, 0, format, unsignedByte, js.Null(),
			)
		} else {
			d.gl.Call("activeTexture", texture0+unit)
			d.gl.Call("bindTexture", texture2D, texture)
		}
		d.gl.Call("texSubImage2D", texture2D, 0, u.X, u.Y,
			u.Width, u.Height, format, unsignedByte, d.copyBytes(u.Pixels),
		)
	}
	return nil
}

func (d *Driver) Render(scene *gpu.Scene) error {
	if !d.gl.Truthy() {
		return errClosed
	}
	gl := d.gl
	clear := scene.ClearColor().Premultiplied()
	gl.Call("clearColor", clear.R, clear.G, clear.B, clear.A)
	gl.Call("clear", colorBufferBit)
	viewport := scene.Viewport()
	gl.Call("uniform2f", d.viewport, viewport.Width, viewport.Height)
	gl.Call("uniform2f", d.backingSize, gl.Get("drawingBufferWidth"), gl.Get("drawingBufferHeight"))
	gl.Call("uniform1f", d.scale, scene.ScaleFactor())
	batches := d.batcher.Build(scene)
	instances := d.batcher.Instances
	batchIndex := 0
	for start := 0; start < len(instances); {
		end := min(start+d.maxRows, len(instances))
		chunk := instances[start:end]
		byteCount := len(chunk) * int(unsafe.Sizeof(Instance{}))
		bytes := unsafe.Slice((*byte)(unsafe.Pointer(&chunk[0])), byteCount)
		buffer := d.copyBytes(bytes).Get("buffer")
		floats := js.Global().Get("Float32Array").New(buffer, 0, len(bytes)/4)
		gl.Call("activeTexture", texture0)
		gl.Call("bindTexture", texture2D, d.instances)
		gl.Call("texImage2D", texture2D, 0, rgba32f, 11, len(chunk), 0, rgba, floatType, floats)
		for batchIndex < len(batches) {
			batch := batches[batchIndex]
			if batch.First >= end {
				break
			}
			if batch.Textured {
				texture, ok := d.pages[pageKey{batch.Format, batch.Page}]
				if !ok {
					return fmt.Errorf("webgl: missing atlas page %d", batch.Page)
				}
				unit := 1
				if batch.Format == gpu.FormatRGBA8 {
					unit = 2
				}
				gl.Call("activeTexture", texture0+unit)
				gl.Call("bindTexture", texture2D, texture)
			}
			first := max(start, batch.First)
			last := batch.First + batch.Count
			gl.Call("uniform1i", d.base, first-start)
			gl.Call("drawArraysInstanced", triangleStrip, 0, 4, min(end, last)-first)
			if last > end {
				break
			}
			batchIndex++
		}
		start = end
	}
	return nil
}

func (d *Driver) Close() error {
	if !d.gl.Truthy() {
		return nil
	}
	for _, page := range d.pages {
		d.gl.Call("deleteTexture", page)
	}
	d.gl.Call("deleteTexture", d.instances)
	d.gl.Call("deleteVertexArray", d.vao)
	d.gl.Call("useProgram", js.Null())
	d.gl.Call("deleteProgram", d.program)
	*d = Driver{}
	return nil
}
