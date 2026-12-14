//go:build ignore

package mtl

import (
	"unsafe"

	"github.com/ebitengine/purego/objc"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
)

//genobjc:classes
const (
	clsMTLRenderPipelineDescriptor = "MTLRenderPipelineDescriptor"
	clsMTLSamplerDescriptor        = "MTLSamplerDescriptor"
	clsMTLTextureDescriptor        = "MTLTextureDescriptor"
	clsMTLRenderPassDescriptor     = "MTLRenderPassDescriptor"
	clsCAMetalLayer                = "CAMetalLayer"
	clsCATransaction               = "CATransaction"
)

//genobjc:selectors
const (
	selBegin                                                  = "begin"
	selColorAttachments                                       = "colorAttachments"
	selCommitTransaction                                      = "commit"
	selError                                                  = "error"
	selGetBytesBytesPerRowFromRegionMipmapLevel               = "getBytes:bytesPerRow:fromRegion:mipmapLevel:"
	selLayer                                                  = "layer"
	selNew                                                    = "new"
	selNewBufferWithLengthOptions                             = "newBufferWithLength:options:"
	selNewLibraryWithSourceOptionsError                       = "newLibraryWithSource:options:error:"
	selNewRenderPipelineStateWithDescriptorError              = "newRenderPipelineStateWithDescriptor:error:"
	selObjectAtIndexedSubscript                               = "objectAtIndexedSubscript:"
	selRenderPassDescriptor                                   = "renderPassDescriptor"
	selReplaceRegionMipmapLevelWithBytesBytesPerRow           = "replaceRegion:mipmapLevel:withBytes:bytesPerRow:"
	selSetBlendingEnabled                                     = "setBlendingEnabled:"
	selSetColorspace                                          = "setColorspace:"
	selSetContentsGravity                                     = "setContentsGravity:"
	selSetCornerCurve                                         = "setCornerCurve:"
	selSetDestinationAlphaBlendFactor                         = "setDestinationAlphaBlendFactor:"
	selSetDestinationRGBBlendFactor                           = "setDestinationRGBBlendFactor:"
	selSetMagFilter                                           = "setMagFilter:"
	selSetMinFilter                                           = "setMinFilter:"
	selSetSourceAlphaBlendFactor                              = "setSourceAlphaBlendFactor:"
	selSetSourceRGBBlendFactor                                = "setSourceRGBBlendFactor:"
	selTexture2DDescriptorWithPixelFormatWidthHeightMipmapped = "texture2DDescriptorWithPixelFormat:width:height:mipmapped:"
)

//genobjc:trampolines
type mtlTrampolines interface {
	msgGetBytes(objc.ID, objc.SEL, unsafe.Pointer, uintptr, Region, uintptr)
	msgReplaceRegion(objc.ID, objc.SEL, Region, uintptr, unsafe.Pointer, uintptr)
}

//genobjc:id
//genobjc:release
type Device interface {
	//genobjc:sel hasUnifiedMemory
	HasUnifiedMemory() bool
	//genobjc:sel newCommandQueue
	NewCommandQueue() CommandQueue
	//genobjc:sel newSamplerStateWithDescriptor:
	NewSamplerState(desc SamplerDescriptor) SamplerState
	//genobjc:sel newTextureWithDescriptor:
	NewTexture(desc TextureDescriptor) Texture
}

//genobjc:retain
//genobjc:release
type RenderPassDescriptor interface{}

//genobjc:no-isnil
type RenderPassColorAttachment interface {
	//genobjc:sel setTexture:
	SetTexture(texture Texture)
	//genobjc:sel setLoadAction:
	SetLoadAction(action LoadAction)
	//genobjc:sel setStoreAction:
	SetStoreAction(action StoreAction)
	//genobjc:sel setClearColor:
	SetClearColor(color ClearColor)
}

//genobjc:release
type CommandQueue interface {
	//genobjc:sel commandBuffer
	CommandBuffer() CommandBuffer
}

