//go:build darwin

package coretext

import (
	"errors"
	"fmt"
	"math"
	"runtime"
	"structs"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

type Bitmap struct {
	Width    int
	Height   int
	BearingX float32 // physical px offset from pen X to bitmap left edge (same sign as internal/gfx/text.GlyphBitmap)
	BearingY float32 // physical px offset from baseline UP to bitmap top edge (painter places top at baseY - BearingY)
	Pixels   []byte  // FormatR8 (Width*Height) when !IsColor; FormatRGBA8 (Width*Height*4, premultiplied RGBA, top-to-bottom) when IsColor
	IsColor  bool
}

type cgPoint struct {
	_ structs.HostLayout
	X float64
	Y float64
}

type cgSize struct {
	_      structs.HostLayout
	Width  float64
	Height float64
}

type cgRect struct {
	_      structs.HostLayout
	Origin cgPoint
	Size   cgSize
}

const (
	kCFNumberSInt32Type  = 3
	kCFNumberFloat64Type = 6

	kCGImageAlphaPremultipliedLast  uint32 = 1
	kCGImageAlphaPremultipliedFirst uint32 = 2
	kCGImageByteOrder32Little       uint32 = 2 << 12
	kCGImageByteOrder32Big          uint32 = 4 << 12
	kCGImageByteOrder32Host         uint32 = kCGImageByteOrder32Little

	monoBitmapInfo  uint32 = kCGImageAlphaPremultipliedFirst | kCGImageByteOrder32Host
	colorBitmapInfo uint32 = kCGImageAlphaPremultipliedLast | kCGImageByteOrder32Big

	kCTFontOrientationDefault uint32 = 0

	axisWghtTag int32 = 0x77676874 // 'wght'
	axisOpszTag int32 = 0x6f70737a // 'opsz'

	maxFontCacheEntries = 32
	maxGlyphPixels      = 16 << 20
)

var (
	cf cfLib
	cg cgLib
	ct ctLib

	deviceRGBSpace uintptr
	srgbSpace      uintptr
)

var ensureLoaded = sync.OnceValue(func() error {
	// Ensure AppKit is loaded before CoreText initializes CTFont's CFRuntime bridge;
	// otherwise CTFont binds to __NSCFType and later +[NSFont systemFontOfSize:] calls crash.
	_, _ = purego.Dlopen("/System/Library/Frameworks/AppKit.framework/AppKit", purego.RTLD_NOW|purego.RTLD_GLOBAL)

	if err := cf.load(); err != nil {
		return err
	}
	if err := cg.load(); err != nil {
		return err
	}
	if err := ct.load(); err != nil {
		return err
	}

	deviceRGBSpace = cg.colorSpaceCreateDeviceRGB()
	if deviceRGBSpace == 0 {
		return errors.New("coretext: CGColorSpaceCreateDeviceRGB returned nil")
	}
	if cg.kCGColorSpaceSRGB != 0 {
		srgbSpace = cg.colorSpaceCreateWithName(cg.kCGColorSpaceSRGB)
	}
	if srgbSpace == 0 {
		srgbSpace = deviceRGBSpace
	}

	return nil
})

type fontCacheKey struct {
	ppem        float32
	opticalSize float32
}

type Face struct {
	mu         sync.Mutex
	closed     bool
	baseDesc   uintptr
	glyphCount int
	weight     float32
	italic     bool
	hasWght    bool
	hasOpsz    bool

	lastKey  fontCacheKey
	lastFont uintptr
	fonts    map[fontCacheKey]uintptr

	monoCtx     uintptr
	monoW       int
	monoH       int
	monoScratch []byte
	monoPinner  runtime.Pinner

	colorCtx     uintptr
	colorW       int
	colorH       int
	colorScratch []byte
	colorPinner  runtime.Pinner

	// Scratch FFI arguments kept on Face (under mu) to avoid per-call heap escapes.
	gid  uint16
	pos  cgPoint
	rect cgRect
	sret cgRect
}

func OpenFile(path string, faceIndex int, weight float32, italic bool) (*Face, error) {
	if err := ensureLoaded(); err != nil {
		return nil, err
	}
	if path == "" {
		return nil, errors.New("coretext: empty font path")
	}
	if faceIndex < 0 {
		return nil, fmt.Errorf("coretext: invalid face index %d", faceIndex)
	}
	var pin runtime.Pinner
	pathPtr := unsafe.StringData(path)
	pin.Pin(pathPtr)
	defer pin.Unpin()
	url := cf.urlCreateFromFileSystemRepresentation(0, pathPtr, len(path), false)
	if url == 0 {
		return nil, fmt.Errorf("coretext: failed to create URL for %q", path)
	}
	defer cf.release(url)

	descriptors := ct.fontManagerCreateFontDescriptorsFromURL(url)
	if descriptors == 0 {
		return nil, fmt.Errorf("coretext: failed to read font descriptors from %q", path)
	}
	return newFaceFromDescriptors(descriptors, faceIndex, weight, italic, path)
}

func OpenBytes(data []byte, faceIndex int, weight float32, italic bool) (*Face, error) {
	if err := ensureLoaded(); err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, errors.New("coretext: empty font data")
	}
	if faceIndex < 0 {
		return nil, fmt.Errorf("coretext: invalid face index %d", faceIndex)
	}
	var pin runtime.Pinner
	ptr := unsafe.SliceData(data)
	pin.Pin(ptr)
	defer pin.Unpin()
	cfData := cf.dataCreate(0, ptr, len(data))
	if cfData == 0 {
		return nil, errors.New("coretext: failed to create CFData")
	}
	defer cf.release(cfData)

	descriptors := ct.fontManagerCreateFontDescriptorsFromData(cfData)
	if descriptors == 0 {
		return nil, errors.New("coretext: failed to read font descriptors from data")
	}
	return newFaceFromDescriptors(descriptors, faceIndex, weight, italic, "bytes")
}

