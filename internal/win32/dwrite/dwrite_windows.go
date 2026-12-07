//go:build windows

package dwrite

import (
	"errors"
	"fmt"
	"math"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"github.com/ebitengine/purego"
)

// Bitmap holds a rasterized glyph mask and its baseline-relative bearings.
type Bitmap struct {
	Width    int
	Height   int
	BearingX float32 // physical px offset from pen X to bitmap left edge
	BearingY float32 // physical px offset from baseline UP to bitmap top edge
	Pixels   []byte  // FormatR8 (Width*Height) grayscale coverage
	IsColor  bool
}

// Face wraps a DirectWrite font face (and optional variable-font resource)
// for grayscale glyph rasterization.
type Face struct {
	mu sync.Mutex

	baseFace *iDWriteFontFace
	fontRes  *iDWriteFontResource
	varFace  *iDWriteFontFace5

	weight float32
	italic bool

	hasWeightAxis bool
	weightMin     float32
	weightMax     float32

	hasOpszAxis bool
	opszMin     float32
	opszMax     float32

	hasItalAxis bool
	italMin     float32
	italMax     float32

	varOpsz float32
	closed  bool

	// Reusable per-Face FFI scratch state (guarded by mu) to avoid per-glyph heap escapes.
	gidScratch    uint16
	zeroAdvance   float32
	zeroOffset    dwriteGlyphOffset
	runScratch    dwriteGlyphRun
	matrixScratch dwriteMatrix
	rectScratch   winRect
	analysisOut   *iDWriteGlyphRunAnalysis
	rgbScratch    []byte
}

var (
	modDWrite               = syscall.NewLazyDLL("dwrite.dll")
	procDWriteCreateFactory = modDWrite.NewProc("DWriteCreateFactory")
)

const (
	dwriteFactoryTypeShared = 0

	dwriteFontSimulationsNone = 0

	// DWRITE_RENDERING_MODE_CLEARTYPE_NATURAL_SYMMETRIC (dwrite.h)
	dwriteRenderingModeNaturalSymmetric = 5

	// DWRITE_MEASURING_MODE_NATURAL (dcommon.h)
	dwriteMeasuringModeNatural = 0

	// DWRITE_TEXTURE_CLEARTYPE_3x1 (dwrite.h)
	dwriteTextureClearType3x1 = 1

	// OpenType variation axis tags (little-endian uint32, dwrite_3.h)
	dwriteFontAxisTagWeight      uint32 = 0x74686777 // 'wght'
	dwriteFontAxisTagOpticalSize uint32 = 0x7a73706f // 'opsz'
	dwriteFontAxisTagItalic      uint32 = 0x6c617469 // 'ital'

	maxGlyphPixels = 16 << 20
)

// ABI structs matching 64-bit Windows SDK definitions (windef.h, dwrite.h, dwrite_3.h).

type winRect struct {
	left   int32
	top    int32
	right  int32
	bottom int32
}

type dwriteGlyphOffset struct {
	advanceOffset  float32
	ascenderOffset float32
}

type dwriteGlyphRun struct {
	fontFace      *iDWriteFontFace
	fontEmSize    float32
	glyphCount    uint32
	glyphIndices  *uint16
	glyphAdvances *float32
	glyphOffsets  *dwriteGlyphOffset
	isSideways    int32
	bidiLevel     uint32
}

type dwriteMatrix struct {
	m11 float32
	m12 float32
	m21 float32
	m22 float32
	dx  float32
	dy  float32
}

type dwriteFontAxisValue struct {
	axisTag uint32
	value   float32
}

type dwriteFontAxisRange struct {
	axisTag  uint32
	minValue float32
	maxValue float32
}

type createGlyphRunAnalysisArm64Func func(
	this uintptr,
	glyphRun *dwriteGlyphRun,
	pixelsPerDip float32,
	transform *dwriteMatrix,
	renderingMode uint32,
	measuringMode uint32,
	baselineOriginX float32,
	baselineOriginY float32,
	analysis **iDWriteGlyphRunAnalysis,
) uint32