//genobjc:retain
//genobjc:release
type CommandBuffer interface {
	//genobjc:sel renderCommandEncoderWithDescriptor:
	RenderCommandEncoder(pass RenderPassDescriptor) RenderCommandEncoder
	//genobjc:sel blitCommandEncoder
	BlitCommandEncoder() BlitCommandEncoder
	//genobjc:sel presentDrawable:
	PresentDrawable(drawable Drawable)
	//genobjc:sel commit
	Commit()
	//genobjc:sel waitUntilScheduled
	WaitUntilScheduled()
	//genobjc:sel waitUntilCompleted
	WaitUntilCompleted()
}

type RenderCommandEncoder interface {
	//genobjc:sel setRenderPipelineState:
	SetRenderPipelineState(state RenderPipelineState)
	//genobjc:sel setFragmentSamplerState:atIndex:
	SetFragmentSamplerState(state SamplerState, index int)
	//genobjc:sel setFragmentTexture:atIndex:
	SetFragmentTexture(texture Texture, index int)
	//genobjc:sel setVertexBuffer:offset:atIndex:
	SetVertexBuffer(buffer Buffer, offset, index int)
	//genobjc:sel setFragmentBuffer:offset:atIndex:
	SetFragmentBuffer(buffer Buffer, offset, index int)
	//genobjc:sel drawPrimitives:vertexStart:vertexCount:instanceCount:baseInstance:
	DrawPrimitives(primitive PrimitiveType, start, count, instances, baseInstance int)
	//genobjc:sel endEncoding
	EndEncoding()
}

//genobjc:no-isnil
type BlitCommandEncoder interface {
	//genobjc:sel synchronizeResource:
	SynchronizeResource(texture Texture)
	//genobjc:sel endEncoding
	EndEncoding()
}

//genobjc:release
type Library interface {
	//genobjc:sel newFunctionWithName:
	NewFunction(name string) Function
}

//genobjc:release
type Function interface{}

//genobjc:no-isnil
//genobjc:release
type RenderPipelineDescriptor interface {
	//genobjc:sel setVertexFunction:
	SetVertexFunction(function Function)
	//genobjc:sel setFragmentFunction:
	SetFragmentFunction(function Function)
}

//genobjc:no-isnil
type RenderPipelineColorAttachment interface {
	//genobjc:sel setPixelFormat:
	SetPixelFormat(format PixelFormat)
}

//genobjc:release
type RenderPipelineState interface{}

//genobjc:release
type SamplerDescriptor interface{}

//genobjc:release
type SamplerState interface{}

type TextureDescriptor interface {
	//genobjc:sel setStorageMode:
	SetStorageMode(mode StorageMode)
	//genobjc:sel setUsage:
	SetUsage(usage TextureUsage)
}

//genobjc:release
type Texture interface {
	//genobjc:sel width
	Width() int
	//genobjc:sel height
	Height() int
}

//genobjc:release
type Buffer interface {
	//genobjc:sel contents
	Contents() unsafe.Pointer
}

//genobjc:id
//genobjc:ptr
//genobjc:from-ptr
//genobjc:retain
//genobjc:release
type Layer interface {
	//genobjc:sel setDevice:
	SetDevice(device Device)
	//genobjc:sel setPixelFormat:
	SetPixelFormat(format PixelFormat)
	//genobjc:sel setFramebufferOnly:
	SetFramebufferOnly(enabled bool)
	//genobjc:sel setDisplaySyncEnabled:
	SetDisplaySyncEnabled(enabled bool)
	//genobjc:sel setBounds:
	SetBounds(bounds foundation.Rect)
	//genobjc:sel setContentsScale:
	SetContentsScale(scale float64)
	//genobjc:sel setDrawableSize:
	SetDrawableSize(size foundation.Size)
	//genobjc:sel presentsWithTransaction
	PresentsWithTransaction() bool
	//genobjc:sel setPresentsWithTransaction:
	SetPresentsWithTransaction(enabled bool)
	//genobjc:sel setCornerRadius:
	SetCornerRadius(radius float64)
	//genobjc:sel setMasksToBounds:
	SetMasksToBounds(enabled bool)
	//genobjc:sel setOpaque:
	SetOpaque(opaque bool)
	//genobjc:sel isOpaque
	IsOpaque() bool
	//genobjc:sel nextDrawable
	NextDrawable() Drawable
}

//genobjc:id
type Drawable interface {
	//genobjc:sel texture
	Texture() Texture
	//genobjc:sel present
	Present()
	//genobjc:sel presentedTime
	PresentedTime() float64
}
