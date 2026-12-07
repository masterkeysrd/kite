package abi

import (
	"fmt"
	"strings"

	"github.com/masterkeysrd/kite/internal/tools/codegen"
	"github.com/masterkeysrd/kite/internal/tools/puregogen"
)

const (
	buildTagExpr = "(darwin || linux) && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)"
	genHint      = "internal/tools/genvulkan"

	// apiScratchWords is the fixed capacity of api.args used by pointer-free entry-point
	// wrappers. Generation fails if any pointer-free function exceeds this count.
	apiScratchWords = 16
)

// EmitGo returns the gofmt-formatted contents of vk_abi.go.
func (h *Headers) EmitGo() ([]byte, error) {
	f := codegen.NewFile("vulkan", genHint)
	f.SetBuildTag(buildTagExpr)
	f.HeaderComment(
		"Every struct here mirrors the C layout field for field, and every constant is the value",
		"the header assigns. The mirrors assume size_t and VkDeviceSize are 8 bytes, which holds",
		"for every 64-bit platform Vulkan ships on; the build tag keeps 32-bit targets out of the",
		"package rather than letting them compile a wrong layout.",
		"",
		"vk_abi_test.go proves the mirrors against clang's own sizeof/offsetof numbers.",
	)

	f.Comment(
		"abiField records one C struct member: its C name, the Go field mirroring it, and its",
		"byte offset in the C layout.",
	)
	f.Struct("abiField", func(s *codegen.Struct) {
		s.Field("cName", "string")
		s.Field("fieldName", "string")
		s.Field("offset", "int")
	})

	for _, n := range h.orderedNames {
		if unionType, ok := unionBodies[n]; ok {
			f.Struct(goStructName(n), func(s *codegen.Struct) {
				s.Field("words", unionType)
			})
			continue
		}
		type structMember struct {
			name, typ string
		}
		var members []structMember
		for _, decl := range splitFields(h.structBodies[n]) {
			field, err := parseField(decl)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", n, err)
			}
			goField := strings.ToUpper(field.name[:1]) + field.name[1:]
			gt, err := h.fieldGoType(field.cType, field.arr)
			if err != nil {
				return nil, fmt.Errorf("%s.%s: %w", n, field.name, err)
			}
			members = append(members, structMember{name: goField, typ: gt})
		}
		f.Struct(goStructName(n), func(s *codegen.Struct) {
			for _, m := range members {
				s.Field(m.name, m.typ)
			}
		})
	}

	f.Comment("vkResult mirrors C's signed VkResult: driver-visible failures are negative.")
	f.P("type vkResult = int32")
	f.P()
	f.Comment("vkBool mirrors VkBool32, which is a 4-byte value rather than a Go bool.")
	f.P("type vkBool = uint32")
	f.P()

	resolved, err := h.resolveConstants()
	if err != nil {
		return nil, err
	}
	f.Comment(
		"Driver constants. Values come from vulkan_core.h; the generator fails on any",
		"name it cannot find there, so these can never drift from the ABI.",
	)
	f.Const(func(cb *codegen.ConstBlock) {
		for _, name := range useConstants {
			c := resolved[name]
			switch {
			case c.goType == "vkResult":
				cb.Value(goConstName(name), "vkResult", fmt.Sprintf("%d", c.value))
			case c.isU64:
				cb.Value(goConstName(name), "uint64", fmt.Sprintf("0x%x", c.uvalue))
			case c.goType == "uint32" && c.uvalue > 0xFFFFFFFF:
				cb.Value(goConstName(name), "uint32", fmt.Sprintf("0x%x", c.uvalue&0xFFFFFFFF))
			default:
				cb.Value(goConstName(name), c.goType, fmt.Sprintf("%d", c.uvalue))
			}
		}
	})
	return f.Bytes()
}

