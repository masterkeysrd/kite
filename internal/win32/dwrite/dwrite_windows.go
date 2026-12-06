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

type guid struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

var (
	// {b859ee5a-d838-4b5b-a2e8-1adc7d93db48}
	iidIDWriteFactory = guid{0xb859ee5a, 0xd838, 0x4b5b, [8]byte{0xa2, 0xe8, 0x1a, 0xdc, 0x7d, 0x93, 0xdb, 0x48}}
	// {958db99a-be2a-4f09-af7d-65189803d1d3}
	iidIDWriteFactory5 = guid{0x958db99a, 0xbe2a, 0x4f09, [8]byte{0xaf, 0x7d, 0x65, 0x18, 0x98, 0x03, 0xd1, 0xd3}}
	// {98eff3a5-b667-479a-b145-e2fa5b9fdc29}
	iidIDWriteFontFace5 = guid{0x98eff3a5, 0xb667, 0x479a, [8]byte{0xb1, 0x45, 0xe2, 0xfa, 0x5b, 0x9f, 0xdc, 0x29}}
)

type hresult uint32

func (hr hresult) failed() bool {
	return int32(hr) < 0
}

func hrError(op string, hr hresult) error {
	if !hr.failed() {
		return nil
	}
	return fmt.Errorf("dwrite: %s failed: HRESULT 0x%08x", op, uint32(hr))
}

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

// COM interfaces and verified vtable layouts (dwrite.h, dwrite_1.h, dwrite_2.h, dwrite_3.h).

type iUnknown struct {
	vtbl *iUnknownVTable
}

type iUnknownVTable struct {
	QueryInterface uintptr // 0: IUnknown::QueryInterface
	AddRef         uintptr // 1: IUnknown::AddRef
	Release        uintptr // 2: IUnknown::Release
}

func releaseCOM[T any](p **T) {
	if p == nil || *p == nil {
		return
	}
	unk := (*iUnknown)(unsafe.Pointer(*p))
	*p = nil
	syscall.SyscallN(unk.vtbl.Release, uintptr(unsafe.Pointer(unk)))
}

func queryInterface[T any](obj unsafe.Pointer, iid *guid) (*T, hresult) {
	if obj == nil {
		return nil, 0x80004003 // E_POINTER
	}
	unk := (*iUnknown)(obj)
	var out *T
	r1, _, _ := syscall.SyscallN(unk.vtbl.QueryInterface,
		uintptr(obj),
		uintptr(unsafe.Pointer(iid)),
		uintptr(unsafe.Pointer(&out)))
	hr := hresult(uint32(r1))
	if hr.failed() {
		return nil, hr
	}
	return out, hr
}

type iDWriteFactory struct {
	vtbl *iDWriteFactoryVTable
}

// iDWriteFactoryVTable matches IDWriteFactory in dwrite.h (24 slots).
type iDWriteFactoryVTable struct {
	iUnknownVTable
	GetSystemFontCollection        uintptr // 3: IDWriteFactory::GetSystemFontCollection
	CreateCustomFontCollection     uintptr // 4: IDWriteFactory::CreateCustomFontCollection
	RegisterFontCollectionLoader   uintptr // 5: IDWriteFactory::RegisterFontCollectionLoader
	UnregisterFontCollectionLoader uintptr // 6: IDWriteFactory::UnregisterFontCollectionLoader
	CreateFontFileReference        uintptr // 7: IDWriteFactory::CreateFontFileReference
	CreateCustomFontFileReference  uintptr // 8: IDWriteFactory::CreateCustomFontFileReference
	CreateFontFace                 uintptr // 9: IDWriteFactory::CreateFontFace
	CreateRenderingParams          uintptr // 10: IDWriteFactory::CreateRenderingParams
	CreateMonitorRenderingParams   uintptr // 11: IDWriteFactory::CreateMonitorRenderingParams
	CreateCustomRenderingParams    uintptr // 12: IDWriteFactory::CreateCustomRenderingParams
	RegisterFontFileLoader         uintptr // 13: IDWriteFactory::RegisterFontFileLoader
	UnregisterFontFileLoader       uintptr // 14: IDWriteFactory::UnregisterFontFileLoader
	CreateTextFormat               uintptr // 15: IDWriteFactory::CreateTextFormat
	CreateTypography               uintptr // 16: IDWriteFactory::CreateTypography
	GetGdiInterop                  uintptr // 17: IDWriteFactory::GetGdiInterop
	CreateTextLayout               uintptr // 18: IDWriteFactory::CreateTextLayout
	CreateGdiCompatibleTextLayout  uintptr // 19: IDWriteFactory::CreateGdiCompatibleTextLayout
	CreateEllipsisTrimmingSign     uintptr // 20: IDWriteFactory::CreateEllipsisTrimmingSign
	CreateTextAnalyzer             uintptr // 21: IDWriteFactory::CreateTextAnalyzer
	CreateNumberSubstitution       uintptr // 22: IDWriteFactory::CreateNumberSubstitution
	CreateGlyphRunAnalysis         uintptr // 23: IDWriteFactory::CreateGlyphRunAnalysis
}

