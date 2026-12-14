package skyglow

import (
	"errors"
	"testing"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
	"github.com/masterkeysrd/kite/internal/darwin/mtl"
	"github.com/masterkeysrd/kite/internal/gfx/handle"
	"github.com/masterkeysrd/kite/internal/gfx/platform/platformtest"
	"github.com/masterkeysrd/kite/internal/gpu/gputest"
	"github.com/masterkeysrd/kite/internal/gpu/metal"
	"github.com/masterkeysrd/kite/internal/gpu/vulkan"
)

// layerWindow is a frame-only target: openGPU reads its native surface.
type layerWindow struct {
	platformtest.Window
	layer uintptr
}

var _ backend.Window = layerWindow{}

func (w layerWindow) NativeSurface() handle.Surface {
	return handle.MetalLayer{Layer: w.layer}
}

func TestOpenGPUSelection(t *testing.T) {
	defer foundation.LockThreadWithPool()()
	layer := mtl.NewLayer()
	if layer.IsNil() {
		t.Skip("CAMetalLayer unavailable")
	}
	defer layer.Release()
	win := layerWindow{layer: layer.Ptr()}

	t.Run("default selects metal", func(t *testing.T) {
		drv, open, err := openGPU(backend.GPUOptions{Driver: backend.GPUDriverAuto})
		if errors.Is(err, metal.ErrNoMetalDevice) {
			t.Skipf("Metal unavailable: %v", err)
		}
		if err != nil {
			t.Fatalf("openGPU: %v", err)
		}
		defer drv.Close()
		if _, ok := drv.(*metal.Driver); !ok {
			t.Fatalf("driver type = %T, want *metal.Driver", drv)
		}
		surf, err := open(win)
		if err != nil {
			t.Fatalf("open: %v", err)
		}
		defer surf.Close()
		if _, ok := surf.(*metal.Surface); !ok {
			t.Fatalf("surface type = %T, want *metal.Surface", surf)
		}
	})

	t.Run("metal selects metal", func(t *testing.T) {
		drv, _, err := openGPU(backend.GPUOptions{Driver: backend.GPUDriverMetal})
		if errors.Is(err, metal.ErrNoMetalDevice) {
			t.Skipf("Metal unavailable: %v", err)
		}
		if err != nil {
			t.Fatalf("openGPU: %v", err)
		}
		defer drv.Close()
		if _, ok := drv.(*metal.Driver); !ok {
			t.Fatalf("driver type = %T, want *metal.Driver", drv)
		}
	})

	t.Run("vulkan selects vulkan without a window", func(t *testing.T) {
		drv, open, err := openGPU(backend.GPUOptions{Driver: backend.GPUDriverVulkan})
		if vulkan.IsUnavailable(err) {
			t.Skipf("Vulkan unavailable: %v", err)
		}
		if err != nil {
			t.Fatalf("openGPU: %v", err)
		}
		defer drv.Close()
		if _, ok := drv.(*vulkan.Driver); !ok {
			t.Fatalf("driver type = %T, want *vulkan.Driver", drv)
		}
		surf, err := open(win)
		if err != nil {
			t.Fatalf("open: %v", err)
		}
		defer surf.Close()
		if _, ok := surf.(*vulkan.Surface); !ok {
			t.Fatalf("surface type = %T, want *vulkan.Surface", surf)
		}
		if err := surf.Resize(64, 64, 1); err != nil {
			t.Fatalf("Resize: %v", err)
		}
		s := backend.NewDisplayList()
		s.SetViewport(geom.Size{Width: 64, Height: 64}, 1)
		if err := gputest.DrawAndPresent(surf, s); err != nil {
			t.Fatalf("Render: %v", err)
		}
	})

	t.Run("unknown returns error", func(t *testing.T) {
		unknown := backend.GPUOptions{Driver: backend.GPUDriver(99)}
		if _, _, err := openGPU(unknown); err == nil {
			t.Fatal("expected error for unknown driver")
		}
	})

	t.Run("window without a metal layer is rejected", func(t *testing.T) {
		drv, open, err := openGPU(backend.GPUOptions{})
		if errors.Is(err, metal.ErrNoMetalDevice) {
			t.Skipf("Metal unavailable: %v", err)
		}
		if err != nil {
			t.Fatalf("openGPU: %v", err)
		}
		defer drv.Close()
		if _, err := open(struct{ backend.Window }{}); err == nil {
			t.Fatal("expected error for window without a native surface")
		}
	})
}