func newFaceFromDescriptors(descriptors uintptr, faceIndex int, weight float32, italic bool, source string) (*Face, error) {
	defer cf.release(descriptors)
	count := cf.arrayGetCount(descriptors)
	if faceIndex >= count {
		return nil, fmt.Errorf("coretext: face index %d out of range [0, %d) for %s", faceIndex, count, source)
	}
	desc := cf.arrayGetValueAtIndex(descriptors, faceIndex)
	if desc == 0 {
		return nil, fmt.Errorf("coretext: nil font descriptor at index %d for %s", faceIndex, source)
	}
	cf.retain(desc)

	probe := ct.fontCreateWithFontDescriptor(desc, 12.0, 0)
	if probe == 0 {
		cf.release(desc)
		return nil, fmt.Errorf("coretext: failed to instantiate probe font for %s", source)
	}
	var hasWght, hasOpsz bool
	if axes := ct.fontCopyVariationAxes(probe); axes != 0 {
		axisCount := cf.arrayGetCount(axes)
		for i := range axisCount {
			dict := cf.arrayGetValueAtIndex(axes, i)
			if dict == 0 {
				continue
			}
			idNum := cf.dictionaryGetValue(dict, ct.kCTFontVariationAxisIdentifierKey)
			if idNum == 0 {
				continue
			}
			var tag int32
			if cf.numberGetValue(idNum, kCFNumberSInt32Type, unsafe.Pointer(&tag)) {
				switch tag {
				case axisWghtTag:
					hasWght = true
				case axisOpszTag:
					hasOpsz = true
				}
			}
		}
		cf.release(axes)
	}
	glyphCount := ct.fontGetGlyphCount(probe)
	cf.release(probe)

	return &Face{
		baseDesc:   desc,
		glyphCount: glyphCount,
		weight:     weight,
		italic:     italic,
		hasWght:    hasWght,
		hasOpsz:    hasOpsz,
		fonts:      make(map[fontCacheKey]uintptr),
	}, nil
}