type iDWriteFactory5 struct {
	vtbl *iDWriteFactory5VTable
}

// iDWriteFactory5VTable matches IDWriteFactory5 in dwrite_3.h (48 slots).
type iDWriteFactory5VTable struct {
	iDWriteFactoryVTable
	// IDWriteFactory1 (dwrite_1.h)
	GetEudcFontCollection        uintptr // 24: IDWriteFactory1::GetEudcFontCollection
	CreateCustomRenderingParams1 uintptr // 25: IDWriteFactory1::CreateCustomRenderingParams
	// IDWriteFactory2 (dwrite_2.h)
	GetSystemFontFallback        uintptr // 26: IDWriteFactory2::GetSystemFontFallback
	CreateFontFallbackBuilder    uintptr // 27: IDWriteFactory2::CreateFontFallbackBuilder
	TranslateColorGlyphRun       uintptr // 28: IDWriteFactory2::TranslateColorGlyphRun
	CreateCustomRenderingParams2 uintptr // 29: IDWriteFactory2::CreateCustomRenderingParams
	CreateGlyphRunAnalysis2      uintptr // 30: IDWriteFactory2::CreateGlyphRunAnalysis
	// IDWriteFactory3 (dwrite_3.h)
	CreateGlyphRunAnalysis3        uintptr // 31: IDWriteFactory3::CreateGlyphRunAnalysis
	CreateCustomRenderingParams3   uintptr // 32: IDWriteFactory3::CreateCustomRenderingParams
	CreateFontFaceReferenceFromFile uintptr // 33: IDWriteFactory3::CreateFontFaceReference(IDWriteFontFile*,...)
	CreateFontFaceReferenceFromPath uintptr // 34: IDWriteFactory3::CreateFontFaceReference(WCHAR const*,...)
	GetSystemFontSet               uintptr // 35: IDWriteFactory3::GetSystemFontSet
	CreateFontSetBuilder           uintptr // 36: IDWriteFactory3::CreateFontSetBuilder
	CreateFontCollectionFromFontSet uintptr // 37: IDWriteFactory3::CreateFontCollectionFromFontSet
	GetSystemFontCollection3       uintptr // 38: IDWriteFactory3::GetSystemFontCollection
	GetFontDownloadQueue           uintptr // 39: IDWriteFactory3::GetFontDownloadQueue
	// IDWriteFactory4 (dwrite_3.h)
	TranslateColorGlyphRun4 uintptr // 40: IDWriteFactory4::TranslateColorGlyphRun
	ComputeGlyphOrigins2    uintptr // 41: IDWriteFactory4::ComputeGlyphOrigins(run, baselineOrigin, origins)
	ComputeGlyphOrigins5    uintptr // 42: IDWriteFactory4::ComputeGlyphOrigins(run, measuringMode, baselineOrigin, transform, origins)
	// IDWriteFactory5 (dwrite_3.h)
	CreateFontSetBuilder5         uintptr // 43: IDWriteFactory5::CreateFontSetBuilder
	CreateInMemoryFontFileLoader  uintptr // 44: IDWriteFactory5::CreateInMemoryFontFileLoader
	CreateHttpFontFileLoader      uintptr // 45: IDWriteFactory5::CreateHttpFontFileLoader
	AnalyzeContainerType          uintptr // 46: IDWriteFactory5::AnalyzeContainerType
	UnpackFontFile                uintptr // 47: IDWriteFactory5::UnpackFontFile
}

type iDWriteFontFile struct {
	vtbl *iDWriteFontFileVTable
}

// iDWriteFontFileVTable matches IDWriteFontFile in dwrite.h (6 slots).
type iDWriteFontFileVTable struct {
	iUnknownVTable
	GetReferenceKey uintptr // 3: IDWriteFontFile::GetReferenceKey
	GetLoader       uintptr // 4: IDWriteFontFile::GetLoader
	Analyze         uintptr // 5: IDWriteFontFile::Analyze
}

type iDWriteInMemoryFontFileLoader struct {
	vtbl *iDWriteInMemoryFontFileLoaderVTable
}

// iDWriteInMemoryFontFileLoaderVTable matches IDWriteInMemoryFontFileLoader in dwrite_3.h (6 slots).
type iDWriteInMemoryFontFileLoaderVTable struct {
	iUnknownVTable
	CreateStreamFromKey            uintptr // 3: IDWriteFontFileLoader::CreateStreamFromKey
	CreateInMemoryFontFileReference uintptr // 4: IDWriteInMemoryFontFileLoader::CreateInMemoryFontFileReference
	GetFileCount                   uintptr // 5: IDWriteInMemoryFontFileLoader::GetFileCount
}

