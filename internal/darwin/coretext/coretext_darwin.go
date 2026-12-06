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
	cfRetain                                func(cf uintptr) uintptr
	cfRelease                               func(cf uintptr)
	cfURLCreateFromFileSystemRepresentation func(allocator uintptr, buffer *byte, bufLen int, isDirectory bool) uintptr
	cfDataCreate                            func(allocator uintptr, bytes *byte, length int) uintptr
	cfArrayGetCount                         func(theArray uintptr) int
	cfArrayGetValueAtIndex                  func(theArray uintptr, idx int) uintptr
	cfNumberCreate                          func(allocator uintptr, theType int, valuePtr unsafe.Pointer) uintptr
	cfNumberGetValue                        func(number uintptr, theType int, valuePtr unsafe.Pointer) bool
	cfDictionaryCreate                      func(allocator uintptr, keys *uintptr, values *uintptr, numValues int, keyCallBacks, valueCallBacks uintptr) uintptr
	cfDictionaryGetValue                    func(theDict uintptr, key uintptr) uintptr
	kCFTypeDictionaryKeyCallBacks           uintptr
	kCFTypeDictionaryValueCallBacks         uintptr

	cgColorSpaceCreateDeviceRGB                  func() uintptr
	cgColorSpaceCreateWithName                   func(name uintptr) uintptr
	cgBitmapContextCreate                        func(data unsafe.Pointer, width, height, bitsPerComponent, bytesPerRow uintptr, space uintptr, bitmapInfo uint32) uintptr
	cgContextRelease                             func(c uintptr)
	cgContextSetRGBFillColor                     func(c uintptr, red, green, blue, alpha float64)
	cgContextSetAllowsAntialiasing               func(c uintptr, allows bool)
	cgContextSetShouldAntialias                  func(c uintptr, should bool)
	cgContextSetAllowsFontSmoothing              func(c uintptr, allows bool)
	cgContextSetShouldSmoothFonts                func(c uintptr, should bool)
	cgContextSetAllowsFontSubpixelPositioning    func(c uintptr, allows bool)
	cgContextSetShouldSubpixelPositionFonts      func(c uintptr, should bool)
	cgContextSetAllowsFontSubpixelQuantization   func(c uintptr, allows bool)
	cgContextSetShouldSubpixelQuantizeFonts      func(c uintptr, should bool)
	deviceRGBSpace                               uintptr
	srgbSpace                                    uintptr

	ctFontManagerCreateFontDescriptorsFromURL  func(fileURL uintptr) uintptr
	ctFontManagerCreateFontDescriptorsFromData func(data uintptr) uintptr
	ctFontCreateWithFontDescriptor             func(descriptor uintptr, size float64, matrix uintptr) uintptr
	ctFontDescriptorCreateCopyWithAttributes   func(original uintptr, attributes uintptr) uintptr
	ctFontCopyVariationAxes                    func(font uintptr) uintptr
	ctFontGetGlyphCount                        func(font uintptr) int
	ctFontGetBoundingRectsSym                  uintptr
	ctFontDrawGlyphsSym                        uintptr
	kCTFontVariationAttribute                  uintptr
	kCTFontVariationAxisIdentifierKey          uintptr
)

func derefSymbolPtr(handle uintptr, name string) (uintptr, error) {
	sym, err := purego.Dlsym(handle, name)
	if err != nil {
		return 0, err
	}
	if sym == 0 {
		return 0, fmt.Errorf("coretext: nil symbol address %s", name)
	}
	ptr := *(**uintptr)(unsafe.Pointer(&sym))
	val := *ptr
	if val == 0 {
		return 0, fmt.Errorf("coretext: nil symbol %s", name)
	}
	return val, nil
}