func (f *Face) ensureFontLocked(ppem, opticalSize float32) uintptr {
	if !f.hasOpsz || opticalSize <= 0 {
		opticalSize = 0
	}
	key := fontCacheKey{ppem: ppem, opticalSize: opticalSize}
	if f.lastFont != 0 && f.lastKey == key {
		return f.lastFont
	}
	if ctFont, ok := f.fonts[key]; ok {
		f.lastKey = key
		f.lastFont = ctFont
		return ctFont
	}

	desc := f.baseDesc
	var releaseDesc bool
	applyWght := f.hasWght && f.weight > 0
	applyOpsz := f.hasOpsz && opticalSize > 0

	configureAxes := func() {
		var keys [2]uintptr
		var vals [2]uintptr
		var created [4]uintptr
		n := 0
		c := 0
		addAxis := func(tag int32, value float64) bool {
			k := cf.numberCreate(0, kCFNumberSInt32Type, unsafe.Pointer(&tag))
			v := cf.numberCreate(0, kCFNumberFloat64Type, unsafe.Pointer(&value))
			runtime.KeepAlive(&tag)
			runtime.KeepAlive(&value)
			if k == 0 || v == 0 {
				if k != 0 {
					cf.release(k)
				}
				if v != 0 {
					cf.release(v)
				}
				return false
			}
			keys[n] = k
			vals[n] = v
			n++
			created[c] = k
			created[c+1] = v
			c += 2
			return true
		}

		applyVariations := func() {
			varDict := cf.dictionaryCreate(
				0,
				&keys[0],
				&vals[0],
				n,
				cf.kCFTypeDictionaryKeyCallBacks,
				cf.kCFTypeDictionaryValueCallBacks,
			)
			runtime.KeepAlive(&keys)
			runtime.KeepAlive(&vals)
			if varDict == 0 {
				return
			}
			attrKey := ct.kCTFontVariationAttribute
			attrVal := varDict
			attrs := cf.dictionaryCreate(
				0,
				&attrKey,
				&attrVal,
				1,
				cf.kCFTypeDictionaryKeyCallBacks,
				cf.kCFTypeDictionaryValueCallBacks,
			)
			runtime.KeepAlive(&attrKey)
			runtime.KeepAlive(&attrVal)
			if attrs != 0 {
				varDesc := ct.fontDescriptorCreateCopyWithAttributes(f.baseDesc, attrs)
				if varDesc != 0 {
					desc = varDesc
					releaseDesc = true
				}
				cf.release(attrs)
			}
			cf.release(varDict)
		}

		ok := true
		if applyWght {
			ok = addAxis(axisWghtTag, float64(f.weight))
		}
		if ok && applyOpsz {
			ok = addAxis(axisOpszTag, float64(opticalSize))
		}
		if ok && n > 0 {
			applyVariations()
		}
		for i := range c {
			cf.release(created[i])
		}
	}

	if applyWght || applyOpsz {
		configureAxes()
	}

	ctFont := ct.fontCreateWithFontDescriptor(desc, float64(ppem), 0)
	if releaseDesc {
		cf.release(desc)
	}
	if ctFont == 0 {
		return 0
	}

	if len(f.fonts) >= maxFontCacheEntries {
		for k, cached := range f.fonts {
			cf.release(cached)
			delete(f.fonts, k)
		}
	}
	f.fonts[key] = ctFont
	f.lastKey = key
	f.lastFont = ctFont
	return ctFont
}

