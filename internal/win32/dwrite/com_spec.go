//go:build ignore

package dwrite

import "unsafe"

// iDWriteFactoryVTable matches IDWriteFactory in dwrite.h (24 slots).
//
//gencom:iid b859ee5a-d838-4b5b-a2e8-1adc7d93db48
//gencom:slots 24
type iDWriteFactory interface {
	iUnknown
	GetSystemFontCollection()        // IDWriteFactory::GetSystemFontCollection
	CreateCustomFontCollection()     // IDWriteFactory::CreateCustomFontCollection
	RegisterFontCollectionLoader()   // IDWriteFactory::RegisterFontCollectionLoader
	UnregisterFontCollectionLoader() // IDWriteFactory::UnregisterFontCollectionLoader
	CreateFontFileReference()        // IDWriteFactory::CreateFontFileReference
	CreateCustomFontFileReference()  // IDWriteFactory::CreateCustomFontFileReference
	CreateFontFace()                 // IDWriteFactory::CreateFontFace
	CreateRenderingParams()          // IDWriteFactory::CreateRenderingParams
	CreateMonitorRenderingParams()   // IDWriteFactory::CreateMonitorRenderingParams
	CreateCustomRenderingParams()    // IDWriteFactory::CreateCustomRenderingParams
	//gencom:wrap registerFontFileLoader IDWriteFactory::RegisterFontFileLoader
	RegisterFontFileLoader(loader unsafe.Pointer) error // IDWriteFactory::RegisterFontFileLoader
	UnregisterFontFileLoader()                          // IDWriteFactory::UnregisterFontFileLoader
	CreateTextFormat()                                  // IDWriteFactory::CreateTextFormat
	CreateTypography()                                  // IDWriteFactory::CreateTypography
	GetGdiInterop()                                     // IDWriteFactory::GetGdiInterop
	CreateTextLayout()                                  // IDWriteFactory::CreateTextLayout
	CreateGdiCompatibleTextLayout()                     // IDWriteFactory::CreateGdiCompatibleTextLayout
	CreateEllipsisTrimmingSign()                        // IDWriteFactory::CreateEllipsisTrimmingSign
	CreateTextAnalyzer()                                // IDWriteFactory::CreateTextAnalyzer
	CreateNumberSubstitution()                          // IDWriteFactory::CreateNumberSubstitution
	CreateGlyphRunAnalysis()                            // IDWriteFactory::CreateGlyphRunAnalysis
}

// iDWriteFactory5VTable matches IDWriteFactory5 in dwrite_3.h (48 slots).
//
//gencom:iid 958db99a-be2a-4f09-af7d-65189803d1d3
//gencom:slots 48
type iDWriteFactory5 interface {
	iDWriteFactory
	GetEudcFontCollection()           // IDWriteFactory1::GetEudcFontCollection
	CreateCustomRenderingParams1()    // IDWriteFactory1::CreateCustomRenderingParams
	GetSystemFontFallback()           // IDWriteFactory2::GetSystemFontFallback
	CreateFontFallbackBuilder()       // IDWriteFactory2::CreateFontFallbackBuilder
	TranslateColorGlyphRun()          // IDWriteFactory2::TranslateColorGlyphRun
	CreateCustomRenderingParams2()    // IDWriteFactory2::CreateCustomRenderingParams
	CreateGlyphRunAnalysis2()         // IDWriteFactory2::CreateGlyphRunAnalysis
	CreateGlyphRunAnalysis3()         // IDWriteFactory3::CreateGlyphRunAnalysis
	CreateCustomRenderingParams3()    // IDWriteFactory3::CreateCustomRenderingParams
	CreateFontFaceReferenceFromFile() // IDWriteFactory3::CreateFontFaceReference(IDWriteFontFile*,...)
	CreateFontFaceReferenceFromPath() // IDWriteFactory3::CreateFontFaceReference(WCHAR const*,...)
	GetSystemFontSet()                // IDWriteFactory3::GetSystemFontSet
	CreateFontSetBuilder()            // IDWriteFactory3::CreateFontSetBuilder
	CreateFontCollectionFromFontSet() // IDWriteFactory3::CreateFontCollectionFromFontSet
	GetSystemFontCollection3()        // IDWriteFactory3::GetSystemFontCollection
	GetFontDownloadQueue()            // IDWriteFactory3::GetFontDownloadQueue
	TranslateColorGlyphRun4()         // IDWriteFactory4::TranslateColorGlyphRun
	ComputeGlyphOrigins2()            // IDWriteFactory4::ComputeGlyphOrigins(run, baselineOrigin, origins)
	ComputeGlyphOrigins5()            // IDWriteFactory4::ComputeGlyphOrigins(run, measuringMode, baselineOrigin, transform, origins)
	CreateFontSetBuilder5()           // IDWriteFactory5::CreateFontSetBuilder
	CreateInMemoryFontFileLoader()    // IDWriteFactory5::CreateInMemoryFontFileLoader
	CreateHttpFontFileLoader()        // IDWriteFactory5::CreateHttpFontFileLoader
	AnalyzeContainerType()            // IDWriteFactory5::AnalyzeContainerType
	UnpackFontFile()                  // IDWriteFactory5::UnpackFontFile
}

