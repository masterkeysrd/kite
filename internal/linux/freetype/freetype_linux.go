//go:build linux

package freetype

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"runtime"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

const (
	ftLoadRender      = 1 << 2
	ftLoadTargetLight = (1 & 15) << 16
	ftLoadColor       = 1 << 20

	ftFaceFlagScalable   = 1 << 0
	ftFaceFlagFixedSizes = 1 << 1
	ftFaceFlagColor      = 1 << 14

	ftPixelModeNone = 0
	ftPixelModeMono = 1
	ftPixelModeGray = 2
	ftPixelModeBGRA = 7

	ftTagWght = 0x77676874 // 'wght'
	ftTagOpsz = 0x6f70737a // 'opsz'

	maxBitmapBytes = 64 << 20
	maxVarAxes     = 64
)

// ErrUnavailable reports that libfreetype.so.6 could not be loaded.
var ErrUnavailable = errors.New("freetype: libfreetype.so.6 unavailable")

var lib struct {
	once  sync.Once
	err   error
	ftLib uintptr

	initFreeType  func(alibrary *uintptr) int32
	newFace       func(library uintptr, filepathname *byte, faceIndex int64, aface *unsafe.Pointer) int32
	newMemoryFace func(library uintptr, fileBase *byte, fileSize int64, faceIndex int64, aface *unsafe.Pointer) int32
	doneFace      func(face unsafe.Pointer) int32

	symSetCharSize        uintptr
	symSelectSize         uintptr
	symSetTransform       uintptr
	symLoadGlyph          uintptr
	symSetVarDesignCoords uintptr

	getMMVar  func(face unsafe.Pointer, amaster **ftMMVar) int32
	doneMMVar func(library uintptr, amaster *ftMMVar) int32
}

// libMu serializes FT_Library-level face creation/destruction and MM var cleanup.
var libMu sync.Mutex

// LP64 ABI struct definitions matching FreeType 2 headers (freetype.h, ftimage.h, fttypes.h, ftmm.h).

type ftVector struct {
	X int64
	Y int64
}

type ftGeneric struct {
	data      unsafe.Pointer
	finalizer unsafe.Pointer
}

type ftBBox struct {
	xMin int64
	yMin int64
	xMax int64
	yMax int64
}

type ftGlyphMetrics struct {
	width        int64
	height       int64
	horiBearingX int64
	horiBearingY int64
	horiAdvance  int64
	vertBearingX int64
	vertBearingY int64
	vertAdvance  int64
}

type ftBitmap struct {
	rows        uint32
	width       uint32
	pitch       int32
	buffer      *byte
	numGrays    uint16
	pixelMode   uint8
	paletteMode uint8
	palette     unsafe.Pointer
}

type ftBitmapSize struct {
	height int16
	width  int16
	size   int64
	xPpem  int64
	yPpem  int64
}

type ftSizeMetrics struct {
	xPpem      uint16
	yPpem      uint16
	xScale     int64
	yScale     int64
	ascender   int64
	descender  int64
	height     int64
	maxAdvance int64
}

type ftSizeRec struct {
	face     unsafe.Pointer
	generic  ftGeneric
	metrics  ftSizeMetrics
	internal unsafe.Pointer
}

type ftGlyphSlotRec struct {
	library           unsafe.Pointer
	face              unsafe.Pointer
	next              unsafe.Pointer
	glyphIndex        uint32
	generic           ftGeneric
	metrics           ftGlyphMetrics
	linearHoriAdvance int64
	linearVertAdvance int64
	advance           ftVector
	format            uint32
	bitmap            ftBitmap
	bitmapLeft        int32
	bitmapTop         int32
}

type ftFaceRec struct {
	numFaces           int64
	faceIndex          int64
	faceFlags          int64
	styleFlags         int64
	numGlyphs          int64
	familyName         unsafe.Pointer
	styleName          unsafe.Pointer
	numFixedSizes      int32
	availableSizes     *ftBitmapSize
	numCharmaps        int32
	charmaps           unsafe.Pointer
	generic            ftGeneric
	bbox               ftBBox
	unitsPerEM         uint16
	ascender           int16
	descender          int16
	height             int16
	maxAdvanceWidth    int16
	maxAdvanceHeight   int16
	underlinePosition  int16
	underlineThickness int16
	glyph              *ftGlyphSlotRec
	size               *ftSizeRec
	charmap            unsafe.Pointer
}

