package abi

import (
	"bytes"
	"fmt"
	"go/format"
	"strconv"
	"strings"
)

const buildTag = "//go:build (darwin || linux) && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)\n"

// apiScratchWords is the fixed capacity of api.args used by pointer-free entry-point
// wrappers. Generation fails if any pointer-free function exceeds this count.
const apiScratchWords = 16

// EmitGo returns the gofmt-formatted contents of vk_abi.go.
func (h *Headers) EmitGo() ([]byte, error) {
	var b bytes.Buffer
	b.WriteString(buildTag)
	b.WriteString(`
// Code generated from the Vulkan headers by internal/tools/genvulkan. DO NOT EDIT.
//
// Every struct here mirrors the C layout field for field, and every constant is the value
// the header assigns. The mirrors assume size_t and VkDeviceSize are 8 bytes, which holds
// for every 64-bit platform Vulkan ships on; the build tag keeps 32-bit targets out of the
// package rather than letting them compile a wrong layout.
//
// vk_abi_test.go proves the mirrors against clang's own sizeof/offsetof numbers.

package vulkan

// abiField records one C struct member: its C name, the Go field mirroring it, and its
// byte offset in the C layout.
type abiField struct {
	cName     string
	fieldName string
	offset    int
}

`)

	for _, n := range h.orderedNames {
		fmt.Fprintf(&b, "type %s struct {\n", goStructName(n))
		if unionType, ok := unionBodies[n]; ok {
			fmt.Fprintf(&b, "\twords %s\n}\n\n", unionType)
			continue
		}
		for _, decl := range splitFields(h.structBodies[n]) {
			f, err := parseField(decl)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", n, err)
			}
			goField := strings.ToUpper(f.name[:1]) + f.name[1:]
			gt, err := h.fieldGoType(f.cType, f.arr)
			if err != nil {
				return nil, fmt.Errorf("%s.%s: %w", n, f.name, err)
			}
			fmt.Fprintf(&b, "\t%s %s\n", goField, gt)
		}
		b.WriteString("}\n\n")
	}

	b.WriteString(`// vkResult mirrors C's signed VkResult: driver-visible failures are negative.
type vkResult = int32

// vkBool mirrors VkBool32, which is a 4-byte value rather than a Go bool.
type vkBool = uint32

// Driver constants. Values come from vulkan_core.h; the generator fails on any
// name it cannot find there, so these can never drift from the ABI.
const (
`)

	resolved, err := h.resolveConstants()
	if err != nil {
		return nil, err
	}
	for _, name := range useConstants {
		c := resolved[name]
		switch {
		case c.goType == "vkResult":
			fmt.Fprintf(&b, "\t%s vkResult = %d\n", goConstName(name), c.value)
		case c.isU64:
			fmt.Fprintf(&b, "\t%s uint64 = 0x%x\n", goConstName(name), c.uvalue)
		case c.goType == "uint32" && c.uvalue > 0xFFFFFFFF:
			fmt.Fprintf(&b, "\t%s uint32 = 0x%x\n", goConstName(name), c.uvalue&0xFFFFFFFF)
		default:
			fmt.Fprintf(&b, "\t%s %s = %d\n", goConstName(name), c.goType, c.uvalue)
		}
	}
	b.WriteString(")\n")
	return formatGo("vk_abi.go", b.Bytes())
}

