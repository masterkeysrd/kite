//go:build js && wasm

package webgl

import (
	"errors"
	"fmt"
	"syscall/js"
	"unsafe"

	"github.com/masterkeysrd/kite/gfx/backend"

	"github.com/masterkeysrd/kite/internal/gpu"
	gpubatch "github.com/masterkeysrd/kite/internal/gpu/batch"
)

const instanceColumns = 14

const (
	vertexShader     = 0x8B31
	fragmentShader   = 0x8B30
	compileStatus    = 0x8B81
	linkStatus       = 0x8B82
	maxTextureSize   = 0x0D33
	glBlend          = 0x0BE2
	oneMinusSrcAlpha = 0x0303
	unpackAlignment  = 0x0CF5
	textureMinFilter = 0x2801
	textureMagFilter = 0x2800
	textureWrapS     = 0x2802
	textureWrapT     = 0x2803
	colorBufferBit   = 0x4000
	triangleStrip    = 5

	texture2D        = 0x0DE1
	texture0         = 0x84C0
	nearest          = 0x2600
	linear           = 0x2601
	clampEdge        = 0x812F
	rgba32f          = 0x8814
	rgba8            = 0x8058
	r8               = 0x8229
	red              = 0x1903
	rgba             = 0x1908
	unsignedByte     = 0x1401
	floatType        = 0x1406
	framebuffer      = 0x8D40
	colorAttachment0 = 0x8CE0
)

var (
	argTexture2D      any = texture2D
	argColorBufferBit any = colorBufferBit
	argRGBA32F        any = rgba32f
	argRGBA8          any = rgba8
	argR8             any = r8
	argRed            any = red
	argRGBA           any = rgba
	argUnsignedByte   any = unsignedByte
	argFloatType      any = floatType
	argTextureUnit        = [3]any{texture0, texture0 + 1, texture0 + 2}
)

type pageKey struct {
	format backend.TextureFormat
	page   uint16
}

type Driver struct {
	placements    *gpu.DeviceAtlas
	canvas        js.Value
	gl            js.Value
	program       js.Value
	vao           js.Value
	instances     js.Value
	viewport      js.Value
	backingSize   js.Value
	backingW      int
	backingH      int
	lastViewportW float32
	lastViewportH float32
	lastBackingW  int
	lastBackingH  int
	lastScale     float32
	hasClear      bool
	activeUnit    int
	boundTex      [3]js.Value
	scale         js.Value
	base          js.Value
	scratch       js.Value
	scratchFloats js.Value
	scratchSize   int
	maxRows       int
	pages         map[pageKey]js.Value
	scratchA      effectTarget
	scratchB      effectTarget
	sceneTarget   effectTarget
	layerPool     []effectTarget
	activeLayers  []effectTarget
	batcher       gpubatch.Batcher
}

type effectTarget struct {
	tex    js.Value
	fbo    js.Value
	width  int
	height int
}

var _ gpu.Driver = (*Driver)(nil)
var _ gpu.Surface = (*Driver)(nil)

// SupportsTransparent reports browser canvas compositing.
func (d *Driver) SupportsTransparent() bool {
	attrs := d.gl.Call("getContextAttributes")
	return attrs.Truthy() && attrs.Get("alpha").Truthy()
}

// SetTransparent leaves compositing to the browser.
func (*Driver) SetTransparent(bool) error { return nil }

// SetFrameCanvas leaves the canvas fill to the browser.
func (*Driver) SetFrameCanvas(backend.Color) {}

var errClosed = errors.New("webgl: driver closed")

// CanvasDriverOptions configures the WebGL2 context backing a canvas driver.
type CanvasDriverOptions struct {
	// Transparent creates the context with an alpha buffer so the page content
	// shows through premultiplied-alpha canvas pixels.
	Transparent bool
}

func NewCanvasDriver(canvas js.Value) (*Driver, error) {
	return NewCanvasDriverOptions(canvas, CanvasDriverOptions{})
}