var (
	factoryOnce        sync.Once
	sharedFactory      *iDWriteFactory
	sharedFactory5     *iDWriteFactory5
	sharedInMemLoader  *iDWriteInMemoryFontFileLoader
	factoryErr         error
	arm64GlyphAnalysis createGlyphRunAnalysisArm64Func
)

func getFactory() (*iDWriteFactory, *iDWriteInMemoryFontFileLoader, error) {
	factoryOnce.Do(func() {
		if err := procDWriteCreateFactory.Find(); err != nil {
			factoryErr = fmt.Errorf("dwrite: load DWriteCreateFactory: %w", err)
			return
		}
		var factory *iDWriteFactory
		r1, _, _ := syscall.SyscallN(procDWriteCreateFactory.Addr(),
			uintptr(dwriteFactoryTypeShared),
			uintptr(unsafe.Pointer(&iidIDWriteFactory)),
			uintptr(unsafe.Pointer(&factory)))
		if err := hrError("DWriteCreateFactory", hresult(uint32(r1))); err != nil {
			factoryErr = err
			return
		}
		if factory == nil {
			factoryErr = errors.New("dwrite: DWriteCreateFactory returned nil factory")
			return
		}
		sharedFactory = factory

		if runtime.GOARCH == "arm64" {
			// Go's runtime/sys_windows_arm64 asmstdcall does not populate F0..F7
			// for float32 arguments; purego routes through syscallX to load S0..S7.
			purego.RegisterFunc(&arm64GlyphAnalysis, factory.vtbl.CreateGlyphRunAnalysis)
		}

		f5, hr := queryInterface[iDWriteFactory5](unsafe.Pointer(factory), &iidIDWriteFactory5)
		if !hr.failed() && f5 != nil {
			sharedFactory5 = f5
			loader, lErr := f5.createInMemoryFontFileLoader()
			if lErr == nil && loader != nil {
				if regErr := factory.registerFontFileLoader(unsafe.Pointer(loader)); regErr == nil {
					sharedInMemLoader = loader
				} else {
					releaseCOM(&loader)
				}
			}
		}
	})
	return sharedFactory, sharedInMemLoader, factoryErr
}

func (f *iDWriteFactory) createFontFileReference(path *uint16) (*iDWriteFontFile, error) {
	var fontFile *iDWriteFontFile
	r1, _, _ := syscall.SyscallN(f.vtbl.CreateFontFileReference,
		uintptr(unsafe.Pointer(f)),
		uintptr(unsafe.Pointer(path)),
		0,
		uintptr(unsafe.Pointer(&fontFile)))
	if err := hrError("IDWriteFactory::CreateFontFileReference", hresult(uint32(r1))); err != nil {
		return nil, err
	}
	return fontFile, nil
}

func (f *iDWriteFactory) createFontFace(faceType uint32, fontFile *iDWriteFontFile, faceIndex uint32, simulations uint32) (*iDWriteFontFace, error) {
	var fontFace *iDWriteFontFace
	r1, _, _ := syscall.SyscallN(f.vtbl.CreateFontFace,
		uintptr(unsafe.Pointer(f)),
		uintptr(faceType),
		1,
		uintptr(unsafe.Pointer(&fontFile)),
		uintptr(faceIndex),
		uintptr(simulations),
		uintptr(unsafe.Pointer(&fontFace)))
	runtime.KeepAlive(fontFile)
	if err := hrError("IDWriteFactory::CreateFontFace", hresult(uint32(r1))); err != nil {
		return nil, err
	}
	return fontFace, nil
}

func (f *iDWriteFactory) createGlyphRunAnalysisInto(run *dwriteGlyphRun, pixelsPerDip float32, transform *dwriteMatrix, renderingMode, measuringMode uint32, baselineOriginX, baselineOriginY float32, out **iDWriteGlyphRunAnalysis) error {
	*out = nil
	var r1 uintptr
	if runtime.GOARCH == "arm64" {
		hr := arm64GlyphAnalysis(
			uintptr(unsafe.Pointer(f)),
			run,
			pixelsPerDip,
			transform,
			renderingMode,
			measuringMode,
			baselineOriginX,
			baselineOriginY,
			out,
		)
		r1 = uintptr(hr)
	} else {
		r1, _, _ = syscall.SyscallN(f.vtbl.CreateGlyphRunAnalysis,
			uintptr(unsafe.Pointer(f)),
			uintptr(unsafe.Pointer(run)),
			uintptr(math.Float32bits(pixelsPerDip)),
			uintptr(unsafe.Pointer(transform)),
			uintptr(renderingMode),
			uintptr(measuringMode),
			uintptr(math.Float32bits(baselineOriginX)),
			uintptr(math.Float32bits(baselineOriginY)),
			uintptr(unsafe.Pointer(out)))
		runtime.KeepAlive(run)
		runtime.KeepAlive(transform)
	}
	return hrError("IDWriteFactory::CreateGlyphRunAnalysis", hresult(uint32(r1)))
}