type ftVarAxis struct {
	name    unsafe.Pointer
	minimum int64
	def     int64
	maximum int64
	tag     uint64
	strid   uint32
}

type ftMMVar struct {
	numAxis        uint32
	numDesigns     uint32
	numNamedStyles uint32
	axis           *ftVarAxis
	namedStyle     unsafe.Pointer
}

func initLib() error {
	lib.once.Do(func() {
		var handle uintptr
		var err error
		for _, name := range []string{"libfreetype.so.6", "libfreetype.so"} {
			handle, err = purego.Dlopen(name, purego.RTLD_LAZY|purego.RTLD_LOCAL)
			if err == nil {
				break
			}
		}
		if err != nil {
			lib.err = fmt.Errorf("%w: %v", ErrUnavailable, err)
			return
		}
		bind := func(target any, sym string) {
			if lib.err != nil {
				return
			}
			addr, derr := purego.Dlsym(handle, sym)
			if derr != nil || addr == 0 {
				lib.err = fmt.Errorf("freetype: symbol %s unavailable: %w", sym, derr)
				return
			}
			purego.RegisterFunc(target, addr)
		}
		bindSym := func(target *uintptr, sym string) {
			if lib.err != nil {
				return
			}
			addr, derr := purego.Dlsym(handle, sym)
			if derr != nil || addr == 0 {
				lib.err = fmt.Errorf("freetype: symbol %s unavailable: %w", sym, derr)
				return
			}
			*target = addr
		}
		bind(&lib.initFreeType, "FT_Init_FreeType")
		bind(&lib.newFace, "FT_New_Face")
		bind(&lib.newMemoryFace, "FT_New_Memory_Face")
		bind(&lib.doneFace, "FT_Done_Face")
		bindSym(&lib.symSetCharSize, "FT_Set_Char_Size")
		bindSym(&lib.symSelectSize, "FT_Select_Size")
		bindSym(&lib.symSetTransform, "FT_Set_Transform")
		bindSym(&lib.symLoadGlyph, "FT_Load_Glyph")
		if lib.err != nil {
			return
		}

		var ftLib uintptr
		if rc := lib.initFreeType(&ftLib); rc != 0 || ftLib == 0 {
			lib.err = fmt.Errorf("freetype: FT_Init_FreeType failed (%d)", rc)
			return
		}
		lib.ftLib = ftLib

		addrGetMM, errGetMM := purego.Dlsym(handle, "FT_Get_MM_Var")
		addrDoneMM, errDoneMM := purego.Dlsym(handle, "FT_Done_MM_Var")
		addrSetVar, errSetVar := purego.Dlsym(handle, "FT_Set_Var_Design_Coordinates")
		if errGetMM == nil && addrGetMM != 0 &&
			errDoneMM == nil && addrDoneMM != 0 &&
			errSetVar == nil && addrSetVar != 0 {
			purego.RegisterFunc(&lib.getMMVar, addrGetMM)
			purego.RegisterFunc(&lib.doneMMVar, addrDoneMM)
			lib.symSetVarDesignCoords = addrSetVar
		}
	})
	return lib.err
}

// Available reports whether libfreetype.so.6 was loaded and initialized successfully.
func Available() bool {
	return initLib() == nil
}

// Bitmap holds a rasterized glyph image and its placement bearings.
type Bitmap struct {
	Width    int
	Height   int
	BearingX float32 // physical px offset from pen X to bitmap left edge
	BearingY float32 // physical px offset from baseline UP to bitmap top edge
	Pixels   []byte  // FormatR8 (Width*Height) when !IsColor; FormatRGBA8 (Width*Height*4, premultiplied RGBA, top-to-bottom) when IsColor
	IsColor  bool
}

// Face wraps a FreeType FT_Face handle and its variation and sizing state.
type Face struct {
	mu                 sync.Mutex
	ftFace             unsafe.Pointer
	memData            []byte // retained for FT_New_Memory_Face lifetime until FT_Done_Face
	weight             float32
	italic             bool
	lastPpem           float32
	lastSubpixelShift  int64
	usingFixedStrike   bool
	selectedStrikePpem float64

	varDefaults   []int64
	varCoords     []int64
	wghtIdx       int
	wghtMin       int64
	wghtMax       int64
	opszIdx       int
	opszMin       int64
	opszMax       int64
	lastOpszCoord int64
	delta         ftVector
}