func (f *Face) ensureMonoContextLocked(width, height int) bool {
	if f.monoCtx != 0 && width <= f.monoW && height <= f.monoH {
		return true
	}
	newW := max(width, f.monoW, 64)
	newH := max(height, f.monoH, 64)
	if f.monoCtx != 0 {
		cg.contextRelease(f.monoCtx)
		f.monoCtx = 0
		f.monoPinner.Unpin()
	}
	scratch := make([]byte, newW*newH*4)
	ptr := unsafe.SliceData(scratch)
	f.monoPinner.Pin(ptr)
	ctx := cg.bitmapContextCreate(unsafe.Pointer(ptr), uintptr(newW), uintptr(newH), 8, uintptr(newW*4), srgbSpace, monoBitmapInfo)
	if ctx == 0 {
		f.monoPinner.Unpin()
		f.monoScratch = nil
		f.monoW = 0
		f.monoH = 0
		return false
	}
	cg.contextSetAllowsAntialiasing(ctx, true)
	cg.contextSetShouldAntialias(ctx, true)
	cg.contextSetAllowsFontSmoothing(ctx, true)
	cg.contextSetShouldSmoothFonts(ctx, true)
	cg.contextSetAllowsFontSubpixelPositioning(ctx, true)
	cg.contextSetShouldSubpixelPositionFonts(ctx, true)
	cg.contextSetAllowsFontSubpixelQuantization(ctx, false)
	cg.contextSetShouldSubpixelQuantizeFonts(ctx, false)
	cg.contextSetRGBFillColor(ctx, 0, 0, 0, 1)

	f.monoCtx = ctx
	f.monoW = newW
	f.monoH = newH
	f.monoScratch = scratch
	return true
}

func (f *Face) ensureColorContextLocked(width, height int) bool {
	if f.colorCtx != 0 && width <= f.colorW && height <= f.colorH {
		return true
	}
	newW := max(width, f.colorW, 64)
	newH := max(height, f.colorH, 64)
	if f.colorCtx != 0 {
		cg.contextRelease(f.colorCtx)
		f.colorCtx = 0
		f.colorPinner.Unpin()
	}
	scratch := make([]byte, newW*newH*4)
	ptr := unsafe.SliceData(scratch)
	f.colorPinner.Pin(ptr)
	ctx := cg.bitmapContextCreate(unsafe.Pointer(ptr), uintptr(newW), uintptr(newH), 8, uintptr(newW*4), srgbSpace, colorBitmapInfo)
	if ctx == 0 {
		f.colorPinner.Unpin()
		f.colorScratch = nil
		f.colorW = 0
		f.colorH = 0
		return false
	}
	f.colorCtx = ctx
	f.colorW = newW
	f.colorH = newH
	f.colorScratch = scratch
	return true
}

