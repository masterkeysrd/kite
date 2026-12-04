//go:build darwin

package mtl

import (
	"sync"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
)

var (
	clsMTLRenderPipelineDescriptor objc.ID
	clsMTLSamplerDescriptor        objc.ID
	clsMTLTextureDescriptor        objc.ID
	clsMTLRenderPassDescriptor     objc.ID
	clsCAMetalLayer                objc.ID
	createDevice                   func() objc.ID
)

var loadFrameworks = sync.OnceValue(func() error {
	handle, err := purego.Dlopen("/System/Library/Frameworks/Metal.framework/Metal", purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return err
	}
	_, err = purego.Dlopen("/System/Library/Frameworks/QuartzCore.framework/QuartzCore", purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return err
	}
	clsMTLRenderPipelineDescriptor = class("MTLRenderPipelineDescriptor")
	clsMTLSamplerDescriptor = class("MTLSamplerDescriptor")
	clsMTLTextureDescriptor = class("MTLTextureDescriptor")
	clsMTLRenderPassDescriptor = class("MTLRenderPassDescriptor")
	clsCAMetalLayer = class("CAMetalLayer")
	purego.RegisterLibFunc(&createDevice, handle, "MTLCreateSystemDefaultDevice")
	return nil
})

func class(name string) objc.ID {
	return objc.ID(objc.GetClass(name))
}

func CreateSystemDefaultDevice() (Device, error) {
	if err := loadFrameworks(); err != nil {
		return Device{}, err
	}
	return Device{createDevice()}, nil
}

type Device struct{ id objc.ID }

func (d Device) IsNil() bool {
	return d.id == 0
}

func (d Device) ID() objc.ID {
	return d.id
}

func (d Device) Release() {
	foundation.Release(d.id)
}

func (d Device) HasUnifiedMemory() bool {
	return foundation.SendBool(d.id, selHasUnifiedMemory)
}

func (d Device) NewCommandQueue() CommandQueue {
	return CommandQueue{foundation.Send0(d.id, selNewCommandQueue)}
}

func (d Device) NewLibraryWithSource(src string) (Library, error) {
	var errObj objc.ID
	library := Library{foundation.SendIDIDError(d.id, selNewLibraryWithSourceOptionsError, foundation.NewString(src).ID(), objc.ID(0), &errObj)}
	if library.IsNil() {
		return Library{}, foundation.ErrorFromID(errObj).Wrap("metal", "compile shader library")
	}
	return library, nil
}

func (d Device) NewRenderPipelineState(desc RenderPipelineDescriptor) (RenderPipelineState, error) {
	var errObj objc.ID
	pipeline := RenderPipelineState{foundation.SendIDError(d.id, selNewRenderPipelineStateWithDescriptorError, desc.id, &errObj)}
	if pipeline.IsNil() {
		return RenderPipelineState{}, foundation.ErrorFromID(errObj).Wrap("metal", "create render pipeline")
	}
	return pipeline, nil
}

func (d Device) NewSamplerState(desc SamplerDescriptor) SamplerState {
	return SamplerState{foundation.Send1(d.id, selNewSamplerStateWithDescriptor, uintptr(desc.id))}
}

func (d Device) NewTexture(desc TextureDescriptor) Texture {
	return Texture{foundation.Send1(d.id, selNewTextureWithDescriptor, uintptr(desc.id))}
}

func (d Device) NewBuffer(length int, mode StorageMode) Buffer {
	const resourceStorageModeShift = 4
	return Buffer{foundation.Send2(d.id, selNewBufferWithLengthOptions, uintptr(length), uintptr(mode<<resourceStorageModeShift))}
}
