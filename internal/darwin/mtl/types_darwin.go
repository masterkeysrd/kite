//go:build darwin

package mtl

import (
	"structs"
)

type PixelFormat uintptr

const (
	PixelFormatR8Unorm    PixelFormat = 10
	PixelFormatRGBA8Unorm PixelFormat = 70
	PixelFormatBGRA8Unorm PixelFormat = 80
)

type TextureUsage uintptr

const (
	TextureUsageShaderRead   TextureUsage = 1
	TextureUsageRenderTarget TextureUsage = 4
)

type StorageMode uintptr

const (
	StorageModeShared  StorageMode = 0
	StorageModeManaged StorageMode = 1
)

type LoadAction uintptr

const (
	LoadActionDontCare LoadAction = 0
	LoadActionLoad     LoadAction = 1
	LoadActionClear    LoadAction = 2
)

type StoreAction uintptr

const (
	StoreActionStore StoreAction = 1
)

type BlendFactor uintptr

const (
	BlendFactorOne                 BlendFactor = 1
	BlendFactorOneMinusSourceAlpha BlendFactor = 5
)

type SamplerFilter uintptr

const (
	SamplerFilterLinear SamplerFilter = 1
)

type PrimitiveType uintptr

const (
	PrimitiveTypeTriangleStrip PrimitiveType = 4
)

type Origin struct {
	_ structs.HostLayout
	X uintptr
	Y uintptr
	Z uintptr
}

type Extent struct {
	_      structs.HostLayout
	Width  uintptr
	Height uintptr
	Depth  uintptr
}

type Region struct {
	_      structs.HostLayout
	Origin Origin
	Size   Extent
}

type ClearColor struct {
	_ structs.HostLayout
	R float64
	G float64
	B float64
	A float64
}