func (f *Face) Rasterize(glyphID uint16, ppem, opticalSize, subpixelX float32, isColor bool) (Bitmap, bool) {
	if f == nil || !(ppem > 0 && ppem <= 32767) || math.IsNaN(float64(subpixelX)) || math.IsInf(float64(subpixelX), 0) {
		return Bitmap{}, false
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed || f.baseDesc == 0 {
		return Bitmap{}, false
	}
	if f.glyphCount > 0 && int(glyphID) >= f.glyphCount {
		return Bitmap{}, false
	}

	ctFont := f.ensureFontLocked(ppem, opticalSize)
	if ctFont == 0 {
		return Bitmap{}, false
	}

	f.gid = glyphID
	f.rect = cgRect{}
	if runtime.GOARCH == "amd64" {
		purego.SyscallN(
			ct.ctFontGetBoundingRectsSym,
			uintptr(unsafe.Pointer(&f.sret)),
			ctFont,
			uintptr(kCTFontOrientationDefault),
			uintptr(unsafe.Pointer(&f.gid)),
			uintptr(unsafe.Pointer(&f.rect)),
			1,
		)
	} else {
		purego.SyscallN(
			ct.ctFontGetBoundingRectsSym,
			ctFont,
			uintptr(kCTFontOrientationDefault),
			uintptr(unsafe.Pointer(&f.gid)),
			uintptr(unsafe.Pointer(&f.rect)),
			1,
		)
	}
	rect := f.rect
	if rect.Size.Width <= 0 || rect.Size.Height <= 0 {
		return Bitmap{}, true
	}

	left := int(math.Floor(rect.Origin.X+float64(subpixelX))) - 2
	right := int(math.Ceil(rect.Origin.X+rect.Size.Width+float64(subpixelX))) + 2
	bottom := int(math.Floor(rect.Origin.Y)) - 2
	top := int(math.Ceil(rect.Origin.Y+rect.Size.Height)) + 2
	width := right - left
	height := top - bottom
	if width <= 0 || height <= 0 || int64(width)*int64(height) > maxGlyphPixels {
		return Bitmap{}, false
	}

	if isColor {
		if !f.ensureColorContextLocked(width, height) {
			return Bitmap{}, false
		}
		yOffset := f.colorH - height
		rowBytes := width * 4
		stride := f.colorW * 4
		for row := range height {
			clear(f.colorScratch[row*stride : row*stride+rowBytes])
		}
		f.pos = cgPoint{
			X: float64(subpixelX) - float64(left),
			Y: float64(yOffset) - float64(bottom),
		}
		purego.SyscallN(
			ct.ctFontDrawGlyphsSym,
			ctFont,
			uintptr(unsafe.Pointer(&f.gid)),
			uintptr(unsafe.Pointer(&f.pos)),
			1,
			f.colorCtx,
		)

		pixels := make([]byte, width*height*4)
		for row := range height {
			copy(pixels[row*rowBytes:(row+1)*rowBytes], f.colorScratch[row*stride:row*stride+rowBytes])
		}
		return Bitmap{
			Width:    width,
			Height:   height,
			BearingX: float32(left),
			BearingY: float32(top),
			Pixels:   pixels,
			IsColor:  true,
		}, true
	}

	if !f.ensureMonoContextLocked(width, height) {
		return Bitmap{}, false
	}
	yOffset := f.monoH - height
	rowBytes := width * 4
	stride := f.monoW * 4
	for row := range height {
		dst := f.monoScratch[row*stride : row*stride+rowBytes]
		for i := range dst {
			dst[i] = 0xff
		}
	}
	f.pos = cgPoint{
		X: float64(subpixelX) - float64(left),
		Y: float64(yOffset) - float64(bottom),
	}
	purego.SyscallN(
		ct.ctFontDrawGlyphsSym,
		ctFont,
		uintptr(unsafe.Pointer(&f.gid)),
		uintptr(unsafe.Pointer(&f.pos)),
		1,
		f.monoCtx,
	)

	pixels := make([]byte, width*height)
	for row := range height {
		srcRow := f.monoScratch[row*stride : row*stride+rowBytes]
		dstRow := pixels[row*width : (row+1)*width]
		for col := range width {
			off := col * 4
			b := uint32(srcRow[off])
			g := uint32(srcRow[off+1])
			r := uint32(srcRow[off+2])
			dstRow[col] = byte(255 - (r+g+b+1)/3)
		}
	}
	return Bitmap{
		Width:    width,
		Height:   height,
		BearingX: float32(left),
		BearingY: float32(top),
		Pixels:   pixels,
		IsColor:  false,
	}, true
}

func (f *Face) Close() {
	if f == nil {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed {
		return
	}
	f.closed = true
	for _, ctFont := range f.fonts {
		if ctFont != 0 {
			cf.release(ctFont)
		}
	}
	f.fonts = nil
	f.lastFont = 0
	if f.monoCtx != 0 {
		cg.contextRelease(f.monoCtx)
		f.monoCtx = 0
		f.monoPinner.Unpin()
	}
	f.monoScratch = nil
	f.monoW = 0
	f.monoH = 0
	if f.colorCtx != 0 {
		cg.contextRelease(f.colorCtx)
		f.colorCtx = 0
		f.colorPinner.Unpin()
	}
	f.colorScratch = nil
	f.colorW = 0
	f.colorH = 0
	if f.baseDesc != 0 {
		cf.release(f.baseDesc)
		f.baseDesc = 0
	}
}