// EmitAPI returns the gofmt-formatted contents of vk_api.go.
//
// Each bound Vulkan entry point becomes a typed method on *api calling purego.SyscallN
// directly (no reflect.MakeFunc). Methods are split along Go's unsafe.Pointer Rule 4
// boundary:
//   - Pointer-free calls pack scalar/handle arguments into a.args (a fixed heap array owned
//     by the single-threaded Driver) and pass a.args[:n]... — zero allocations, zero Rule 4
//     risk.
//   - Calls with Go pointer parameters pass uintptr(unsafe.Pointer(p)) directly in the
//     purego.SyscallN argument list so //go:uintptrescapes keeps every target pinned across
//     the C call.
func (h *Headers) EmitAPI() ([]byte, error) {
	var b bytes.Buffer
	b.WriteString(buildTag)
	fmt.Fprintf(&b, `
// Code generated from the Vulkan headers by internal/tools/genvulkan. DO NOT EDIT.
//
// One method per bound entry point, with the exact C parameter and return types mapped to
// their Go equivalents. Each method calls purego.SyscallN directly, so unlike a
// purego.RegisterFunc binding there is no reflect.MakeFunc wrapper and no per-call
// argument boxing on the hot render path.
//
// Pointer-free calls reuse the preallocated api.args array for zero-allocation dispatch.
// Calls taking Go pointers pass uintptr(unsafe.Pointer(p)) directly in the SyscallN
// argument list to satisfy Go's unsafe.Pointer Rule 4 (//go:uintptrescapes).
//
// The *Proc fields hold the resolved addresses; bindProcs fills them through the loader's
// vkGetInstanceProcAddr, and optional extension entry points stay 0 when unavailable.

package vulkan

import (
	"unsafe"

	"github.com/ebitengine/purego"
)

// api holds the resolved entry point addresses and the reusable word buffer used by
// pointer-free calls. A zero *Proc field means the driver never bound that function;
// calling it would panic, so callers probe optional procs instead.
type api struct {
	args [%d]uintptr
`, apiScratchWords)

	for _, fn := range useFunctions {
		fmt.Fprintf(&b, "\t%sProc uintptr\n", fn.GoName)
	}
	b.WriteString("}\n\n")

	b.WriteString(`// bindProcs resolves every bound entry point through b. Optional procs are left at 0
// when the loader or device does not offer them.
func (a *api) bindProcs(b *binder) {
`)
	for _, fn := range useFunctions {
		method := "address"
		if fn.Optional {
			method = "optionalAddress"
		}
		fmt.Fprintf(&b, "\tb.%s(&a.%sProc, %q)\n", method, fn.GoName, fn.CName)
	}
	b.WriteString("}\n\n")

	for _, fn := range useFunctions {
		proto, ok := h.prototypes[fn.CName]
		if !ok {
			return nil, fmt.Errorf("%s: prototype not found in %s", fn.CName, h.headerPath)
		}
		if proto.ret != "VkResult" && proto.ret != "void" {
			return nil, fmt.Errorf("%s: unexpected return type %s", fn.CName, proto.ret)
		}
		goParams := make([]string, 0, len(proto.params))
		conversions := make([]string, 0, len(proto.params))
		hasGoPointer := false
		for _, p := range proto.params {
			gt, err := h.apiGoType(p.cType)
			if err != nil {
				return nil, fmt.Errorf("%s(%s): %w", fn.CName, p.name, err)
			}
			pname := p.name
			if goKeywords[pname] {
				pname += "Arg"
			}
			goParams = append(goParams, pname+" "+gt)
			switch {
			case strings.HasPrefix(gt, "*") || gt == "unsafe.Pointer":
				hasGoPointer = true
				conversions = append(conversions, fmt.Sprintf("uintptr(unsafe.Pointer(%s))", pname))
			case gt == "uintptr":
				conversions = append(conversions, pname)
			default:
				conversions = append(conversions, fmt.Sprintf("uintptr(%s)", pname))
			}
		}

		fmt.Fprintf(&b, "func (a *api) %s(%s)", fn.GoName, strings.Join(goParams, ", "))
		if proto.ret == "VkResult" {
			b.WriteString(" vkResult")
		}
		b.WriteString(" {\n")

		var call string
		if hasGoPointer {
			// Pass uintptr(unsafe.Pointer(p)) directly to purego.SyscallN so
			// //go:uintptrescapes keeps every Go pointer target pinned across the call.
			call = fmt.Sprintf("purego.SyscallN(a.%sProc, %s)", fn.GoName, strings.Join(conversions, ", "))
		} else if len(conversions) == 0 {
			call = fmt.Sprintf("purego.SyscallN(a.%sProc)", fn.GoName)
		} else {
			if len(conversions) > apiScratchWords {
				return nil, fmt.Errorf("%s has %d args, exceeds apiScratchWords=%d", fn.CName, len(conversions), apiScratchWords)
			}
			for i, expr := range conversions {
				fmt.Fprintf(&b, "\ta.args[%d] = %s\n", i, expr)
			}
			call = fmt.Sprintf("purego.SyscallN(a.%sProc, a.args[:%d]...)", fn.GoName, len(conversions))
		}

		if proto.ret == "VkResult" {
			fmt.Fprintf(&b, "\tr, _, _ := %s\n\treturn vkResult(int32(r))\n}\n\n", call)
		} else {
			fmt.Fprintf(&b, "\t%s\n}\n\n", call)
		}
	}

	return formatGo("vk_api.go", b.Bytes())
}

