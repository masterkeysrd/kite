//go:build darwin && (amd64 || arm64)

package vulkan

import (
	"errors"
	"reflect"
	"testing"

	"github.com/masterkeysrd/kite/internal/darwin/foundation"
	"github.com/masterkeysrd/kite/internal/darwin/mtl"
)

func openMetalLayerDriver(t *testing.T) (*Driver, mtl.Layer) {
	t.Helper()
	defer foundation.LockThreadWithPool()()
	layer := mtl.NewLayer()
	if layer.IsNil() {
		t.Skip("CAMetalLayer unavailable")
	}
	t.Cleanup(func() {
		defer foundation.LockThreadWithPool()()
		layer.Release()
	})
	d, err := NewMetalLayerDriver(layer.Ptr())
	if err != nil {
		if IsUnavailable(err) {
			t.Skipf("Vulkan unavailable: %v", err)
		}
		t.Fatalf("NewMetalLayerDriver: %v", err)
	}
	t.Cleanup(func() {
		if err := d.Close(); err != nil {
			t.Errorf("close: %v", err)
		}
	})
	return d, layer
}

func TestMetalSurfaceCreateInfoABILayout(t *testing.T) {
	if structureTypeMetalSurfaceCreateInfoExt != 1000217000 {
		t.Fatalf("structureTypeMetalSurfaceCreateInfoExt = %d, want 1000217000", structureTypeMetalSurfaceCreateInfoExt)
	}
	typ := reflect.TypeFor[metalSurfaceCreateInfoEXT]()
	if typ.Size() != 32 || typ.Align() != 8 || typ.NumField() != 4 {
		t.Fatalf("metalSurfaceCreateInfoEXT size=%d align=%d fields=%d, want 32/8/4",
			typ.Size(), typ.Align(), typ.NumField())
	}
	wantOffsets := map[string]uintptr{
		"SType":  0,
		"PNext":  8,
		"Flags":  16,
		"PLayer": 24,
	}
	for name, want := range wantOffsets {
		f, ok := typ.FieldByName(name)
		if !ok {
			t.Fatalf("missing field %q", name)
		}
		if f.Offset != want {
			t.Errorf("%s offset = %d, want %d", name, f.Offset, want)
		}
	}
}

func TestNewMetalLayerDriverRejectsNilLayer(t *testing.T) {
	if _, err := NewMetalLayerDriver(0); err == nil {
		t.Fatal("NewMetalLayerDriver(0) accepted nil layer")
	}
}

func TestMetalLayerSwapchainRenderAndResize(t *testing.T) {
	d, _ := openMetalLayerDriver(t)

	if d.swapchain != nil {
		t.Fatal("swapchain created before initial Resize")
	}
	if err := d.Render(mixedScene()); !errors.Is(err, errNoSwapchain) {
		t.Fatalf("Render before Resize = %v, want %v", err, errNoSwapchain)
	}

	if err := d.Resize(128, 128, 2); err != nil {
		t.Fatalf("initial Resize: %v", err)
	}
	if d.swapchain == nil || d.swapchain.handle == 0 {
		t.Fatal("swapchain not created after Resize")
	}
	if d.swapchain.width != 128 || d.swapchain.height != 128 {
		t.Fatalf("initial swapchain extent = %dx%d, want 128x128", d.swapchain.width, d.swapchain.height)
	}

	if err := d.UploadAtlas(atlasUploads()); err != nil {
		t.Fatalf("UploadAtlas: %v", err)
	}
	scene := mixedScene()
	for i := range 3 {
		if err := d.Render(scene); err != nil {
			t.Fatalf("Render frame %d: %v", i, err)
		}
	}

	if err := d.Resize(256, 192, 2); err != nil {
		t.Fatalf("Resize(256, 192): %v", err)
	}
	if d.swapchain.width != 256 || d.swapchain.height != 192 {
		t.Fatalf("resized swapchain extent = %dx%d, want 256x192", d.swapchain.width, d.swapchain.height)
	}
	for i := range 2 {
		if err := d.Render(scene); err != nil {
			t.Fatalf("Render after resize frame %d: %v", i, err)
		}
	}
	if err := d.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := d.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
}

func TestMetalLayerOutOfDateRebuild(t *testing.T) {
	d, layer := openMetalLayerDriver(t)

	func() {
		defer foundation.LockThreadWithPool()()
		layer.SetBounds(foundation.Rect{Size: foundation.Size{Width: 64, Height: 64}})
	}()
	if err := d.Resize(128, 128, 2); err != nil {
		t.Fatalf("Resize: %v", err)
	}
	if err := d.UploadAtlas(atlasUploads()); err != nil {
		t.Fatalf("UploadAtlas: %v", err)
	}
	scene := mixedScene()
	if err := d.Render(scene); err != nil {
		t.Fatalf("initial Render: %v", err)
	}
	oldSwapchain := d.swapchain.handle

	// Mutate the CAMetalLayer bounds and drawable size directly behind the driver's back so
	// MoltenVK reports VK_ERROR_OUT_OF_DATE_KHR or VK_SUBOPTIMAL_KHR on acquire or present.
	func() {
		defer foundation.LockThreadWithPool()()
		layer.SetBounds(foundation.Rect{Size: foundation.Size{Width: 96, Height: 72}})
		layer.SetDrawableSize(foundation.Size{Width: 192, Height: 144})
	}()

	if err := d.Render(scene); err != nil {
		t.Fatalf("Render after layer resize: %v", err)
	}
	if d.swapchain.handle == oldSwapchain {
		t.Fatal("swapchain handle did not change after layer resize")
	}
	if d.swapchain.width != 192 || d.swapchain.height != 144 {
		t.Fatalf("rebuilt swapchain extent = %dx%d, want 192x144", d.swapchain.width, d.swapchain.height)
	}
	if d.width != 192 || d.height != 144 {
		t.Fatalf("driver size = %dx%d, want 192x144", d.width, d.height)
	}
	if err := d.Render(scene); err != nil {
		t.Fatalf("Render after rebuild: %v", err)
	}
}

func TestMetalLayerReadRGBARejectsSurfaceTarget(t *testing.T) {
	d, _ := openMetalLayerDriver(t)
	if err := d.Resize(64, 64, 1); err != nil {
		t.Fatalf("Resize: %v", err)
	}
	if err := d.ReadRGBA(make([]byte, 64*64*4)); !errors.Is(err, errNoOffscreenTarget) {
		t.Fatalf("ReadRGBA = %v, want %v", err, errNoOffscreenTarget)
	}
}