// EmitAPI returns the gofmt-formatted contents of vk_api.go.
//
// Each bound Vulkan entry point becomes a typed method on *api emitted through
// puregogen.EmitSyscallWrapper along Go's unsafe.Pointer Rule 4 boundary:
//   - Pointer-free calls pack scalar/handle arguments into a.args and pass a.args[:n]....
//   - Calls with Go pointer parameters pass uintptr(unsafe.Pointer(p)) inline directly
//     in the purego.SyscallN argument list so //go:uintptrescapes keeps targets pinned.
func (h *Headers) EmitAPI() ([]byte, error) {
	f := codegen.NewFile("vulkan", genHint)
	f.SetBuildTag(buildTagExpr)
	f.HeaderComment(
		"One method per bound entry point, with the exact C parameter and return types mapped to",
		"their Go equivalents. Each method calls purego.SyscallN directly, so unlike a",
		"purego.RegisterFunc binding there is no reflect.MakeFunc wrapper and no per-call",
		"argument boxing on the hot render path.",
		"",
		"Pointer-free calls reuse the preallocated api.args array for zero-allocation dispatch.",
		"Calls taking Go pointers pass uintptr(unsafe.Pointer(p)) directly in the SyscallN",
		"argument list to satisfy Go's unsafe.Pointer Rule 4 (//go:uintptrescapes).",
		"",
		"The *Proc fields hold the resolved addresses; bindProcs fills them through the loader's",
		"vkGetInstanceProcAddr, and optional extension entry points stay 0 when unavailable.",
	)

	f.Comment(
		"api holds the resolved entry point addresses and the reusable word buffer used by",
		"pointer-free calls. A zero *Proc field means the driver never bound that function;",
		"calling it would panic, so callers probe optional procs instead.",
	)
	f.Struct("api", func(s *codegen.Struct) {
		s.Field("args", fmt.Sprintf("[%d]uintptr", apiScratchWords))
		for _, fn := range useFunctions {
			s.Field(fn.GoName+"Proc", "uintptr")
		}
	})

	f.Comment(
		"bindProcs resolves every bound entry point through b. Optional procs are left at 0",
		"when the loader or device does not offer them.",
	)
	f.Func(codegen.FuncSpec{
		Receiver: "a *api",
		Name:     "bindProcs",
		Params:   []codegen.Param{{Name: "b", Type: "*binder"}},
	}, func() {
		for _, fn := range useFunctions {
			method := "address"
			if fn.Optional {
				method = "optionalAddress"
			}
			f.P("b.", method, "(&a.", fn.GoName, "Proc, ", fmt.Sprintf("%q", fn.CName), ")")
		}
	})

	for _, fn := range useFunctions {
		proto, ok := h.prototypes[fn.CName]
		if !ok {
			return nil, fmt.Errorf("%s: prototype not found in %s", fn.CName, h.headerPath)
		}
		if proto.ret != "VkResult" && proto.ret != "void" {
			return nil, fmt.Errorf("%s: unexpected return type %s", fn.CName, proto.ret)
		}

		params := make([]puregogen.Param, 0, len(proto.params))
		for _, p := range proto.params {
			gt, err := h.apiGoType(p.cType)
			if err != nil {
				return nil, fmt.Errorf("%s(%s): %w", fn.CName, p.name, err)
			}
			pname := p.name
			if goKeywords[pname] {
				pname += "Arg"
			}
			params = append(params, puregogen.Param{Name: pname, Type: gt})
		}

		var ret puregogen.Return
		if proto.ret == "VkResult" {
			ret = puregogen.Return{Type: "vkResult", Expr: "vkResult(int32(r))"}
		}

		if err := puregogen.EmitSyscallWrapper(f, puregogen.Func{
			Receiver:    "a *api",
			Name:        fn.GoName,
			ProcExpr:    "a." + fn.GoName + "Proc",
			ScratchExpr: "a.args",
			ScratchMax:  apiScratchWords,
			Params:      params,
			Return:      ret,
		}); err != nil {
			return nil, fmt.Errorf("%s: %w", fn.CName, err)
		}
	}

	return f.Bytes()
}