// iDWriteFontFileVTable matches IDWriteFontFile in dwrite.h (6 slots).
//
//gencom:slots 6
type iDWriteFontFile interface {
	iUnknown
	GetReferenceKey() // IDWriteFontFile::GetReferenceKey
	GetLoader()       // IDWriteFontFile::GetLoader
	Analyze()         // IDWriteFontFile::Analyze
}

// iDWriteInMemoryFontFileLoaderVTable matches IDWriteInMemoryFontFileLoader in dwrite_3.h (6 slots).
//
//gencom:slots 6
type iDWriteInMemoryFontFileLoader interface {
	iUnknown
	CreateStreamFromKey()             // IDWriteFontFileLoader::CreateStreamFromKey
	CreateInMemoryFontFileReference() // IDWriteInMemoryFontFileLoader::CreateInMemoryFontFileReference
	GetFileCount()                    // IDWriteInMemoryFontFileLoader::GetFileCount
}

// iDWriteGlyphRunAnalysisVTable matches IDWriteGlyphRunAnalysis in dwrite.h (6 slots).
//
//gencom:slots 6
type iDWriteGlyphRunAnalysis interface {
	iUnknown
	GetAlphaTextureBounds() // IDWriteGlyphRunAnalysis::GetAlphaTextureBounds
	CreateAlphaTexture()    // IDWriteGlyphRunAnalysis::CreateAlphaTexture
	GetAlphaBlendParams()   // IDWriteGlyphRunAnalysis::GetAlphaBlendParams
}

// iDWriteFontFaceVTable matches IDWriteFontFace in dwrite.h (18 slots).
//
//gencom:slots 18
type iDWriteFontFace interface {
	iUnknown
	GetType()                      // IDWriteFontFace::GetType
	GetFiles()                     // IDWriteFontFace::GetFiles
	GetIndex()                     // IDWriteFontFace::GetIndex
	GetSimulations()               // IDWriteFontFace::GetSimulations
	IsSymbolFont()                 // IDWriteFontFace::IsSymbolFont
	GetMetrics()                   // IDWriteFontFace::GetMetrics
	GetGlyphCount()                // IDWriteFontFace::GetGlyphCount
	GetDesignGlyphMetrics()        // IDWriteFontFace::GetDesignGlyphMetrics
	GetGlyphIndices()              // IDWriteFontFace::GetGlyphIndices
	TryGetFontTable()              // IDWriteFontFace::TryGetFontTable
	ReleaseFontTable()             // IDWriteFontFace::ReleaseFontTable
	GetGlyphRunOutline()           // IDWriteFontFace::GetGlyphRunOutline
	GetRecommendedRenderingMode()  // IDWriteFontFace::GetRecommendedRenderingMode
	GetGdiCompatibleMetrics()      // IDWriteFontFace::GetGdiCompatibleMetrics
	GetGdiCompatibleGlyphMetrics() // IDWriteFontFace::GetGdiCompatibleGlyphMetrics
}