func NewCanvasDriverOptions(canvas js.Value, opts CanvasDriverOptions) (*Driver, error) {
	if !canvas.Truthy() || canvas.Get("getContext").Type() != js.TypeFunction {
		return nil, errors.New("webgl: expected a canvas")
	}
	gl := canvas.Call("getContext", "webgl2", map[string]any{
		"alpha":              opts.Transparent,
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
		activeUnit:  -1,
		maxRows:     gl.Call("getParameter", maxTextureSize).Int(),
		pages:       make(map[pageKey]js.Value),
		batcher:     gpubatch.Batcher{FloatTail: true},
	}
	if d.maxRows <= 0 {
		_ = d.Close()
		return nil, errors.New("webgl: no texture storage available")
	}
	gl.Call("bindVertexArray", d.vao)
	gl.Call("enable", glBlend)
	gl.Call("blendFunc", 1, oneMinusSrcAlpha)
	gl.Call("pixelStorei", unpackAlignment, 1)
	for unit, name := range []string{"uInstances", "uGlyphs", "uImages"} {
		gl.Call("uniform1i", uniform(name), unit)
	}
	d.instances = d.newTexture(0, nearest)
	gl.Call("texImage2D", texture2D, 0, rgba32f, instanceColumns, 1, 0, rgba, floatType, js.Null())
	return d, nil
}

func (d *Driver) bindTexture(unit int, texture js.Value) {
	if d.activeUnit == unit && d.boundTex[unit].Equal(texture) {
		return
	}
	if d.activeUnit != unit {
		d.gl.Call("activeTexture", argTextureUnit[unit])
		d.activeUnit = unit
	}
	if !d.boundTex[unit].Equal(texture) {
		d.gl.Call("bindTexture", argTexture2D, texture)
		d.boundTex[unit] = texture
	}
}

func (d *Driver) unbindTexture(texture js.Value) {
	if !texture.Truthy() {
		return
	}
	for unit := 1; unit < len(d.boundTex); unit++ {
		if d.boundTex[unit].Equal(texture) {
			d.bindTexture(unit, js.Null())
		}
	}
}

func (d *Driver) bindTarget(target effectTarget) {
	d.unbindTexture(target.tex)
	d.gl.Call("bindFramebuffer", framebuffer, target.fbo)
}

func (d *Driver) newTexture(unit, filter int) js.Value {
	gl := d.gl
	texture := gl.Call("createTexture")
	d.bindTexture(unit, texture)
	gl.Call("texParameteri", argTexture2D, textureMinFilter, filter)
	gl.Call("texParameteri", argTexture2D, textureMagFilter, filter)
	gl.Call("texParameteri", argTexture2D, textureWrapS, clampEdge)
	gl.Call("texParameteri", argTexture2D, textureWrapT, clampEdge)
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
	if d.backingW != widthPx || d.backingH != heightPx {
		d.releaseEffectTargets()
	}
	d.backingW = widthPx
	d.backingH = heightPx
	d.gl.Call("viewport", 0, 0, widthPx, heightPx)
	return nil
}

func (d *Driver) copyBytes(data []byte) js.Value {
	if len(data) > d.scratchSize {
		size := (len(data) + 3) &^ 3
		d.scratch = js.Global().Get("Uint8Array").New(size)
		d.scratchFloats = js.Global().Get("Float32Array").New(d.scratch.Get("buffer"))
		d.scratchSize = size
	}
	js.CopyBytesToJS(d.scratch, data)
	return d.scratch
}

func (d *Driver) UploadAtlas(atlas *gpu.DeviceAtlas, uploads []gpu.Upload) error {
	if !d.gl.Truthy() {
		return errClosed
	}
	d.placements = atlas
	for _, u := range uploads {
		internal, format, unit := argR8, argRed, 1
		if u.Format == backend.FormatRGBA8 {
			internal, format, unit = argRGBA8, argRGBA, 2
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
			d.gl.Call("texImage2D", argTexture2D, 0, internal,
				u.PageWidth, u.PageHeight, 0, format, argUnsignedByte, js.Null(),
			)
		} else {
			d.bindTexture(unit, texture)
		}
		d.gl.Call("texSubImage2D", argTexture2D, 0, u.X, u.Y,
			u.Width, u.Height, format, argUnsignedByte, d.copyBytes(u.Pixels),
		)
	}
	return nil
}

// Draw submits commands to the canvas. The browser presents it automatically.
func (d *Driver) Draw(scene *backend.DisplayList) (gpu.DrawnFrame, error) {
	if err := d.draw(scene); err != nil {
		return nil, err
	}
	return gpu.NopSurface{}, nil
}

func (d *Driver) draw(scene *backend.DisplayList) error {
	if !d.gl.Truthy() {
		return errClosed
	}
	if d.gl.Call("isContextLost").Bool() {
		return &backend.BackendError{Err: errors.New("webgl: context lost")}
	}
	gl := d.gl
	if !d.hasClear {
		gl.Call("clearColor", 0, 0, 0, 0)
		d.hasClear = true
	}
	gl.Call("clear", argColorBufferBit)
	viewport, scale := scene.Viewport()
	if viewport.Width != d.lastViewportW || viewport.Height != d.lastViewportH {
		gl.Call("uniform2f", d.viewport, viewport.Width, viewport.Height)
		d.lastViewportW = viewport.Width
		d.lastViewportH = viewport.Height
	}
	backingW, backingH := d.backingW, d.backingH
	if backingW <= 0 || backingH <= 0 {
		backingW = gl.Get("drawingBufferWidth").Int()
		backingH = gl.Get("drawingBufferHeight").Int()
	}
	if backingW != d.lastBackingW || backingH != d.lastBackingH {
		gl.Call("uniform2f", d.backingSize, backingW, backingH)
		d.lastBackingW = backingW
		d.lastBackingH = backingH
	}
	if scale != d.lastScale {
		gl.Call("uniform1f", d.scale, scale)
		d.lastScale = scale
	}
	batches := d.batcher.Build(scene, d.placements)
	instances := d.batcher.Instances
	if d.batcher.Effects {
		return d.renderEffects(batches, backingW, backingH)
	}
	batchIndex := 0
	for start := 0; start < len(instances); {
		end := min(start+d.maxRows, len(instances))
		chunk := instances[start:end]
		byteCount := len(chunk) * int(unsafe.Sizeof(gpubatch.Instance{}))
		bytes := unsafe.Slice((*byte)(unsafe.Pointer(&chunk[0])), byteCount)
		d.copyBytes(bytes)
		floats := d.scratchFloats
		if len(bytes) < d.scratchSize {
			floats = d.scratchFloats.Call("subarray", 0, len(bytes)/4)
		}
		d.bindTexture(0, d.instances)
		gl.Call("texImage2D", argTexture2D, 0, argRGBA32F, instanceColumns, len(chunk), 0, argRGBA, argFloatType, floats)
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
				if batch.Format == backend.FormatRGBA8 {
					unit = 2
				}
				d.bindTexture(unit, texture)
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

func (d *Driver) createEffectTarget(w, h int) effectTarget {
	gl := d.gl
	tex := d.newTexture(2, linear)
	gl.Call("texImage2D", argTexture2D, 0, argRGBA8, w, h, 0, argRGBA, argUnsignedByte, js.Null())
	d.bindTexture(2, js.Null())
	fbo := gl.Call("createFramebuffer")
	gl.Call("bindFramebuffer", framebuffer, fbo)
	gl.Call("framebufferTexture2D", framebuffer, colorAttachment0, argTexture2D, tex, 0)
	gl.Call("bindFramebuffer", framebuffer, js.Null())
	return effectTarget{tex: tex, fbo: fbo, width: w, height: h}
}

func (d *Driver) destroyEffectTarget(t *effectTarget) {
	d.unbindTexture(t.tex)
	if t.fbo.Truthy() {
		d.gl.Call("deleteFramebuffer", t.fbo)
	}
	if t.tex.Truthy() {
		d.gl.Call("deleteTexture", t.tex)
	}
	*t = effectTarget{}
}

func (d *Driver) releaseEffectTargets() {
	d.destroyEffectTarget(&d.scratchA)
	d.destroyEffectTarget(&d.scratchB)
	d.destroyEffectTarget(&d.sceneTarget)
	for i := range d.layerPool {
		d.destroyEffectTarget(&d.layerPool[i])
	}
	d.layerPool = d.layerPool[:0]
}

func (d *Driver) ensureEffectTarget(slot *effectTarget, w, h int) {
	if slot.fbo.Truthy() && slot.width == w && slot.height == h {
		return
	}
	d.destroyEffectTarget(slot)
	*slot = d.createEffectTarget(w, h)
}

func (d *Driver) acquireLayerTarget(w, h int) effectTarget {
	for len(d.layerPool) > 0 {
		last := len(d.layerPool) - 1
		t := d.layerPool[last]
		d.layerPool = d.layerPool[:last]
		if t.width == w && t.height == h {
			return t
		}
		d.destroyEffectTarget(&t)
	}
	return d.createEffectTarget(w, h)
}

func (d *Driver) uploadInstances(chunk []gpubatch.Instance) {
	if len(chunk) == 0 {
		return
	}
	byteCount := len(chunk) * int(unsafe.Sizeof(gpubatch.Instance{}))
	bytes := unsafe.Slice((*byte)(unsafe.Pointer(&chunk[0])), byteCount)
	d.copyBytes(bytes)
	floats := d.scratchFloats
	if len(bytes) < d.scratchSize {
		floats = d.scratchFloats.Call("subarray", 0, len(bytes)/4)
	}
	d.bindTexture(0, d.instances)
	d.gl.Call("texImage2D", argTexture2D, 0, argRGBA32F, instanceColumns, len(chunk), 0, argRGBA, argFloatType, floats)
}

func (d *Driver) drawEffectInstance(instIdx int, allUploaded bool) {
	if allUploaded {
		d.gl.Call("uniform1i", d.base, instIdx)
	} else {
		d.uploadInstances(d.batcher.Instances[instIdx : instIdx+1])
		d.gl.Call("uniform1i", d.base, 0)
	}
	d.gl.Call("drawArraysInstanced", triangleStrip, 0, 4, 1)
}

func (d *Driver) renderEffects(batches []gpubatch.DrawBatch, w, h int) error {
	gl := d.gl
	if w <= 0 || h <= 0 {
		return nil
	}
	d.ensureEffectTarget(&d.scratchA, w, h)
	d.ensureEffectTarget(&d.scratchB, w, h)
	d.ensureEffectTarget(&d.sceneTarget, w, h)

	instances := d.batcher.Instances
	allUploaded := len(instances) <= d.maxRows
	if allUploaded && len(instances) > 0 {
		d.uploadInstances(instances)
	}

	d.activeLayers = append(d.activeLayers[:0], d.sceneTarget)
	cur := d.sceneTarget
	d.bindTarget(cur)
	gl.Call("clear", argColorBufferBit)
	gl.Call("enable", glBlend)

	copyIdx := d.batcher.CopyIndex

	drawCopyToTarget := func(srcTex js.Value, dst effectTarget, idx int) {
		d.bindTarget(dst)
		gl.Call("disable", glBlend)
		d.bindTexture(2, srcTex)
		d.drawEffectInstance(idx, allUploaded)
	}

	drawCopyToScreen := func(srcTex js.Value, idx int) {
		gl.Call("bindFramebuffer", framebuffer, js.Null())
		gl.Call("disable", glBlend)
		d.bindTexture(2, srcTex)
		d.drawEffectInstance(idx, allUploaded)
	}

	for _, step := range d.batcher.Steps {
		switch step.Kind {
		case gpubatch.StepDraw:
			batch := batches[step.BatchIndex]
			if batch.Textured {
				texture, ok := d.pages[pageKey{batch.Format, batch.Page}]
				if !ok {
					return fmt.Errorf("webgl: missing atlas page %d", batch.Page)
				}
				unit := 1
				if batch.Format == backend.FormatRGBA8 {
					unit = 2
				}
				d.bindTexture(unit, texture)
			}
			if allUploaded {
				gl.Call("uniform1i", d.base, batch.First)
				gl.Call("drawArraysInstanced", triangleStrip, 0, 4, batch.Count)
			} else {
				end := batch.First + batch.Count
				for off := batch.First; off < end; off += d.maxRows {
					cnt := min(d.maxRows, end-off)
					d.uploadInstances(instances[off : off+cnt])
					gl.Call("uniform1i", d.base, 0)
					gl.Call("drawArraysInstanced", triangleStrip, 0, 4, cnt)
				}
			}

		case gpubatch.StepBackdropFilter:
			drawCopyToTarget(cur.tex, d.scratchA, step.CopyIndex)
			if step.HasBlur {
				d.bindTarget(d.scratchB)
				gl.Call("disable", glBlend)
				d.bindTexture(2, d.scratchA.tex)
				d.drawEffectInstance(step.InstanceIndex, allUploaded)

				d.bindTarget(cur)
				gl.Call("disable", glBlend)
				d.bindTexture(1, d.scratchA.tex)
				d.bindTexture(2, d.scratchB.tex)
				d.drawEffectInstance(step.InstanceIndex+1, allUploaded)
			} else {
				d.bindTarget(cur)
				gl.Call("disable", glBlend)
				d.bindTexture(1, d.scratchA.tex)
				d.drawEffectInstance(step.InstanceIndex, allUploaded)
			}
			gl.Call("enable", glBlend)

		case gpubatch.StepPushLayer:
			layerT := d.acquireLayerTarget(w, h)
			d.activeLayers = append(d.activeLayers, layerT)
			cur = layerT
			d.bindTarget(cur)
			gl.Call("clearColor", 0, 0, 0, 0)
			gl.Call("clear", argColorBufferBit)
			gl.Call("enable", glBlend)

		case gpubatch.StepPopLayer:
			if len(d.activeLayers) <= 1 {
				continue
			}
			src := d.activeLayers[len(d.activeLayers)-1]
			d.activeLayers = d.activeLayers[:len(d.activeLayers)-1]
			cur = d.activeLayers[len(d.activeLayers)-1]

			if step.CopyIndex >= 0 {
				drawCopyToTarget(cur.tex, d.scratchA, step.CopyIndex)
				d.bindTarget(cur)
				gl.Call("disable", glBlend)
				d.bindTexture(1, d.scratchA.tex)
				d.bindTexture(2, src.tex)
				d.drawEffectInstance(step.InstanceIndex, allUploaded)
			} else {
				d.bindTarget(cur)
			}
			d.layerPool = append(d.layerPool, src)
			gl.Call("enable", glBlend)
		}
	}

	for len(d.activeLayers) > 1 {
		last := len(d.activeLayers) - 1
		d.layerPool = append(d.layerPool, d.activeLayers[last])
		d.activeLayers = d.activeLayers[:last]
	}

	drawCopyToScreen(d.sceneTarget.tex, copyIdx)
	gl.Call("enable", glBlend)
	return nil
}

func (d *Driver) Close() error {
	if !d.gl.Truthy() {
		return nil
	}
	d.releaseEffectTargets()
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
