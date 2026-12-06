//go:build (darwin || linux) && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

package vulkan

import (
	"reflect"
	"testing"
)

// TestABILayout compares every mirrored struct against clang's sizeof/offsetof for the same
// Vulkan header the mirrors were generated from. A mismatch here means the driver would hand
// the loader a malformed struct, which surfaces as device corruption rather than an error, so
// this is the single most important guard in the package.
func TestABILayout(t *testing.T) {
	sizes, alignments, fields, samples := abiSizes(), abiAlignments(), abiFields(), abiSamples()
	if len(samples) != len(sizes) {
		t.Fatalf("%d mirrored structs, %d recorded sizes", len(samples), len(sizes))
	}
	for name, sample := range samples {
		sampleType := reflect.TypeOf(sample)
		size := int(sampleType.Size())
		if want := sizes[name]; size != want {
			t.Errorf("%s: Go size %d, C sizeof %d", name, size, want)
		}
		if align := int(sampleType.Align()); align != alignments[name] {
			t.Errorf("%s: Go alignment %d, C _Alignof %d", name, align, alignments[name])
		}
		for _, field := range fields[name] {
			structField, ok := sampleType.FieldByName(field.fieldName)
			if !ok {
				t.Errorf("%s: no Go field %q for C member %q", name, field.fieldName, field.cName)
				continue
			}
			if int(structField.Offset) != field.offset {
				t.Errorf("%s.%s: Go offset %d, C offsetof %d",
					name, field.fieldName, structField.Offset, field.offset)
			}
		}
	}
}

// TestABIFieldCount catches a mirror that dropped or gained a member entirely, which the
// offset check alone could miss when the change lands at the tail of the struct.
func TestABIFieldCount(t *testing.T) {
	for name, sample := range abiSamples() {
		want := len(abiFields()[name])
		got := reflect.TypeOf(sample).NumField()
		if want == 0 {
			continue // unions are mirrored as an opaque word array
		}
		if got != want {
			t.Errorf("%s: %d Go fields, %d C members", name, got, want)
		}
	}
}

// TestStructTypeConstants pins the handful of structure types whose numeric value the driver
// relies on being distinct, guarding against a generator regression silently aliasing them.
func TestStructTypeConstants(t *testing.T) {
	seen := map[uint32]string{}
	for name, value := range map[string]uint32{
		"applicationInfo":       structureTypeApplicationInfo,
		"instanceCreateInfo":    structureTypeInstanceCreateInfo,
		"deviceCreateInfo":      structureTypeDeviceCreateInfo,
		"bufferCreateInfo":      structureTypeBufferCreateInfo,
		"imageCreateInfo":       structureTypeImageCreateInfo,
		"renderPassCreateInfo":  structureTypeRenderPassCreateInfo,
		"framebufferCreateInfo": structureTypeFramebufferCreateInfo,
		"submitInfo":            structureTypeSubmitInfo,
		"presentInfoKhr":        structureTypePresentInfoKhr,
	} {
		if other, clash := seen[value]; clash {
			t.Errorf("%s and %s both have sType %d", name, other, value)
		}
		seen[value] = name
	}
}
