//go:build darwin && (amd64 || arm64)

package vulkan

import (
	"errors"
	"runtime"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
	"github.com/masterkeysrd/kite/internal/darwin/mtl"
)

const metalSurfaceExtensionName = "VK_EXT_metal_surface"

// metalSurfaceCreateInfoEXT mirrors VkMetalSurfaceCreateInfoEXT from vulkan_metal.h.
type metalSurfaceCreateInfoEXT struct {
	SType  uint32
	PNext  uintptr
	Flags  uint32
	PLayer uintptr
}

// NewMetalLayerDriver creates a Vulkan driver presenting onto a CAMetalLayer via
// VK_EXT_metal_surface. Like metal.NewLayerDriver, swapchain creation is deferred until the
// first non-zero Resize call.
func NewMetalLayerDriver(layer uintptr) (*Driver, error) {
	return NewMetalLayerDriverWithOptions(layer, false)
}

// NewMetalLayerDriverWithOptions creates a Vulkan driver presenting onto a CAMetalLayer via
// VK_EXT_metal_surface. When transparent is true, swapchains prefer premultiplied composite alpha.
func NewMetalLayerDriverWithOptions(layer uintptr, transparent bool) (*Driver, error) {
	if layer == 0 {
		return nil, errors.New("vulkan: nil CAMetalLayer")
	}
	defer foundation.LockThreadWithPool()()
	mtlLayer := mtl.LayerFromPtr(layer).Retain()

	surface := Surface{
		InstanceExtension: metalSurfaceExtensionName,
		Transparent:       transparent,
		Create: func(instance uintptr, resolve func(name string) uintptr) (uintptr, error) {
			proc := resolve("vkCreateMetalSurfaceEXT")
			if proc == 0 {
				return 0, errors.New("vulkan: entry point vkCreateMetalSurfaceEXT unavailable")
			}
			info := metalSurfaceCreateInfoEXT{
				SType:  structureTypeMetalSurfaceCreateInfoExt,
				PLayer: layer,
			}
			var handle uintptr
			r, _, _ := purego.SyscallN(
				proc,
				instance,
				uintptr(unsafe.Pointer(&info)),
				0,
				uintptr(unsafe.Pointer(&handle)),
			)
			runtime.KeepAlive(info)
			if err := resultError("vkCreateMetalSurfaceEXT", vkResult(int32(r))); err != nil {
				return 0, err
			}
			return handle, nil
		},
	}

	d, err := NewSurfaceDriver(surface, 0, 0, 1)
	if err != nil {
		mtlLayer.Release()
		return nil, err
	}
	d.onResize = func(widthPx, heightPx int, scaleFactor float32) {
		defer foundation.LockThreadWithPool()()
		mtlLayer.SetContentsScale(float64(scaleFactor))
		mtlLayer.SetDrawableSize(foundation.Size{
			Width:  float64(widthPx),
			Height: float64(heightPx),
		})
	}
	d.onClose = func() {
		defer foundation.LockThreadWithPool()()
		mtlLayer.Release()
	}
	return d, nil
}
