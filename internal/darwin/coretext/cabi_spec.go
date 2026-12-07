//go:build ignore

package coretext

import "unsafe"

//gencabi:lib /System/Library/Frameworks/CoreFoundation.framework/CoreFoundation
//gencabi:flags RTLD_NOW|RTLD_LOCAL
type cfLib interface {
	//gencabi:sym CFRetain
	retain(cf uintptr) uintptr
	//gencabi:sym CFRelease
	release(cf uintptr)
	//gencabi:sym CFURLCreateFromFileSystemRepresentation
	urlCreateFromFileSystemRepresentation(allocator uintptr, buffer *byte, bufLen int, isDirectory bool) uintptr
	//gencabi:sym CFDataCreate
	dataCreate(allocator uintptr, bytes *byte, length int) uintptr
	//gencabi:sym CFArrayGetCount
	arrayGetCount(theArray uintptr) int
	//gencabi:sym CFArrayGetValueAtIndex
	arrayGetValueAtIndex(theArray uintptr, idx int) uintptr
	//gencabi:sym CFNumberCreate
	numberCreate(allocator uintptr, theType int, valuePtr unsafe.Pointer) uintptr
	//gencabi:sym CFNumberGetValue
	numberGetValue(number uintptr, theType int, valuePtr unsafe.Pointer) bool
	//gencabi:sym CFDictionaryCreate
	dictionaryCreate(allocator uintptr, keys *uintptr, values *uintptr, numValues int, keyCallBacks, valueCallBacks uintptr) uintptr
	//gencabi:sym CFDictionaryGetValue
	dictionaryGetValue(theDict uintptr, key uintptr) uintptr
	//gencabi:addr kCFTypeDictionaryKeyCallBacks
	kCFTypeDictionaryKeyCallBacks()
	//gencabi:addr kCFTypeDictionaryValueCallBacks
	kCFTypeDictionaryValueCallBacks()
}

//gencabi:lib /System/Library/Frameworks/CoreGraphics.framework/CoreGraphics
//gencabi:flags RTLD_NOW|RTLD_LOCAL
type cgLib interface {
	//gencabi:sym CGColorSpaceCreateDeviceRGB
	colorSpaceCreateDeviceRGB() uintptr
	//gencabi:sym CGColorSpaceCreateWithName
	colorSpaceCreateWithName(name uintptr) uintptr
	//gencabi:sym CGBitmapContextCreate
	bitmapContextCreate(data unsafe.Pointer, width, height, bitsPerComponent, bytesPerRow uintptr, space uintptr, bitmapInfo uint32) uintptr
	//gencabi:sym CGContextRelease
	contextRelease(c uintptr)
	//gencabi:sym CGContextSetRGBFillColor
	contextSetRGBFillColor(c uintptr, red, green, blue, alpha float64)
	//gencabi:sym CGContextSetAllowsAntialiasing
	contextSetAllowsAntialiasing(c uintptr, allows bool)
	//gencabi:sym CGContextSetShouldAntialias
	contextSetShouldAntialias(c uintptr, should bool)
	//gencabi:sym CGContextSetAllowsFontSmoothing
	contextSetAllowsFontSmoothing(c uintptr, allows bool)
	//gencabi:sym CGContextSetShouldSmoothFonts
	contextSetShouldSmoothFonts(c uintptr, should bool)
	//gencabi:sym CGContextSetAllowsFontSubpixelPositioning
	contextSetAllowsFontSubpixelPositioning(c uintptr, allows bool)
	//gencabi:sym CGContextSetShouldSubpixelPositionFonts
	contextSetShouldSubpixelPositionFonts(c uintptr, should bool)
	//gencabi:sym CGContextSetAllowsFontSubpixelQuantization
	contextSetAllowsFontSubpixelQuantization(c uintptr, allows bool)
	//gencabi:sym CGContextSetShouldSubpixelQuantizeFonts
	contextSetShouldSubpixelQuantizeFonts(c uintptr, should bool)
	//gencabi:deref kCGColorSpaceSRGB
	//gencabi:optional
	kCGColorSpaceSRGB()
}

//gencabi:lib /System/Library/Frameworks/CoreText.framework/CoreText
//gencabi:flags RTLD_NOW|RTLD_LOCAL
type ctLib interface {
	//gencabi:sym CTFontManagerCreateFontDescriptorsFromURL
	fontManagerCreateFontDescriptorsFromURL(fileURL uintptr) uintptr
	//gencabi:sym CTFontManagerCreateFontDescriptorsFromData
	fontManagerCreateFontDescriptorsFromData(data uintptr) uintptr
	//gencabi:sym CTFontCreateWithFontDescriptor
	fontCreateWithFontDescriptor(descriptor uintptr, size float64, matrix uintptr) uintptr
	//gencabi:sym CTFontDescriptorCreateCopyWithAttributes
	fontDescriptorCreateCopyWithAttributes(original uintptr, attributes uintptr) uintptr
	//gencabi:sym CTFontCopyVariationAxes
	fontCopyVariationAxes(font uintptr) uintptr
	//gencabi:sym CTFontGetGlyphCount
	fontGetGlyphCount(font uintptr) int
	//gencabi:addr CTFontGetBoundingRectsForGlyphs
	ctFontGetBoundingRectsSym()
	//gencabi:addr CTFontDrawGlyphs
	ctFontDrawGlyphsSym()
	//gencabi:deref kCTFontVariationAttribute
	kCTFontVariationAttribute()
	//gencabi:deref kCTFontVariationAxisIdentifierKey
	kCTFontVariationAxisIdentifierKey()
}
