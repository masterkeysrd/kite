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

func metalSurfaceDesc(layer uintptr, transparent bool) SurfaceDesc {
	return SurfaceDesc{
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
}

// NewMetalLayerDriver creates a presentation-capable Vulkan Driver probed against a
// CAMetalLayer via VK_EXT_metal_surface. The probe surface is destroyed before returning;
// attach actual windows via (*Driver).NewMetalLayerSurface.
func NewMetalLayerDriver(metalLayer uintptr, opts ...Option) (*Driver, error) {
	if metalLayer == 0 {
		return nil, errors.New("vulkan: nil CAMetalLayer")
	}
	defer foundation.LockThreadWithPool()()
	mtlLayer := mtl.LayerFromPtr(metalLayer).Retain()
	defer mtlLayer.Release()

	return NewSurfaceDriver(metalSurfaceDesc(metalLayer, false), opts...)
}

// NewMetalLayerSurface creates a presentation Surface for a CAMetalLayer via
// VK_EXT_metal_surface. Like metal.NewLayerSurface, swapchain creation is deferred until
// the first non-zero Resize call.
func (d *Driver) NewMetalLayerSurface(metalLayer uintptr, transparent bool) (*Surface, error) {
	if metalLayer == 0 {
		return nil, errors.New("vulkan: nil CAMetalLayer")
	}
	defer foundation.LockThreadWithPool()()
	mtlLayer := mtl.LayerFromPtr(metalLayer).Retain()

	s, err := d.NewSurface(metalSurfaceDesc(metalLayer, transparent), 0, 0, 1)
	if err != nil {
		mtlLayer.Release()
		return nil, err
	}
	s.onResize = func(widthPx, heightPx int, scaleFactor float32) {
		defer foundation.LockThreadWithPool()()
		mtl.BeginTransaction()
		mtlLayer.SetContentsScale(float64(scaleFactor))
		mtlLayer.SetDrawableSize(foundation.Size{
			Width:  float64(widthPx),
			Height: float64(heightPx),
		})
		mtl.CommitTransaction()
	}
	s.onClose = func() {
		defer foundation.LockThreadWithPool()()
		mtlLayer.Release()
	}
	return s, nil
}