func (f *iDWriteFactory5) createInMemoryFontFileLoader() (*iDWriteInMemoryFontFileLoader, error) {
	var loader *iDWriteInMemoryFontFileLoader
	r1, _, _ := syscall.SyscallN(f.vtbl.CreateInMemoryFontFileLoader,
		uintptr(unsafe.Pointer(f)),
		uintptr(unsafe.Pointer(&loader)))
	if err := hrError("IDWriteFactory5::CreateInMemoryFontFileLoader", hresult(uint32(r1))); err != nil {
		return nil, err
	}
	return loader, nil
}

func (l *iDWriteInMemoryFontFileLoader) createInMemoryFontFileReference(factory *iDWriteFactory, data []byte) (*iDWriteFontFile, error) {
	var fontFile *iDWriteFontFile
	r1, _, _ := syscall.SyscallN(l.vtbl.CreateInMemoryFontFileReference,
		uintptr(unsafe.Pointer(l)),
		uintptr(unsafe.Pointer(factory)),
		uintptr(unsafe.Pointer(unsafe.SliceData(data))),
		uintptr(uint32(len(data))),
		0, // nil owner: DirectWrite copies font bytes into native memory
		uintptr(unsafe.Pointer(&fontFile)))
	runtime.KeepAlive(data)
	if err := hrError("IDWriteInMemoryFontFileLoader::CreateInMemoryFontFileReference", hresult(uint32(r1))); err != nil {
		return nil, err
	}
	return fontFile, nil
}

func (ff *iDWriteFontFile) analyze() (isSupported bool, fileType, faceType, numFaces uint32, err error) {
	var supported int32
	r1, _, _ := syscall.SyscallN(ff.vtbl.Analyze,
		uintptr(unsafe.Pointer(ff)),
		uintptr(unsafe.Pointer(&supported)),
		uintptr(unsafe.Pointer(&fileType)),
		uintptr(unsafe.Pointer(&faceType)),
		uintptr(unsafe.Pointer(&numFaces)))
	if err = hrError("IDWriteFontFile::Analyze", hresult(uint32(r1))); err != nil {
		return false, 0, 0, 0, err
	}
	return supported != 0, fileType, faceType, numFaces, nil
}

func (a *iDWriteGlyphRunAnalysis) getAlphaTextureBoundsInto(textureType uint32, rect *winRect) error {
	*rect = winRect{}
	r1, _, _ := syscall.SyscallN(a.vtbl.GetAlphaTextureBounds,
		uintptr(unsafe.Pointer(a)),
		uintptr(textureType),
		uintptr(unsafe.Pointer(rect)))
	return hrError("IDWriteGlyphRunAnalysis::GetAlphaTextureBounds", hresult(uint32(r1)))
}

func (a *iDWriteGlyphRunAnalysis) createAlphaTexture(textureType uint32, rect *winRect, buf []byte) error {
	r1, _, _ := syscall.SyscallN(a.vtbl.CreateAlphaTexture,
		uintptr(unsafe.Pointer(a)),
		uintptr(textureType),
		uintptr(unsafe.Pointer(rect)),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(uint32(len(buf))))
	runtime.KeepAlive(rect)
	runtime.KeepAlive(buf)
	return hrError("IDWriteGlyphRunAnalysis::CreateAlphaTexture", hresult(uint32(r1)))
}

func (ff5 *iDWriteFontFace5) hasVariations() bool {
	r1, _, _ := syscall.SyscallN(ff5.vtbl.HasVariations, uintptr(unsafe.Pointer(ff5)))
	return int32(r1) != 0
}

