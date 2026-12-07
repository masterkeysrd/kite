//go:build darwin

package mtl

import (
	"errors"
	"runtime"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
)

var createDevice func() objc.ID

var srgbColorSpace *uintptr

func loadSRGBColorSpace() error {
	const path = "/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics"
	handle, err := purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return err
	}
	nameSymbol, err := purego.Dlsym(handle, "kCGColorSpaceSRGB")
	if err != nil {
		return err
	}
	var createWithName func(uintptr) uintptr
	var release func(uintptr)
	purego.RegisterLibFunc(&createWithName, handle, "CGColorSpaceCreateWithName")
	purego.RegisterLibFunc(&release, handle, "CGColorSpaceRelease")

	name := *(**uintptr)(unsafe.Pointer(&nameSymbol))
	space := createWithName(*name)
	if space == 0 {
		return errors.New("metal: could not create sRGB color space")
	}
	srgbColorSpace = &space
	runtime.AddCleanup(srgbColorSpace, release, space)
	return nil
}

var loadFrameworks = sync.OnceValue(func() error {
	handle, err := purego.Dlopen("/System/Library/Frameworks/Metal.framework/Metal", purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return err
	}
	_, err = purego.Dlopen("/System/Library/Frameworks/QuartzCore.framework/QuartzCore", purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return err
	}
	loadClasses()
	purego.RegisterLibFunc(&createDevice, handle, "MTLCreateSystemDefaultDevice")
	return loadSRGBColorSpace()
})

func CreateSystemDefaultDevice() (Device, error) {
	if err := loadFrameworks(); err != nil {
		return Device{}, err
	}
	return Device{createDevice()}, nil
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

func (d Device) NewBuffer(length int, mode StorageMode) Buffer {
	const resourceStorageModeShift = 4
	return Buffer{foundation.Send2(d.id, selNewBufferWithLengthOptions, uintptr(length), uintptr(mode<<resourceStorageModeShift))}
}