// iDWriteFontFace5VTable matches IDWriteFontFace5 in dwrite_3.h (58 slots).
//
//gencom:iid 98eff3a5-b667-479a-b145-e2fa5b9fdc29
//gencom:slots 58
type iDWriteFontFace5 interface {
	iDWriteFontFace
	GetMetrics1()                   // IDWriteFontFace1::GetMetrics
	GetGdiCompatibleMetrics1()      // IDWriteFontFace1::GetGdiCompatibleMetrics
	GetCaretMetrics()               // IDWriteFontFace1::GetCaretMetrics
	GetUnicodeRanges()              // IDWriteFontFace1::GetUnicodeRanges
	IsMonospacedFont()              // IDWriteFontFace1::IsMonospacedFont
	GetDesignGlyphAdvances()        // IDWriteFontFace1::GetDesignGlyphAdvances
	GetGdiCompatibleGlyphAdvances() // IDWriteFontFace1::GetGdiCompatibleGlyphAdvances
	GetKerningPairAdjustments()     // IDWriteFontFace1::GetKerningPairAdjustments
	HasKerningPairs()               // IDWriteFontFace1::HasKerningPairs
	GetRecommendedRenderingMode1()  // IDWriteFontFace1::GetRecommendedRenderingMode
	GetVerticalGlyphVariants()      // IDWriteFontFace1::GetVerticalGlyphVariants
	HasVerticalGlyphVariants()      // IDWriteFontFace1::HasVerticalGlyphVariants
	IsColorFont()                   // IDWriteFontFace2::IsColorFont
	GetColorPaletteCount()          // IDWriteFontFace2::GetColorPaletteCount
	GetPaletteEntryCount()          // IDWriteFontFace2::GetPaletteEntryCount
	GetPaletteEntries()             // IDWriteFontFace2::GetPaletteEntries
	GetRecommendedRenderingMode2()  // IDWriteFontFace2::GetRecommendedRenderingMode
	GetFontFaceReference()          // IDWriteFontFace3::GetFontFaceReference
	GetPanose()                     // IDWriteFontFace3::GetPanose
	GetWeight()                     // IDWriteFontFace3::GetWeight
	GetStretch()                    // IDWriteFontFace3::GetStretch
	GetStyle()                      // IDWriteFontFace3::GetStyle
	GetFamilyNames()                // IDWriteFontFace3::GetFamilyNames
	GetFaceNames()                  // IDWriteFontFace3::GetFaceNames
	GetInformationalStrings()       // IDWriteFontFace3::GetInformationalStrings
	HasCharacter()                  // IDWriteFontFace3::HasCharacter
	GetRecommendedRenderingMode3()  // IDWriteFontFace3::GetRecommendedRenderingMode
	IsCharacterLocal()              // IDWriteFontFace3::IsCharacterLocal
	IsGlyphLocal()                  // IDWriteFontFace3::IsGlyphLocal
	AreCharactersLocal()            // IDWriteFontFace3::AreCharactersLocal
	AreGlyphsLocal()                // IDWriteFontFace3::AreGlyphsLocal
	GetGlyphImageFormatsForGlyph()  // IDWriteFontFace4::GetGlyphImageFormats(glyph,...)
	GetGlyphImageFormats()          // IDWriteFontFace4::GetGlyphImageFormats()
	GetGlyphImageData()             // IDWriteFontFace4::GetGlyphImageData
	ReleaseGlyphImageData()         // IDWriteFontFace4::ReleaseGlyphImageData
	GetFontAxisValueCount()         // IDWriteFontFace5::GetFontAxisValueCount
	GetFontAxisValues()             // IDWriteFontFace5::GetFontAxisValues
	HasVariations()                 // IDWriteFontFace5::HasVariations
	GetFontResource()               // IDWriteFontFace5::GetFontResource
	Equals()                        // IDWriteFontFace5::Equals
}

// iDWriteFontResourceVTable matches IDWriteFontResource in dwrite_3.h (15 slots).
//
//gencom:slots 15
type iDWriteFontResource interface {
	iUnknown
	GetFontFile()      // IDWriteFontResource::GetFontFile
	GetFontFaceIndex() // IDWriteFontResource::GetFontFaceIndex
	//gencom:wrap getFontAxisCount
	GetFontAxisCount() uint32  // IDWriteFontResource::GetFontAxisCount
	GetDefaultFontAxisValues() // IDWriteFontResource::GetDefaultFontAxisValues
	GetFontAxisRanges()        // IDWriteFontResource::GetFontAxisRanges
	GetFontAxisAttributes()    // IDWriteFontResource::GetFontAxisAttributes
	GetAxisNames()             // IDWriteFontResource::GetAxisNames
	GetAxisValueNameCount()    // IDWriteFontResource::GetAxisValueNameCount
	GetAxisValueNames()        // IDWriteFontResource::GetAxisValueNames
	HasVariations()            // IDWriteFontResource::HasVariations
	CreateFontFace()           // IDWriteFontResource::CreateFontFace
	CreateFontFaceReference()  // IDWriteFontResource::CreateFontFaceReference
}