func (ff5 *iDWriteFontFace5) getFontResource() (*iDWriteFontResource, error) {
	var res *iDWriteFontResource
	r1, _, _ := syscall.SyscallN(ff5.vtbl.GetFontResource,
		uintptr(unsafe.Pointer(ff5)),
		uintptr(unsafe.Pointer(&res)))
	if err := hrError("IDWriteFontFace5::GetFontResource", hresult(uint32(r1))); err != nil {
		return nil, err
	}
	return res, nil
}

func (r *iDWriteFontResource) getFontAxisRanges(ranges []dwriteFontAxisRange) error {
	if len(ranges) == 0 {
		return nil
	}
	r1, _, _ := syscall.SyscallN(r.vtbl.GetFontAxisRanges,
		uintptr(unsafe.Pointer(r)),
		uintptr(unsafe.Pointer(&ranges[0])),
		uintptr(uint32(len(ranges))))
	runtime.KeepAlive(ranges)
	return hrError("IDWriteFontResource::GetFontAxisRanges", hresult(uint32(r1)))
}

func (r *iDWriteFontResource) createFontFace(simulations uint32, axes []dwriteFontAxisValue) (*iDWriteFontFace5, error) {
	var out *iDWriteFontFace5
	var axesPtr uintptr
	if len(axes) > 0 {
		axesPtr = uintptr(unsafe.Pointer(&axes[0]))
	}
	r1, _, _ := syscall.SyscallN(r.vtbl.CreateFontFace,
		uintptr(unsafe.Pointer(r)),
		uintptr(simulations),
		axesPtr,
		uintptr(uint32(len(axes))),
		uintptr(unsafe.Pointer(&out)))
	runtime.KeepAlive(axes)
	if err := hrError("IDWriteFontResource::CreateFontFace", hresult(uint32(r1))); err != nil {
		return nil, err
	}
	return out, nil
}

// OpenFile opens a font file on disk at faceIndex using DirectWrite.
func OpenFile(path string, faceIndex int, weight float32, italic bool) (*Face, error) {
	if path == "" {
		return nil, errors.New("dwrite: empty font file path")
	}
	if faceIndex < 0 {
		return nil, fmt.Errorf("dwrite: invalid negative face index %d", faceIndex)
	}
	factory, _, err := getFactory()
	if err != nil {
		return nil, err
	}
	utf16Path, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, fmt.Errorf("dwrite: invalid path %q: %w", path, err)
	}
	fontFile, err := factory.createFontFileReference(utf16Path)
	if err != nil {
		return nil, err
	}
	defer releaseCOM(&fontFile)
	return openFromFontFile(factory, fontFile, faceIndex, weight, italic)
}

// OpenBytes opens an in-memory font buffer at faceIndex using IDWriteFactory5.
func OpenBytes(data []byte, faceIndex int, weight float32, italic bool) (*Face, error) {
	if len(data) == 0 {
		return nil, errors.New("dwrite: empty font data")
	}
	if uint64(len(data)) > math.MaxUint32 {
		return nil, errors.New("dwrite: font data exceeds 4 GiB")
	}
	if faceIndex < 0 {
		return nil, fmt.Errorf("dwrite: invalid negative face index %d", faceIndex)
	}
	factory, loader, err := getFactory()
	if err != nil {
		return nil, err
	}
	if loader == nil {
		return nil, errors.New("dwrite: IDWriteInMemoryFontFileLoader unavailable on this Windows version")
	}
	fontFile, err := loader.createInMemoryFontFileReference(factory, data)
	if err != nil {
		return nil, err
	}
	defer releaseCOM(&fontFile)
	return openFromFontFile(factory, fontFile, faceIndex, weight, italic)
}