// EmitC returns the C introspection program whose output feeds EmitLayoutTest.
func (h *Headers) EmitC() ([]byte, error) {
	var b bytes.Buffer
	b.WriteString("#include <stdio.h>\n#include <stddef.h>\n#include <vulkan/vulkan.h>\n\nint main(void) {\n")
	for _, n := range h.orderedNames {
		fmt.Fprintf(&b, "  printf(\"%%s %%zu %%zu\\n\", %q, sizeof(%s), _Alignof(%s));\n", n, n, n)
		if _, isUnion := unionBodies[n]; isUnion {
			continue
		}
		for _, decl := range splitFields(h.structBodies[n]) {
			f, err := parseField(decl)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", n, err)
			}
			fmt.Fprintf(&b, "  printf(\"%%s.%%s %%zu\\n\", %q, %q, offsetof(%s, %s));\n", n, f.name, n, f.name)
		}
	}
	b.WriteString("  return 0;\n}\n")
	return b.Bytes(), nil
}

// EmitLayoutTest parses the output of the EmitC program and returns the gofmt-formatted
// contents of vk_abi_layout.go.
func (h *Headers) EmitLayoutTest(dump string) ([]byte, error) {
	sizes := make(map[string]int)
	aligns := make(map[string]int)
	offsets := make(map[string]map[string]int)

	for _, line := range strings.Split(strings.TrimSpace(dump), "\n") {
		fields := strings.Fields(line)
		switch {
		case len(fields) == 3 && !strings.Contains(fields[0], "."):
			sz, err := strconv.Atoi(fields[1])
			if err != nil {
				return nil, fmt.Errorf("invalid size in %q: %w", line, err)
			}
			al, err := strconv.Atoi(fields[2])
			if err != nil {
				return nil, fmt.Errorf("invalid alignment in %q: %w", line, err)
			}
			sizes[fields[0]] = sz
			aligns[fields[0]] = al
		case len(fields) == 2 && strings.Contains(fields[0], "."):
			structName, fieldName, _ := strings.Cut(fields[0], ".")
			off, err := strconv.Atoi(fields[1])
			if err != nil {
				return nil, fmt.Errorf("invalid offset in %q: %w", line, err)
			}
			if offsets[structName] == nil {
				offsets[structName] = make(map[string]int)
			}
			offsets[structName][fieldName] = off
		default:
			return nil, fmt.Errorf("unexpected dump line %q", line)
		}
	}

	var b bytes.Buffer
	b.WriteString(buildTag)
	b.WriteString(`
// Code generated from the Vulkan headers by internal/tools/genvulkan. DO NOT EDIT.
//
// clang's sizeof/offsetof for the same header the struct mirrors came from. The layout
// test compares the Go mirrors against these, so a mirror mistake fails a test instead of
// corrupting driver memory.

package vulkan

func abiSizes() map[string]int {
	return map[string]int{
`)
	for _, n := range h.orderedNames {
		fmt.Fprintf(&b, "\t\t%q: %d,\n", n, sizes[n])
	}
	b.WriteString("\t}\n}\n\nfunc abiAlignments() map[string]int {\n\treturn map[string]int{\n")
	for _, n := range h.orderedNames {
		fmt.Fprintf(&b, "\t\t%q: %d,\n", n, aligns[n])
	}
	b.WriteString("\t}\n}\n\n// abiFields maps each mirrored struct to its C members and their offsets.\n" +
		"func abiFields() map[string][]abiField {\n\treturn map[string][]abiField{\n")
	for _, n := range h.orderedNames {
		if _, isUnion := unionBodies[n]; isUnion {
			continue
		}
		entries := offsets[n]
		fmt.Fprintf(&b, "\t\t%q: {\n", n)
		for _, decl := range splitFields(h.structBodies[n]) {
			f, err := parseField(decl)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", n, err)
			}
			if off, ok := entries[f.name]; ok {
				goField := strings.ToUpper(f.name[:1]) + f.name[1:]
				fmt.Fprintf(&b, "\t\t\t{cName: %q, fieldName: %q, offset: %d},\n", f.name, goField, off)
			}
		}
		b.WriteString("\t\t},\n")
	}
	b.WriteString("\t}\n}\n\nfunc abiSamples() map[string]any {\n\treturn map[string]any{\n")
	for _, n := range h.orderedNames {
		fmt.Fprintf(&b, "\t\t%q: %s{},\n", n, goStructName(n))
	}
	b.WriteString("\t}\n}\n")

	return formatGo("vk_abi_layout.go", b.Bytes())
}

func formatGo(name string, src []byte) ([]byte, error) {
	formatted, err := format.Source(src)
	if err != nil {
		return nil, fmt.Errorf("format %s: %w", name, err)
	}
	return formatted, nil
}