// OpenFile opens a font face from disk using FT_New_Face.
func OpenFile(path string, faceIndex int, weight float32, italic bool) (*Face, error) {
	if path == "" {
		return nil, errors.New("freetype: empty font path")
	}
	if faceIndex < 0 {
		return nil, fmt.Errorf("freetype: invalid negative face index %d", faceIndex)
	}
	if err := initLib(); err != nil {
		return nil, err
	}

	cPath := cString(path)
	var ftFace unsafe.Pointer
	libMu.Lock()
	rc := lib.newFace(lib.ftLib, &cPath[0], int64(faceIndex), &ftFace)
	runtime.KeepAlive(cPath)
	libMu.Unlock()
	if rc != 0 || ftFace == nil {
		return nil, fmt.Errorf("freetype: FT_New_Face(%q, %d) failed (%d)", path, faceIndex, rc)
	}

	return newFace(ftFace, nil, weight, italic), nil
}

// OpenBytes opens a font face from an in-memory font buffer using FT_New_Memory_Face.
func OpenBytes(data []byte, faceIndex int, weight float32, italic bool) (*Face, error) {
	if len(data) == 0 {
		return nil, errors.New("freetype: empty font data")
	}
	if faceIndex < 0 {
		return nil, fmt.Errorf("freetype: invalid negative face index %d", faceIndex)
	}
	if err := initLib(); err != nil {
		return nil, err
	}

	buf := bytes.Clone(data)
	var ftFace unsafe.Pointer
	libMu.Lock()
	rc := lib.newMemoryFace(lib.ftLib, &buf[0], int64(len(buf)), int64(faceIndex), &ftFace)
	runtime.KeepAlive(buf)
	libMu.Unlock()
	if rc != 0 || ftFace == nil {
		return nil, fmt.Errorf("freetype: FT_New_Memory_Face(%d) failed (%d)", faceIndex, rc)
	}

	return newFace(ftFace, buf, weight, italic), nil
}

func newFace(ftFace unsafe.Pointer, memData []byte, weight float32, italic bool) *Face {
	f := &Face{
		ftFace:   ftFace,
		memData:  memData,
		weight:   weight,
		italic:   italic,
		lastPpem: -1,
		wghtIdx:  -1,
		opszIdx:  -1,
	}
	f.initVarAxes()
	return f
}

func (f *Face) initVarAxes() {
	if lib.getMMVar == nil || lib.doneMMVar == nil || lib.symSetVarDesignCoords == 0 {
		return
	}
	var mmVar *ftMMVar
	if rc := lib.getMMVar(f.ftFace, &mmVar); rc != 0 || mmVar == nil {
		return
	}
	defer func() {
		libMu.Lock()
		lib.doneMMVar(lib.ftLib, mmVar)
		libMu.Unlock()
	}()

	n := int(mmVar.numAxis)
	if n <= 0 || n > maxVarAxes || mmVar.axis == nil {
		return
	}
	axes := unsafe.Slice(mmVar.axis, n)
	defaults := make([]int64, n)
	coords := make([]int64, n)
	for i, ax := range axes {
		defaults[i] = ax.def
		coords[i] = ax.def
		switch ax.tag {
		case ftTagWght:
			f.wghtIdx = i
			f.wghtMin = ax.minimum
			f.wghtMax = ax.maximum
		case ftTagOpsz:
			f.opszIdx = i
			f.opszMin = ax.minimum
			f.opszMax = ax.maximum
			f.lastOpszCoord = ax.def
		}
	}
	if f.wghtIdx < 0 && f.opszIdx < 0 {
		return
	}
	f.varDefaults = defaults
	f.varCoords = coords

	if f.wghtIdx >= 0 && f.weight > 0 {
		coords[f.wghtIdx] = clampFixed(floatToFixed(f.weight), f.wghtMin, f.wghtMax)
		purego.SyscallN(lib.symSetVarDesignCoords, uintptr(f.ftFace), uintptr(uint32(n)), uintptr(unsafe.Pointer(&coords[0])))
	}
	runtime.KeepAlive(f.memData)
}