// EmitC returns the C introspection program whose output feeds EmitLayoutTest.
func (h *Headers) EmitC() ([]byte, error) {
	structs := make([]puregogen.ProbeStruct, 0, len(h.orderedNames))
	for _, n := range h.orderedNames {
		ps := puregogen.ProbeStruct{CName: n}
		if _, isUnion := unionBodies[n]; !isUnion {
			for _, decl := range splitFields(h.structBodies[n]) {
				field, err := parseField(decl)
				if err != nil {
					return nil, fmt.Errorf("%s: %w", n, err)
				}
				ps.Fields = append(ps.Fields, field.name)
			}
		}
		structs = append(structs, ps)
	}
	return puregogen.EmitCProbe([]string{"<vulkan/vulkan.h>"}, structs), nil
}

// EmitLayoutTest parses the output of the EmitC program and returns the gofmt-formatted
// contents of vk_abi_layout.go.
func (h *Headers) EmitLayoutTest(dump string) ([]byte, error) {
	probe, err := puregogen.ParseCProbeDump(dump)
	if err != nil {
		return nil, err
	}

	f := codegen.NewFile("vulkan", genHint)
	f.SetBuildTag(buildTagExpr)
	f.HeaderComment(
		"clang's sizeof/offsetof for the same header the struct mirrors came from. The layout",
		"test compares the Go mirrors against these, so a mirror mistake fails a test instead of",
		"corrupting driver memory.",
	)

	f.Func(codegen.FuncSpec{Name: "abiSizes", Return: "map[string]int"}, func() {
		f.P("return map[string]int{")
		for _, n := range h.orderedNames {
			f.P(fmt.Sprintf("%q", n), ": ", probe.Sizes[n], ",")
		}
		f.P("}")
	})

	f.Func(codegen.FuncSpec{Name: "abiAlignments", Return: "map[string]int"}, func() {
		f.P("return map[string]int{")
		for _, n := range h.orderedNames {
			f.P(fmt.Sprintf("%q", n), ": ", probe.Aligns[n], ",")
		}
		f.P("}")
	})

	type layoutMember struct {
		cName, goField string
		offset         int
	}
	fieldsByStruct := make(map[string][]layoutMember, len(h.orderedNames))
	for _, n := range h.orderedNames {
		if _, isUnion := unionBodies[n]; isUnion {
			continue
		}
		entries := probe.Offsets[n]
		for _, decl := range splitFields(h.structBodies[n]) {
			field, err := parseField(decl)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", n, err)
			}
			if off, ok := entries[field.name]; ok {
				goField := strings.ToUpper(field.name[:1]) + field.name[1:]
				fieldsByStruct[n] = append(fieldsByStruct[n], layoutMember{
					cName:   field.name,
					goField: goField,
					offset:  off,
				})
			}
		}
	}

	f.Comment("abiFields maps each mirrored struct to its C members and their offsets.")
	f.Func(codegen.FuncSpec{Name: "abiFields", Return: "map[string][]abiField"}, func() {
		f.P("return map[string][]abiField{")
		for _, n := range h.orderedNames {
			if _, isUnion := unionBodies[n]; isUnion {
				continue
			}
			f.P(fmt.Sprintf("%q", n), ": {")
			for _, m := range fieldsByStruct[n] {
				f.P("{cName: ", fmt.Sprintf("%q", m.cName), ", fieldName: ", fmt.Sprintf("%q", m.goField), ", offset: ", m.offset, "},")
			}
			f.P("},")
		}
		f.P("}")
	})

	f.Func(codegen.FuncSpec{Name: "abiSamples", Return: "map[string]any"}, func() {
		f.P("return map[string]any{")
		for _, n := range h.orderedNames {
			f.P(fmt.Sprintf("%q", n), ": ", goStructName(n), "{},")
		}
		f.P("}")
	})

	return f.Bytes()
}
