//go:build linux && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

package vulkan

import (
	"reflect"
	"testing"
)

func TestWaylandSurfaceCreateInfoABILayout(t *testing.T) {
	if structureTypeWaylandSurfaceCreateInfoKhr != 1000006000 {
		t.Fatalf("structureTypeWaylandSurfaceCreateInfoKhr = %d, want 1000006000", structureTypeWaylandSurfaceCreateInfoKhr)
	}
	typ := reflect.TypeFor[waylandSurfaceCreateInfoKHR]()
	if typ.Size() != 40 || typ.Align() != 8 || typ.NumField() != 5 {
		t.Fatalf("waylandSurfaceCreateInfoKHR size=%d align=%d fields=%d, want 40/8/5",
			typ.Size(), typ.Align(), typ.NumField())
	}
	wantOffsets := map[string]uintptr{
		"SType":   0,
		"PNext":   8,
		"Flags":   16,
		"Display": 24,
		"Surface": 32,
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

func TestXlibSurfaceCreateInfoABILayout(t *testing.T) {
	if structureTypeXlibSurfaceCreateInfoKhr != 1000004000 {
		t.Fatalf("structureTypeXlibSurfaceCreateInfoKhr = %d, want 1000004000", structureTypeXlibSurfaceCreateInfoKhr)
	}
	typ := reflect.TypeFor[xlibSurfaceCreateInfoKHR]()
	if typ.Size() != 40 || typ.Align() != 8 || typ.NumField() != 5 {
		t.Fatalf("xlibSurfaceCreateInfoKHR size=%d align=%d fields=%d, want 40/8/5",
			typ.Size(), typ.Align(), typ.NumField())
	}
	wantOffsets := map[string]uintptr{
		"SType":  0,
		"PNext":  8,
		"Flags":  16,
		"Dpy":    24,
		"Window": 32,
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

func TestLinuxSurfaceDriversRejectNilHandles(t *testing.T) {
	if _, err := NewWaylandDriver(0, 1); err == nil {
		t.Fatal("NewWaylandDriver(0, 1) accepted nil display")
	}
	if _, err := NewWaylandDriver(1, 0); err == nil {
		t.Fatal("NewWaylandDriver(1, 0) accepted nil surface")
	}
	if _, err := NewXlibDriver(0, 1); err == nil {
		t.Fatal("NewXlibDriver(0, 1) accepted nil display")
	}
	if _, err := NewXlibDriver(1, 0); err == nil {
		t.Fatal("NewXlibDriver(1, 0) accepted nil window")
	}
	var drv Driver
	if _, err := drv.NewWaylandSurface(0, 1, false); err == nil {
		t.Fatal("NewWaylandSurface(0, 1) accepted nil display")
	}
	if _, err := drv.NewWaylandSurface(1, 0, false); err == nil {
		t.Fatal("NewWaylandSurface(1, 0) accepted nil surface")
	}
	if _, err := drv.NewXlibSurface(0, 1, false); err == nil {
		t.Fatal("NewXlibSurface(0, 1) accepted nil display")
	}
	if _, err := drv.NewXlibSurface(1, 0, false); err == nil {
		t.Fatal("NewXlibSurface(1, 0) accepted nil window")
	}
}