// Rasterize renders glyphID at the given physical pixel size, optical size, and horizontal subpixel offset.
func (f *Face) Rasterize(glyphID uint16, ppem, opticalSize, subpixelX float32, isColor bool) (Bitmap, bool) {
	if f == nil || !(ppem > 0 && ppem <= 32767) || !(subpixelX >= 0 && subpixelX < 1) {
		return Bitmap{}, false
	}

	f.mu.Lock()
	defer f.mu.Unlock()
	if f.ftFace == nil {
		return Bitmap{}, false
	}

	if f.opszIdx >= 0 && lib.symSetVarDesignCoords != 0 {
		wantOpsz := f.varDefaults[f.opszIdx]
		if opticalSize > 0 {
			wantOpsz = clampFixed(floatToFixed(opticalSize), f.opszMin, f.opszMax)
		}
		if wantOpsz != f.lastOpszCoord {
			f.varCoords[f.opszIdx] = wantOpsz
			rc, _, _ := purego.SyscallN(lib.symSetVarDesignCoords, uintptr(f.ftFace), uintptr(uint32(len(f.varCoords))), uintptr(unsafe.Pointer(&f.varCoords[0])))
			if int32(rc) == 0 {
				f.lastOpszCoord = wantOpsz
				f.lastPpem = -1
			}
		}
	}

	if ppem != f.lastPpem {
		charHeight := int64(math.Round(float64(ppem) * 64))
		if charHeight < 1 {
			charHeight = 1
		}
		rc, _, _ := purego.SyscallN(lib.symSetCharSize, uintptr(f.ftFace), 0, uintptr(charHeight), 72, 72)
		if int32(rc) == 0 {
			f.usingFixedStrike = false
			f.lastPpem = ppem
		} else if strikePpem, ok := f.selectBestStrike(ppem); ok {
			f.usingFixedStrike = true
			f.selectedStrikePpem = strikePpem
			f.lastPpem = ppem
		} else {
			return Bitmap{}, false
		}
	}

	// Non-scalable bitmap strikes (such as CBDT emoji fonts) are not resampled by FreeType;
	// return false when strike size mismatches ppem so Kite's progressive downscaler handles it.
	if f.usingFixedStrike && math.Abs(f.selectedStrikePpem-float64(ppem)) >= 0.5 {
		return Bitmap{}, false
	}

	shift := int64(math.Round(float64(subpixelX) * 64))
	if shift != f.lastSubpixelShift {
		f.delta = ftVector{X: shift, Y: 0}
		purego.SyscallN(lib.symSetTransform, uintptr(f.ftFace), 0, uintptr(unsafe.Pointer(&f.delta)))
		f.lastSubpixelShift = shift
	}

	loadFlags := int32(ftLoadRender | ftLoadTargetLight)
	if isColor {
		loadFlags = ftLoadRender | ftLoadColor
	}
	rc, _, _ := purego.SyscallN(lib.symLoadGlyph, uintptr(f.ftFace), uintptr(uint32(glyphID)), uintptr(loadFlags))
	if int32(rc) != 0 {
		runtime.KeepAlive(f.memData)
		return Bitmap{}, false
	}
	runtime.KeepAlive(f.memData)

	faceRec := (*ftFaceRec)(f.ftFace)
	slot := faceRec.glyph
	if slot == nil {
		return Bitmap{}, false
	}

	w := int(slot.bitmap.width)
	h := int(slot.bitmap.rows)
	if w == 0 || h == 0 {
		return Bitmap{}, true
	}

	pitch := int(slot.bitmap.pitch)
	absPitch := pitch
	if absPitch < 0 {
		absPitch = -absPitch
	}
	if slot.bitmap.buffer == nil || absPitch == 0 {
		return Bitmap{}, false
	}

	totalBytes := int64(h) * int64(absPitch)
	if totalBytes <= 0 || totalBytes > maxBitmapBytes {
		return Bitmap{}, false
	}
	src := unsafe.Slice(slot.bitmap.buffer, int(totalBytes))
	const pad = 1
	pixels, bmpIsColor, ok := convertBitmapPadded(w, h, pitch, slot.bitmap.pixelMode, src, pad)
	if !ok {
		return Bitmap{}, false
	}

	return Bitmap{
		Width:    w + 2*pad,
		Height:   h + 2*pad,
		BearingX: float32(slot.bitmapLeft - pad),
		BearingY: float32(slot.bitmapTop + pad),
		Pixels:   pixels,
		IsColor:  bmpIsColor,
	}, true
}

func (f *Face) selectBestStrike(ppem float32) (float64, bool) {
	faceRec := (*ftFaceRec)(f.ftFace)
	n := int(faceRec.numFixedSizes)
	if n <= 0 || faceRec.availableSizes == nil {
		return 0, false
	}
	strikes := unsafe.Slice(faceRec.availableSizes, n)
	chosenIdx, chosenPpem, ok := chooseBestStrikeIndex(strikes, ppem)
	if !ok {
		return 0, false
	}
	if rc, _, _ := purego.SyscallN(lib.symSelectSize, uintptr(f.ftFace), uintptr(int32(chosenIdx))); int32(rc) != 0 {
		return 0, false
	}
	return chosenPpem, true
}