func openFromFontFile(factory *iDWriteFactory, fontFile *iDWriteFontFile, faceIndex int, weight float32, italic bool) (*Face, error) {
	supported, _, faceType, numFaces, err := fontFile.analyze()
	if err != nil {
		return nil, err
	}
	if !supported {
		return nil, errors.New("dwrite: unsupported font file format")
	}
	if uint32(faceIndex) >= numFaces {
		return nil, fmt.Errorf("dwrite: face index %d out of range [0, %d)", faceIndex, numFaces)
	}
	baseFace, err := factory.createFontFace(faceType, fontFile, uint32(faceIndex), dwriteFontSimulationsNone)
	if err != nil {
		return nil, err
	}

	face := &Face{
		baseFace: baseFace,
		weight:   weight,
		italic:   italic,
		varOpsz:  -1,
	}
	face.probeVariations()
	return face, nil
}

func (f *Face) probeVariations() {
	ff5, hr := queryInterface[iDWriteFontFace5](unsafe.Pointer(f.baseFace), &iidIDWriteFontFace5)
	if hr.failed() || ff5 == nil {
		return
	}
	defer releaseCOM(&ff5)

	if !ff5.hasVariations() {
		return
	}
	res, err := ff5.getFontResource()
	if err != nil || res == nil {
		return
	}

	count := res.getFontAxisCount()
	if count == 0 || count > 256 {
		releaseCOM(&res)
		return
	}
	ranges := make([]dwriteFontAxisRange, count)
	if err := res.getFontAxisRanges(ranges); err != nil {
		releaseCOM(&res)
		return
	}

	for _, r := range ranges {
		switch r.axisTag {
		case dwriteFontAxisTagWeight:
			f.hasWeightAxis = true
			f.weightMin = r.minValue
			f.weightMax = r.maxValue
		case dwriteFontAxisTagOpticalSize:
			f.hasOpszAxis = true
			f.opszMin = r.minValue
			f.opszMax = r.maxValue
		case dwriteFontAxisTagItalic:
			f.hasItalAxis = true
			f.italMin = r.minValue
			f.italMax = r.maxValue
		}
	}

	if !f.hasWeightAxis && !f.hasOpszAxis && !f.hasItalAxis {
		releaseCOM(&res)
		return
	}
	f.fontRes = res

	if (f.hasWeightAxis && f.weight > 0) || (f.hasItalAxis && f.italic) {
		f.instantiateVariableFace(0)
	}
}

func (f *Face) instantiateVariableFace(opticalSize float32) {
	if f.fontRes == nil {
		return
	}
	var axes [3]dwriteFontAxisValue
	n := 0
	if f.hasWeightAxis && f.weight > 0 {
		axes[n] = dwriteFontAxisValue{
			axisTag: dwriteFontAxisTagWeight,
			value:   clampAxis(f.weight, f.weightMin, f.weightMax),
		}
		n++
	}
	if f.hasItalAxis && f.italic {
		axes[n] = dwriteFontAxisValue{
			axisTag: dwriteFontAxisTagItalic,
			value:   clampAxis(1, f.italMin, f.italMax),
		}
		n++
	}
	if f.hasOpszAxis && opticalSize > 0 {
		clamped := clampAxis(opticalSize, f.opszMin, f.opszMax)
		axes[n] = dwriteFontAxisValue{
			axisTag: dwriteFontAxisTagOpticalSize,
			value:   clamped,
		}
		n++
		f.varOpsz = clamped
	}
	if n == 0 {
		return
	}
	vf, err := f.fontRes.createFontFace(dwriteFontSimulationsNone, axes[:n])
	if err != nil || vf == nil {
		return
	}
	releaseCOM(&f.varFace)
	f.varFace = vf
}