type iDWriteGlyphRunAnalysis struct {
	vtbl *iDWriteGlyphRunAnalysisVTable
}

// iDWriteGlyphRunAnalysisVTable matches IDWriteGlyphRunAnalysis in dwrite.h (6 slots).
type iDWriteGlyphRunAnalysisVTable struct {
	iUnknownVTable
	GetAlphaTextureBounds uintptr // 3: IDWriteGlyphRunAnalysis::GetAlphaTextureBounds
	CreateAlphaTexture    uintptr // 4: IDWriteGlyphRunAnalysis::CreateAlphaTexture
	GetAlphaBlendParams   uintptr // 5: IDWriteGlyphRunAnalysis::GetAlphaBlendParams
}

type iDWriteFontFace struct {
	vtbl *iDWriteFontFaceVTable
}

// iDWriteFontFaceVTable matches IDWriteFontFace in dwrite.h (18 slots).
type iDWriteFontFaceVTable struct {
	iUnknownVTable
	GetType                      uintptr // 3: IDWriteFontFace::GetType
	GetFiles                     uintptr // 4: IDWriteFontFace::GetFiles
	GetIndex                     uintptr // 5: IDWriteFontFace::GetIndex
	GetSimulations               uintptr // 6: IDWriteFontFace::GetSimulations
	IsSymbolFont                 uintptr // 7: IDWriteFontFace::IsSymbolFont
	GetMetrics                   uintptr // 8: IDWriteFontFace::GetMetrics
	GetGlyphCount                uintptr // 9: IDWriteFontFace::GetGlyphCount
	GetDesignGlyphMetrics        uintptr // 10: IDWriteFontFace::GetDesignGlyphMetrics
	GetGlyphIndices              uintptr // 11: IDWriteFontFace::GetGlyphIndices
	TryGetFontTable              uintptr // 12: IDWriteFontFace::TryGetFontTable
	ReleaseFontTable             uintptr // 13: IDWriteFontFace::ReleaseFontTable
	GetGlyphRunOutline           uintptr // 14: IDWriteFontFace::GetGlyphRunOutline
	GetRecommendedRenderingMode  uintptr // 15: IDWriteFontFace::GetRecommendedRenderingMode
	GetGdiCompatibleMetrics      uintptr // 16: IDWriteFontFace::GetGdiCompatibleMetrics
	GetGdiCompatibleGlyphMetrics uintptr // 17: IDWriteFontFace::GetGdiCompatibleGlyphMetrics
}

type iDWriteFontFace5 struct {
	vtbl *iDWriteFontFace5VTable
}