func chooseBestStrikeIndex(strikes []ftBitmapSize, ppem float32) (int, float64, bool) {
	bestIdx := -1
	bestPpem := 0.0
	largestIdx := -1
	largestPpem := -1.0

	target := float64(ppem)
	for i, s := range strikes {
		sp := float64(s.yPpem) / 64.0
		if sp <= 0 {
			sp = float64(s.height)
		}
		if sp <= 0 {
			continue
		}
		if sp > largestPpem {
			largestIdx = i
			largestPpem = sp
		}
		if sp >= target && (bestIdx < 0 || sp < bestPpem) {
			bestIdx = i
			bestPpem = sp
		}
	}

	if bestIdx >= 0 {
		return bestIdx, bestPpem, true
	}
	if largestIdx >= 0 {
		return largestIdx, largestPpem, true
	}
	return -1, 0, false
}

// Close releases the underlying FreeType face and retained font memory.
func (f *Face) Close() {
	if f == nil {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.ftFace != nil {
		libMu.Lock()
		lib.doneFace(f.ftFace)
		libMu.Unlock()
		runtime.KeepAlive(f.memData)
		f.ftFace = nil
		f.memData = nil
	}
}

func convertBitmap(width, rows, pitch int, pixelMode uint8, src []byte) (pixels []byte, isColor bool, ok bool) {
	return convertBitmapPadded(width, rows, pitch, pixelMode, src, 0)
}

func convertBitmapPadded(width, rows, pitch int, pixelMode uint8, src []byte, pad int) (pixels []byte, isColor bool, ok bool) {
	if width <= 0 || rows <= 0 || pad < 0 {
		return nil, false, false
	}
	absPitch := pitch
	if absPitch < 0 {
		absPitch = -absPitch
	}
	if absPitch == 0 || len(src) < rows*absPitch {
		return nil, false, false
	}

	outW := width + 2*pad
	outH := rows + 2*pad
	rowOffset := func(y int) int {
		if pitch >= 0 {
			return y * pitch
		}
		return (rows - 1 - y) * absPitch
	}

	switch pixelMode {
	case ftPixelModeGray:
		if absPitch < width {
			return nil, false, false
		}
		dst := make([]byte, outW*outH)
		for y := 0; y < rows; y++ {
			off := rowOffset(y)
			dstOff := (y+pad)*outW + pad
			copy(dst[dstOff:dstOff+width], src[off:off+width])
		}
		return dst, false, true

	case ftPixelModeMono:
		minBytes := (width + 7) / 8
		if absPitch < minBytes {
			return nil, false, false
		}
		dst := make([]byte, outW*outH)
		for y := 0; y < rows; y++ {
			row := src[rowOffset(y) : rowOffset(y)+minBytes]
			dstRow := dst[(y+pad)*outW+pad : (y+pad)*outW+pad+width]
			for x := 0; x < width; x++ {
				if (row[x>>3]>>uint(7-(x&7)))&1 != 0 {
					dstRow[x] = 0xFF
				}
			}
		}
		return dst, false, true

	case ftPixelModeBGRA:
		minBytes := width * 4
		if absPitch < minBytes {
			return nil, false, false
		}
		dst := make([]byte, outW*outH*4)
		for y := 0; y < rows; y++ {
			row := src[rowOffset(y) : rowOffset(y)+minBytes]
			dstOff := ((y+pad)*outW + pad) * 4
			dstRow := dst[dstOff : dstOff+minBytes]
			for x := 0; x < minBytes; x += 4 {
				dstRow[x+0] = row[x+2] // R
				dstRow[x+1] = row[x+1] // G
				dstRow[x+2] = row[x+0] // B
				dstRow[x+3] = row[x+3] // A
			}
		}
		return dst, true, true

	default:
		return nil, false, false
	}
}

func floatToFixed(v float32) int64 {
	return int64(math.Round(float64(v) * 65536))
}

func clampFixed(v, lo, hi int64) int64 {
	if hi < lo {
		return v
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func cString(s string) []byte {
	b := make([]byte, len(s)+1)
	copy(b, s)
	return b
}
