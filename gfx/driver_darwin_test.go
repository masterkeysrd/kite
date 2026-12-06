//go:build darwin

package gfx

import (
	"errors"
	"testing"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
	"github.com/masterkeysrd/kite/internal/darwin/mtl"
	"github.com/masterkeysrd/kite/internal/gpu"
	"github.com/masterkeysrd/kite/internal/gpu/metal"
	"github.com/masterkeysrd/kite/internal/gpu/vulkan"
)

func TestNewWindowDriverSelection(t *testing.T) {
	defer foundation.LockThreadWithPool()()
	layer := mtl.NewLayer()
	if layer.IsNil() {
		t.Skip("CAMetalLayer unavailable")
	}
	defer layer.Release()

	t.Run("default selects metal", func(t *testing.T) {
		t.Setenv(driverEnvVar, "")
		drv, err := newWindowDriver(layer.Ptr())
		if errors.Is(err, metal.ErrNoMetalDevice) {
			t.Skipf("Metal unavailable: %v", err)
		}
		if err != nil {
			t.Fatalf("newWindowDriver: %v", err)
		}
		defer drv.Close()
		if _, ok := drv.(*metal.Driver); !ok {
			t.Fatalf("driver type = %T, want *metal.Driver", drv)
		}
	})

	t.Run("metal selects metal", func(t *testing.T) {
		t.Setenv(driverEnvVar, "metal")
		drv, err := newWindowDriver(layer.Ptr())
		if errors.Is(err, metal.ErrNoMetalDevice) {
			t.Skipf("Metal unavailable: %v", err)
		}
		if err != nil {
			t.Fatalf("newWindowDriver: %v", err)
		}
		defer drv.Close()
		if _, ok := drv.(*metal.Driver); !ok {
			t.Fatalf("driver type = %T, want *metal.Driver", drv)
		}
	})

	t.Run("vulkan selects vulkan", func(t *testing.T) {
		t.Setenv(driverEnvVar, "vulkan")
		drv, err := newWindowDriver(layer.Ptr())
		if vulkan.IsUnavailable(err) {
			t.Skipf("Vulkan unavailable: %v", err)
		}
		if err != nil {
			t.Fatalf("newWindowDriver: %v", err)
		}
		defer drv.Close()
		if _, ok := drv.(*vulkan.Driver); !ok {
			t.Fatalf("driver type = %T, want *vulkan.Driver", drv)
		}
		if err := drv.Resize(64, 64, 1); err != nil {
			t.Fatalf("Resize: %v", err)
		}
		s := gpu.NewScene()
		s.SetViewport(geom.Size{Width: 64, Height: 64}, 1)
		if err := drv.Render(s); err != nil {
			t.Fatalf("Render: %v", err)
		}
	})

	t.Run("unknown returns error", func(t *testing.T) {
		t.Setenv(driverEnvVar, "bogus")
		if _, err := newWindowDriver(layer.Ptr()); err == nil {
			t.Fatal("expected error for unknown KITE_GFX_DRIVER")
		}
	})
}