// iDWriteFontFace5VTable matches IDWriteFontFace5 in dwrite_3.h (58 slots).
type iDWriteFontFace5VTable struct {
	iDWriteFontFaceVTable
	// IDWriteFontFace1 (dwrite_1.h)
	GetMetrics1                  uintptr // 18: IDWriteFontFace1::GetMetrics
	GetGdiCompatibleMetrics1     uintptr // 19: IDWriteFontFace1::GetGdiCompatibleMetrics
	GetCaretMetrics              uintptr // 20: IDWriteFontFace1::GetCaretMetrics
	GetUnicodeRanges             uintptr // 21: IDWriteFontFace1::GetUnicodeRanges
	IsMonospacedFont             uintptr // 22: IDWriteFontFace1::IsMonospacedFont
	GetDesignGlyphAdvances       uintptr // 23: IDWriteFontFace1::GetDesignGlyphAdvances
	GetGdiCompatibleGlyphAdvances uintptr // 24: IDWriteFontFace1::GetGdiCompatibleGlyphAdvances
	GetKerningPairAdjustments    uintptr // 25: IDWriteFontFace1::GetKerningPairAdjustments
	HasKerningPairs              uintptr // 26: IDWriteFontFace1::HasKerningPairs
	GetRecommendedRenderingMode1 uintptr // 27: IDWriteFontFace1::GetRecommendedRenderingMode
	GetVerticalGlyphVariants     uintptr // 28: IDWriteFontFace1::GetVerticalGlyphVariants
	HasVerticalGlyphVariants     uintptr // 29: IDWriteFontFace1::HasVerticalGlyphVariants
	// IDWriteFontFace2 (dwrite_2.h)
	IsColorFont                  uintptr // 30: IDWriteFontFace2::IsColorFont
	GetColorPaletteCount         uintptr // 31: IDWriteFontFace2::GetColorPaletteCount
	GetPaletteEntryCount         uintptr // 32: IDWriteFontFace2::GetPaletteEntryCount
	GetPaletteEntries            uintptr // 33: IDWriteFontFace2::GetPaletteEntries
	GetRecommendedRenderingMode2 uintptr // 34: IDWriteFontFace2::GetRecommendedRenderingMode
	// IDWriteFontFace3 (dwrite_3.h)
	GetFontFaceReference         uintptr // 35: IDWriteFontFace3::GetFontFaceReference
	GetPanose                    uintptr // 36: IDWriteFontFace3::GetPanose
	GetWeight                    uintptr // 37: IDWriteFontFace3::GetWeight
	GetStretch                   uintptr // 38: IDWriteFontFace3::GetStretch
	GetStyle                     uintptr // 39: IDWriteFontFace3::GetStyle
	GetFamilyNames               uintptr // 40: IDWriteFontFace3::GetFamilyNames
	GetFaceNames                 uintptr // 41: IDWriteFontFace3::GetFaceNames
	GetInformationalStrings      uintptr // 42: IDWriteFontFace3::GetInformationalStrings
	HasCharacter                 uintptr // 43: IDWriteFontFace3::HasCharacter
	GetRecommendedRenderingMode3 uintptr // 44: IDWriteFontFace3::GetRecommendedRenderingMode
	IsCharacterLocal             uintptr // 45: IDWriteFontFace3::IsCharacterLocal
	IsGlyphLocal                 uintptr // 46: IDWriteFontFace3::IsGlyphLocal
	AreCharactersLocal           uintptr // 47: IDWriteFontFace3::AreCharactersLocal
	AreGlyphsLocal               uintptr // 48: IDWriteFontFace3::AreGlyphsLocal
	// IDWriteFontFace4 (dwrite_3.h)
	GetGlyphImageFormatsForGlyph uintptr // 49: IDWriteFontFace4::GetGlyphImageFormats(glyph,...)
	GetGlyphImageFormats         uintptr // 50: IDWriteFontFace4::GetGlyphImageFormats()
	GetGlyphImageData            uintptr // 51: IDWriteFontFace4::GetGlyphImageData
	ReleaseGlyphImageData        uintptr // 52: IDWriteFontFace4::ReleaseGlyphImageData
	// IDWriteFontFace5 (dwrite_3.h)
	GetFontAxisValueCount        uintptr // 53: IDWriteFontFace5::GetFontAxisValueCount
	GetFontAxisValues            uintptr // 54: IDWriteFontFace5::GetFontAxisValues
	HasVariations                uintptr // 55: IDWriteFontFace5::HasVariations
	GetFontResource              uintptr // 56: IDWriteFontFace5::GetFontResource
	Equals                       uintptr // 57: IDWriteFontFace5::Equals
}

type iDWriteFontResource struct {
	vtbl *iDWriteFontResourceVTable
}

// iDWriteFontResourceVTable matches IDWriteFontResource in dwrite_3.h (15 slots).
type iDWriteFontResourceVTable struct {
	iUnknownVTable
	GetFontFile               uintptr // 3: IDWriteFontResource::GetFontFile
	GetFontFaceIndex          uintptr // 4: IDWriteFontResource::GetFontFaceIndex
	GetFontAxisCount          uintptr // 5: IDWriteFontResource::GetFontAxisCount
	GetDefaultFontAxisValues  uintptr // 6: IDWriteFontResource::GetDefaultFontAxisValues
	GetFontAxisRanges         uintptr // 7: IDWriteFontResource::GetFontAxisRanges
	GetFontAxisAttributes     uintptr // 8: IDWriteFontResource::GetFontAxisAttributes
	GetAxisNames              uintptr // 9: IDWriteFontResource::GetAxisNames
	GetAxisValueNameCount     uintptr // 10: IDWriteFontResource::GetAxisValueNameCount
	GetAxisValueNames         uintptr // 11: IDWriteFontResource::GetAxisValueNames
	HasVariations             uintptr // 12: IDWriteFontResource::HasVariations
	CreateFontFace            uintptr // 13: IDWriteFontResource::CreateFontFace
	CreateFontFaceReference   uintptr // 14: IDWriteFontResource::CreateFontFaceReference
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

func (f *iDWriteFactory) registerFontFileLoader(loader unsafe.Pointer) error {
	r1, _, _ := syscall.SyscallN(f.vtbl.RegisterFontFileLoader,
		uintptr(unsafe.Pointer(f)),
		uintptr(loader))
	return hrError("IDWriteFactory::RegisterFontFileLoader", hresult(uint32(r1)))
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

func (r *iDWriteFontResource) getFontAxisCount() uint32 {
	r1, _, _ := syscall.SyscallN(r.vtbl.GetFontAxisCount, uintptr(unsafe.Pointer(r)))
	return uint32(r1)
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