// Rasterize renders a single grayscale glyph at the given ppem, optical size,
// and horizontal subpixel offset [0, 1). Color glyphs return (Bitmap{}, false)
// so callers can delegate to a color glyph rasterizer.
func (f *Face) Rasterize(glyphID uint16, ppem, opticalSize, subpixelX float32, isColor bool) (Bitmap, bool) {
	if f == nil || isColor {
		return Bitmap{}, false
	}
	if !(ppem > 0 && ppem <= 32767) || math.IsNaN(float64(subpixelX)) || math.IsInf(float64(subpixelX), 0) {
		return Bitmap{}, false
	}

	factory, _, err := getFactory()
	if err != nil || factory == nil {
		return Bitmap{}, false
	}

	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed || f.baseFace == nil {
		return Bitmap{}, false
	}

	if f.hasOpszAxis && opticalSize > 0 {
		clampedOpsz := clampAxis(opticalSize, f.opszMin, f.opszMax)
		if f.varFace == nil || f.varOpsz != clampedOpsz {
			f.instantiateVariableFace(opticalSize)
		}
	}

	activeFace := f.baseFace
	if f.varFace != nil {
		activeFace = (*iDWriteFontFace)(unsafe.Pointer(f.varFace))
	}

	f.gidScratch = glyphID
	f.runScratch = dwriteGlyphRun{
		fontFace:      activeFace,
		fontEmSize:    ppem,
		glyphCount:    1,
		glyphIndices:  &f.gidScratch,
		glyphAdvances: &f.zeroAdvance,
		glyphOffsets:  &f.zeroOffset,
	}
	f.matrixScratch = dwriteMatrix{
		m11: 1,
		m22: 1,
		dx:  subpixelX,
	}

	err = factory.createGlyphRunAnalysisInto(
		&f.runScratch,
		1.0,
		&f.matrixScratch,
		dwriteRenderingModeNaturalSymmetric,
		dwriteMeasuringModeNatural,
		0,
		0,
		&f.analysisOut,
	)
	if err != nil || f.analysisOut == nil {
		releaseCOM(&f.analysisOut)
		return Bitmap{}, false
	}
	defer releaseCOM(&f.analysisOut)

	if err := f.analysisOut.getAlphaTextureBoundsInto(dwriteTextureClearType3x1, &f.rectScratch); err != nil {
		return Bitmap{}, false
	}
	rect := f.rectScratch
	if rect.right <= rect.left || rect.bottom <= rect.top {
		return Bitmap{}, true
	}

	width := int(rect.right - rect.left)
	height := int(rect.bottom - rect.top)
	if width <= 0 || height <= 0 || int64(width)*int64(height) > maxGlyphPixels {
		return Bitmap{}, false
	}

	need := width * height * 3
	if cap(f.rgbScratch) < need {
		f.rgbScratch = make([]byte, need)
	}
	rgb := f.rgbScratch[:need]
	if err := f.analysisOut.createAlphaTexture(dwriteTextureClearType3x1, &f.rectScratch, rgb); err != nil {
		return Bitmap{}, false
	}

	const pad = 1
	bearingX, bearingY := bearingsFromRect(rect)
	pixels := clearTypeRGBToR8Padded(rgb, width, height, pad)
	return Bitmap{
		Width:    width + 2*pad,
		Height:   height + 2*pad,
		BearingX: bearingX - pad,
		BearingY: bearingY + pad,
		Pixels:   pixels,
		IsColor:  false,
	}, true
}

// Close releases the underlying DirectWrite COM interfaces.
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
	releaseCOM(&f.analysisOut)
	releaseCOM(&f.varFace)
	releaseCOM(&f.fontRes)
	releaseCOM(&f.baseFace)
	f.rgbScratch = nil
}

func bearingsFromRect(rect winRect) (bearingX, bearingY float32) {
	return float32(rect.left), float32(-rect.top)
}

func clearTypeRGBToR8(rgb []byte, width, height int) []byte {
	return clearTypeRGBToR8Padded(rgb, width, height, 0)
}

func clearTypeRGBToR8Padded(rgb []byte, width, height, pad int) []byte {
	n := width * height
	if n <= 0 || pad < 0 || len(rgb) < n*3 {
		return nil
	}
	outW := width + 2*pad
	outH := height + 2*pad
	pixels := make([]byte, outW*outH)
	for y := range height {
		srcRow := rgb[y*width*3 : (y+1)*width*3]
		dstRow := pixels[(y+pad)*outW+pad : (y+pad)*outW+pad+width]
		for x := range width {
			base := x * 3
			dstRow[x] = byte((uint32(srcRow[base]) + uint32(srcRow[base+1]) + uint32(srcRow[base+2]) + 1) / 3)
		}
	}
	return pixels
}

func clampAxis(v, minVal, maxVal float32) float32 {
	if minVal > maxVal {
		return v
	}
	if v < minVal {
		return minVal
	}
	if v > maxVal {
		return maxVal
	}
	return v
}
