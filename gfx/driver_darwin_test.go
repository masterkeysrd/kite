//go:build darwin

package gfx

import (
	"errors"
	"testing"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
	"github.com/masterkeysrd/kite/internal/darwin/mtl"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gpu"
	"github.com/masterkeysrd/kite/internal/gpu/metal"
	"github.com/masterkeysrd/kite/internal/gpu/vulkan"
)

type layerWindow struct {
	platform.Window
	surface uintptr
}

func (w layerWindow) SurfaceHandle() uintptr { return w.surface }

func TestNewDriverSelection(t *testing.T) {
	defer foundation.LockThreadWithPool()()
	layer := mtl.NewLayer()
	if layer.IsNil() {
		t.Skip("CAMetalLayer unavailable")
	}
	defer layer.Release()
	win := layerWindow{surface: layer.Ptr()}

	t.Run("default selects metal", func(t *testing.T) {
		drv, err := newDriver(win, false, rendererSettings{driver: GPUDriverAuto})
		if errors.Is(err, metal.ErrNoMetalDevice) {
			t.Skipf("Metal unavailable: %v", err)
		}
		if err != nil {
			t.Fatalf("newDriver: %v", err)
		}
		defer drv.Close()
		msd, ok := drv.(metalSurfaceDriver)
		if !ok || msd.Driver == nil {
			t.Fatalf("driver type = %T, want metalSurfaceDriver", drv)
		}
		surf, err := drv.OpenSurface(win)
		if err != nil {
			t.Fatalf("OpenSurface: %v", err)
		}
		defer surf.Close()
		if _, ok := surf.(*metal.Surface); !ok {
			t.Fatalf("surface type = %T, want *metal.Surface", surf)
		}
	})

	t.Run("metal selects metal", func(t *testing.T) {
		drv, err := newDriver(win, false, rendererSettings{driver: GPUDriverMetal})
		if errors.Is(err, metal.ErrNoMetalDevice) {
			t.Skipf("Metal unavailable: %v", err)
		}
		if err != nil {
			t.Fatalf("newDriver: %v", err)
		}
		defer drv.Close()
		if _, ok := drv.(metalSurfaceDriver); !ok {
			t.Fatalf("driver type = %T, want metalSurfaceDriver", drv)
		}
	})

	t.Run("vulkan selects vulkan", func(t *testing.T) {
		drv, err := newDriver(win, false, rendererSettings{driver: GPUDriverVulkan})
		if vulkan.IsUnavailable(err) {
			t.Skipf("Vulkan unavailable: %v", err)
		}
		if err != nil {
			t.Fatalf("newDriver: %v", err)
		}
		defer drv.Close()
		vsd, ok := drv.(vulkanMetalSurfaceDriver)
		if !ok || vsd.Driver == nil {
			t.Fatalf("driver type = %T, want vulkanMetalSurfaceDriver", drv)
		}
		surf, err := drv.OpenSurface(win)
		if err != nil {
			t.Fatalf("OpenSurface: %v", err)
		}
		defer surf.Close()
		if _, ok := surf.(*vulkan.Surface); !ok {
			t.Fatalf("surface type = %T, want *vulkan.Surface", surf)
		}
		if err := surf.Resize(64, 64, 1); err != nil {
			t.Fatalf("Resize: %v", err)
		}
		s := gpu.NewScene()
		s.SetViewport(geom.Size{Width: 64, Height: 64}, 1)
		if err := surf.Render(s); err != nil {
			t.Fatalf("Render: %v", err)
		}
	})

	t.Run("unknown returns error", func(t *testing.T) {
		if _, err := newDriver(win, false, rendererSettings{driver: platform.GPUDriver(99)}); err == nil {
			t.Fatal("expected error for unknown driver")
		}
	})
}

type gpuPrefWindow struct {
	layerWindow
	pref platform.MacOSGPUDriver
}

func (w gpuPrefWindow) GPUDriverPreference() platform.MacOSGPUDriver { return w.pref }

func TestNewDriverGPUDriverPrecedence(t *testing.T) {
	defer foundation.LockThreadWithPool()()
	layer := mtl.NewLayer()
	if layer.IsNil() {
		t.Skip("CAMetalLayer unavailable")
	}
	defer layer.Release()

	t.Run("auto preference defaults to metal", func(t *testing.T) {
		if got := driverNameFromPreference(gpuDriverPreference(gpuPrefWindow{layerWindow: layerWindow{surface: layer.Ptr()}})); got != "metal" {
			t.Fatalf("auto preference driver = %q, want metal", got)
		}
	})

	t.Run("vulkan preference selects vulkan", func(t *testing.T) {
		w := gpuPrefWindow{
			layerWindow: layerWindow{surface: layer.Ptr()},
			pref:        platform.MacOSGPUVulkan,
		}
		if got := gpuDriverPreference(w); got != platform.MacOSGPUVulkan {
			t.Fatalf("gpuDriverPreference = %v, want vulkan", got)
		}
		drv, err := newDriver(w, false, rendererSettings{driver: GPUDriverAuto})
		if vulkan.IsUnavailable(err) {
			t.Skipf("Vulkan unavailable: %v", err)
		}
		if err != nil {
			t.Fatalf("newDriver: %v", err)
		}
		defer drv.Close()
		if _, ok := drv.(vulkanMetalSurfaceDriver); !ok {
			t.Fatalf("driver type = %T, want vulkanMetalSurfaceDriver", drv)
		}
	})

	t.Run("resolved driver overrides window preference", func(t *testing.T) {
		w := gpuPrefWindow{
			layerWindow: layerWindow{surface: layer.Ptr()},
			pref:        platform.MacOSGPUVulkan,
		}
		drv, err := newDriver(w, false, rendererSettings{driver: GPUDriverMetal})
		if errors.Is(err, metal.ErrNoMetalDevice) {
			t.Skipf("Metal unavailable: %v", err)
		}
		if err != nil {
			t.Fatalf("newDriver: %v", err)
		}
		defer drv.Close()
		if _, ok := drv.(metalSurfaceDriver); !ok {
			t.Fatalf("driver type = %T, want metalSurfaceDriver (resolved driver must win)", drv)
		}
	})

	t.Run("window without preference reports auto", func(t *testing.T) {
		w := layerWindow{surface: layer.Ptr()}
		if got := gpuDriverPreference(w); got != platform.MacOSGPUAuto {
			t.Fatalf("gpuDriverPreference = %v, want auto", got)
		}
	})
}