var ensureLoaded = sync.OnceValue(func() error {
	// Ensure AppKit is loaded before CoreText initializes CTFont's CFRuntime bridge;
	// otherwise CTFont binds to __NSCFType and later +[NSFont systemFontOfSize:] calls crash.
	_, _ = purego.Dlopen("/System/Library/Frameworks/AppKit.framework/AppKit", purego.RTLD_NOW|purego.RTLD_GLOBAL)

	cfHandle, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return fmt.Errorf("coretext: load CoreFoundation: %w", err)
	}
	cgHandle, err := purego.Dlopen("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics", purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return fmt.Errorf("coretext: load CoreGraphics: %w", err)
	}
	ctHandle, err := purego.Dlopen("/System/Library/Frameworks/CoreText.framework/CoreText", purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return fmt.Errorf("coretext: load CoreText: %w", err)
	}

	purego.RegisterLibFunc(&cfRetain, cfHandle, "CFRetain")
	purego.RegisterLibFunc(&cfRelease, cfHandle, "CFRelease")
	purego.RegisterLibFunc(&cfURLCreateFromFileSystemRepresentation, cfHandle, "CFURLCreateFromFileSystemRepresentation")
	purego.RegisterLibFunc(&cfDataCreate, cfHandle, "CFDataCreate")
	purego.RegisterLibFunc(&cfArrayGetCount, cfHandle, "CFArrayGetCount")
	purego.RegisterLibFunc(&cfArrayGetValueAtIndex, cfHandle, "CFArrayGetValueAtIndex")
	purego.RegisterLibFunc(&cfNumberCreate, cfHandle, "CFNumberCreate")
	purego.RegisterLibFunc(&cfNumberGetValue, cfHandle, "CFNumberGetValue")
	purego.RegisterLibFunc(&cfDictionaryCreate, cfHandle, "CFDictionaryCreate")
	purego.RegisterLibFunc(&cfDictionaryGetValue, cfHandle, "CFDictionaryGetValue")

	kCFTypeDictionaryKeyCallBacks, err = purego.Dlsym(cfHandle, "kCFTypeDictionaryKeyCallBacks")
	if err != nil {
		return fmt.Errorf("coretext: kCFTypeDictionaryKeyCallBacks: %w", err)
	}
	kCFTypeDictionaryValueCallBacks, err = purego.Dlsym(cfHandle, "kCFTypeDictionaryValueCallBacks")
	if err != nil {
		return fmt.Errorf("coretext: kCFTypeDictionaryValueCallBacks: %w", err)
	}

	purego.RegisterLibFunc(&cgColorSpaceCreateDeviceRGB, cgHandle, "CGColorSpaceCreateDeviceRGB")
	purego.RegisterLibFunc(&cgColorSpaceCreateWithName, cgHandle, "CGColorSpaceCreateWithName")
	purego.RegisterLibFunc(&cgBitmapContextCreate, cgHandle, "CGBitmapContextCreate")
	purego.RegisterLibFunc(&cgContextRelease, cgHandle, "CGContextRelease")
	purego.RegisterLibFunc(&cgContextSetRGBFillColor, cgHandle, "CGContextSetRGBFillColor")
	purego.RegisterLibFunc(&cgContextSetAllowsAntialiasing, cgHandle, "CGContextSetAllowsAntialiasing")
	purego.RegisterLibFunc(&cgContextSetShouldAntialias, cgHandle, "CGContextSetShouldAntialias")
	purego.RegisterLibFunc(&cgContextSetAllowsFontSmoothing, cgHandle, "CGContextSetAllowsFontSmoothing")
	purego.RegisterLibFunc(&cgContextSetShouldSmoothFonts, cgHandle, "CGContextSetShouldSmoothFonts")
	purego.RegisterLibFunc(&cgContextSetAllowsFontSubpixelPositioning, cgHandle, "CGContextSetAllowsFontSubpixelPositioning")
	purego.RegisterLibFunc(&cgContextSetShouldSubpixelPositionFonts, cgHandle, "CGContextSetShouldSubpixelPositionFonts")
	purego.RegisterLibFunc(&cgContextSetAllowsFontSubpixelQuantization, cgHandle, "CGContextSetAllowsFontSubpixelQuantization")
	purego.RegisterLibFunc(&cgContextSetShouldSubpixelQuantizeFonts, cgHandle, "CGContextSetShouldSubpixelQuantizeFonts")

	deviceRGBSpace = cgColorSpaceCreateDeviceRGB()
	if deviceRGBSpace == 0 {
		return errors.New("coretext: CGColorSpaceCreateDeviceRGB returned nil")
	}
	srgbName, err := derefSymbolPtr(cgHandle, "kCGColorSpaceSRGB")
	if err == nil {
		srgbSpace = cgColorSpaceCreateWithName(srgbName)
	}
	if srgbSpace == 0 {
		srgbSpace = deviceRGBSpace
	}

	purego.RegisterLibFunc(&ctFontManagerCreateFontDescriptorsFromURL, ctHandle, "CTFontManagerCreateFontDescriptorsFromURL")
	purego.RegisterLibFunc(&ctFontManagerCreateFontDescriptorsFromData, ctHandle, "CTFontManagerCreateFontDescriptorsFromData")
	purego.RegisterLibFunc(&ctFontCreateWithFontDescriptor, ctHandle, "CTFontCreateWithFontDescriptor")
	purego.RegisterLibFunc(&ctFontDescriptorCreateCopyWithAttributes, ctHandle, "CTFontDescriptorCreateCopyWithAttributes")
	purego.RegisterLibFunc(&ctFontCopyVariationAxes, ctHandle, "CTFontCopyVariationAxes")
	purego.RegisterLibFunc(&ctFontGetGlyphCount, ctHandle, "CTFontGetGlyphCount")
	ctFontGetBoundingRectsSym, err = purego.Dlsym(ctHandle, "CTFontGetBoundingRectsForGlyphs")
	if err != nil {
		return fmt.Errorf("coretext: CTFontGetBoundingRectsForGlyphs: %w", err)
	}
	ctFontDrawGlyphsSym, err = purego.Dlsym(ctHandle, "CTFontDrawGlyphs")
	if err != nil {
		return fmt.Errorf("coretext: CTFontDrawGlyphs: %w", err)
	}

	kCTFontVariationAttribute, err = derefSymbolPtr(ctHandle, "kCTFontVariationAttribute")
	if err != nil {
		return fmt.Errorf("coretext: kCTFontVariationAttribute: %w", err)
	}
	kCTFontVariationAxisIdentifierKey, err = derefSymbolPtr(ctHandle, "kCTFontVariationAxisIdentifierKey")
	if err != nil {
		return fmt.Errorf("coretext: kCTFontVariationAxisIdentifierKey: %w", err)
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
	url := cfURLCreateFromFileSystemRepresentation(0, pathPtr, len(path), false)
	if url == 0 {
		return nil, fmt.Errorf("coretext: failed to create URL for %q", path)
	}
	defer cfRelease(url)

	descriptors := ctFontManagerCreateFontDescriptorsFromURL(url)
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
	cfData := cfDataCreate(0, ptr, len(data))
	if cfData == 0 {
		return nil, errors.New("coretext: failed to create CFData")
	}
	defer cfRelease(cfData)

	descriptors := ctFontManagerCreateFontDescriptorsFromData(cfData)
	if descriptors == 0 {
		return nil, errors.New("coretext: failed to read font descriptors from data")
	}
	return newFaceFromDescriptors(descriptors, faceIndex, weight, italic, "bytes")
}

func newFaceFromDescriptors(descriptors uintptr, faceIndex int, weight float32, italic bool, source string) (*Face, error) {
	defer cfRelease(descriptors)
	count := cfArrayGetCount(descriptors)
	if faceIndex >= count {
		return nil, fmt.Errorf("coretext: face index %d out of range [0, %d) for %s", faceIndex, count, source)
	}
	desc := cfArrayGetValueAtIndex(descriptors, faceIndex)
	if desc == 0 {
		return nil, fmt.Errorf("coretext: nil font descriptor at index %d for %s", faceIndex, source)
	}
	cfRetain(desc)

	probe := ctFontCreateWithFontDescriptor(desc, 12.0, 0)
	if probe == 0 {
		cfRelease(desc)
		return nil, fmt.Errorf("coretext: failed to instantiate probe font for %s", source)
	}
	var hasWght, hasOpsz bool
	if axes := ctFontCopyVariationAxes(probe); axes != 0 {
		axisCount := cfArrayGetCount(axes)
		for i := range axisCount {
			dict := cfArrayGetValueAtIndex(axes, i)
			if dict == 0 {
				continue
			}
			idNum := cfDictionaryGetValue(dict, kCTFontVariationAxisIdentifierKey)
			if idNum == 0 {
				continue
			}
			var tag int32
			if cfNumberGetValue(idNum, kCFNumberSInt32Type, unsafe.Pointer(&tag)) {
				switch tag {
				case axisWghtTag:
					hasWght = true
				case axisOpszTag:
					hasOpsz = true
				}
			}
		}
		cfRelease(axes)
	}
	glyphCount := ctFontGetGlyphCount(probe)
	cfRelease(probe)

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
	if applyWght || applyOpsz {
		var keys [2]uintptr
		var vals [2]uintptr
		var created [4]uintptr
		n := 0
		c := 0
		addAxis := func(tag int32, value float64) bool {
			k := cfNumberCreate(0, kCFNumberSInt32Type, unsafe.Pointer(&tag))
			v := cfNumberCreate(0, kCFNumberFloat64Type, unsafe.Pointer(&value))
			runtime.KeepAlive(&tag)
			runtime.KeepAlive(&value)
			if k == 0 || v == 0 {
				if k != 0 {
					cfRelease(k)
				}
				if v != 0 {
					cfRelease(v)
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

		ok := true
		if applyWght {
			ok = addAxis(axisWghtTag, float64(f.weight))
		}
		if ok && applyOpsz {
			ok = addAxis(axisOpszTag, float64(opticalSize))
		}
		if ok && n > 0 {
			varDict := cfDictionaryCreate(0, &keys[0], &vals[0], n, kCFTypeDictionaryKeyCallBacks, kCFTypeDictionaryValueCallBacks)
			runtime.KeepAlive(&keys)
			runtime.KeepAlive(&vals)
			if varDict != 0 {
				attrKey := kCTFontVariationAttribute
				attrVal := varDict
				attrs := cfDictionaryCreate(0, &attrKey, &attrVal, 1, kCFTypeDictionaryKeyCallBacks, kCFTypeDictionaryValueCallBacks)
				runtime.KeepAlive(&attrKey)
				runtime.KeepAlive(&attrVal)
				if attrs != 0 {
					if varDesc := ctFontDescriptorCreateCopyWithAttributes(f.baseDesc, attrs); varDesc != 0 {
						desc = varDesc
						releaseDesc = true
					}
					cfRelease(attrs)
				}
				cfRelease(varDict)
			}
		}
		for i := range c {
			cfRelease(created[i])
		}
	}

	ctFont := ctFontCreateWithFontDescriptor(desc, float64(ppem), 0)
	if releaseDesc {
		cfRelease(desc)
	}
	if ctFont == 0 {
		return 0
	}

	if len(f.fonts) >= maxFontCacheEntries {
		for k, cached := range f.fonts {
			cfRelease(cached)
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
		cgContextRelease(f.monoCtx)
		f.monoCtx = 0
		f.monoPinner.Unpin()
	}
	scratch := make([]byte, newW*newH*4)
	ptr := unsafe.SliceData(scratch)
	f.monoPinner.Pin(ptr)
	ctx := cgBitmapContextCreate(unsafe.Pointer(ptr), uintptr(newW), uintptr(newH), 8, uintptr(newW*4), srgbSpace, monoBitmapInfo)
	if ctx == 0 {
		f.monoPinner.Unpin()
		f.monoScratch = nil
		f.monoW = 0
		f.monoH = 0
		return false
	}
	cgContextSetAllowsAntialiasing(ctx, true)
	cgContextSetShouldAntialias(ctx, true)
	cgContextSetAllowsFontSmoothing(ctx, true)
	cgContextSetShouldSmoothFonts(ctx, true)
	cgContextSetAllowsFontSubpixelPositioning(ctx, true)
	cgContextSetShouldSubpixelPositionFonts(ctx, true)
	cgContextSetAllowsFontSubpixelQuantization(ctx, false)
	cgContextSetShouldSubpixelQuantizeFonts(ctx, false)
	cgContextSetRGBFillColor(ctx, 0, 0, 0, 1)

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
		cgContextRelease(f.colorCtx)
		f.colorCtx = 0
		f.colorPinner.Unpin()
	}
	scratch := make([]byte, newW*newH*4)
	ptr := unsafe.SliceData(scratch)
	f.colorPinner.Pin(ptr)
	ctx := cgBitmapContextCreate(unsafe.Pointer(ptr), uintptr(newW), uintptr(newH), 8, uintptr(newW*4), srgbSpace, colorBitmapInfo)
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
			ctFontGetBoundingRectsSym,
			uintptr(unsafe.Pointer(&f.sret)),
			ctFont,
			uintptr(kCTFontOrientationDefault),
			uintptr(unsafe.Pointer(&f.gid)),
			uintptr(unsafe.Pointer(&f.rect)),
			1,
		)
	} else {
		purego.SyscallN(
			ctFontGetBoundingRectsSym,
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
			ctFontDrawGlyphsSym,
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
		ctFontDrawGlyphsSym,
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
			cfRelease(ctFont)
		}
	}
	f.fonts = nil
	f.lastFont = 0
	if f.monoCtx != 0 {
		cgContextRelease(f.monoCtx)
		f.monoCtx = 0
		f.monoPinner.Unpin()
	}
	f.monoScratch = nil
	f.monoW = 0
	f.monoH = 0
	if f.colorCtx != 0 {
		cgContextRelease(f.colorCtx)
		f.colorCtx = 0
		f.colorPinner.Unpin()
	}
	f.colorScratch = nil
	f.colorW = 0
	f.colorH = 0
	if f.baseDesc != 0 {
		cfRelease(f.baseDesc)
		f.baseDesc = 0
	}
}
