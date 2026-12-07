package main

import (
	"fmt"
	"strings"

	"github.com/masterkeysrd/kite/internal/tools/codegen"
	"github.com/masterkeysrd/kite/internal/tools/puregogen"
)

func renderCOM(spec *parsedCOMSpec, buildTag, hint string) ([]byte, error) {
	f := codegen.NewFile(spec.PkgName, hint)
	if buildTag != "" {
		f.SetBuildTag(buildTag)
	}

	// Standard COM primitives (guid, hresult, iUnknown, releaseCOM, queryInterface).
	f.Import("fmt")
	f.Import("syscall")
	f.Import("unsafe")

	// Register any extra imports referenced by wrapped method parameter/return types.
	for _, imp := range collectSpecImports(spec) {
		if imp.alias != "" {
			f.ImportAs(imp.alias, imp.path)
		} else {
			f.Import(imp.path)
		}
	}

	f.Struct("guid", func(s *codegen.Struct) {
		s.Field("Data1", "uint32")
		s.Field("Data2", "uint16")
		s.Field("Data3", "uint16")
		s.Field("Data4", "[8]byte")
	})

	// Emit IID variables when any interface specifies //gencom:iid.
	hasIID := false
	for _, iface := range spec.Interfaces {
		if iface.IID != nil {
			hasIID = true
			break
		}
	}
	if hasIID {
		f.P("var (")
		for _, iface := range spec.Interfaces {
			if iface.IID == nil {
				continue
			}
			g := iface.IID
			f.Comment(fmt.Sprintf("{%s}", g.Raw))
			f.P(iface.IIDName, " = guid{",
				fmt.Sprintf("0x%08x, 0x%04x, 0x%04x, [8]byte{0x%02x, 0x%02x, 0x%02x, 0x%02x, 0x%02x, 0x%02x, 0x%02x, 0x%02x}",
					g.Data1, g.Data2, g.Data3,
					g.Data4[0], g.Data4[1], g.Data4[2], g.Data4[3],
					g.Data4[4], g.Data4[5], g.Data4[6], g.Data4[7]),
				"}")
		}
		f.P(")")
		f.P()
	}

	f.P("type hresult uint32")
	f.P()

	f.Func(codegen.FuncSpec{
		Receiver: "hr hresult",
		Name:     "failed",
		Return:   "bool",
	}, func() {
		f.P("return int32(hr) < 0")
	})

	f.Func(codegen.FuncSpec{
		Name: "hrError",
		Params: []codegen.Param{
			{Name: "op", Type: "string"},
			{Name: "hr", Type: "hresult"},
		},
		Return: "error",
	}, func() {
		f.P("if !hr.failed() {")
		f.P("return nil")
		f.P("}")
		f.P(`return fmt.Errorf("`, spec.PkgName, `: %s failed: HRESULT 0x%08x", op, uint32(hr))`)
	})

	f.Struct("iUnknown", func(s *codegen.Struct) {
		s.Field("vtbl", "*iUnknownVTable")
	})

	f.Struct("iUnknownVTable", func(s *codegen.Struct) {
		f.P("QueryInterface uintptr // 0")
		f.P("AddRef uintptr // 1")
		f.P("Release uintptr // 2")
	})

	f.P("func releaseCOM[T any](p **T) {")
	f.P("if p == nil || *p == nil {")
	f.P("return")
	f.P("}")
	f.P("unk := (*iUnknown)(unsafe.Pointer(*p))")
	f.P("*p = nil")
	f.P("syscall.SyscallN(unk.vtbl.Release, uintptr(unsafe.Pointer(unk)))")
	f.P("}")
	f.P()

	f.P("func queryInterface[T any](obj unsafe.Pointer, iid *guid) (*T, hresult) {")
	f.P("if obj == nil {")
	f.P("return nil, 0x80004003 // E_POINTER")
	f.P("}")
	f.P("unk := (*iUnknown)(obj)")
	f.P("var out *T")
	f.P("r1, _, _ := syscall.SyscallN(unk.vtbl.QueryInterface, uintptr(obj), uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out)))")
	f.P("hr := hresult(uint32(r1))")
	f.P("if hr.failed() {")
	f.P("return nil, hr")
	f.P("}")
	f.P("return out, hr")
	f.P("}")
	f.P()

	slotCounts := map[string]int{"iUnknown": 3}

	for _, iface := range spec.Interfaces {
		baseSlot := slotCounts[iface.Parent]
		slotCounts[iface.Name] = baseSlot + len(iface.Methods)

		if !iface.VTableOnly {
			f.Struct(iface.Name, func(s *codegen.Struct) {
				s.Field("vtbl", "*"+iface.Name+"VTable")
			})
		}

		if iface.Doc != "" {
			f.Comment(iface.Doc)
		}
		f.Struct(iface.Name+"VTable", func(s *codegen.Struct) {
			s.Embed(iface.Parent + "VTable")
			for i, m := range iface.Methods {
				slot := baseSlot + i
				if m.Comment != "" {
					f.P(m.Name, " uintptr // ", slot, ": ", m.Comment)
				} else {
					f.P(m.Name, " uintptr // ", slot)
				}
			}
		})

		if iface.VTableOnly {
			continue
		}

		for _, m := range iface.Methods {
			if m.WrapName == "" {
				continue
			}
			if err := emitWrappedCOMMethod(f, iface, m); err != nil {
				return nil, fmt.Errorf("%s.%s: %w", iface.Name, m.Name, err)
			}
		}
	}

	return f.Bytes()
}

func emitWrappedCOMMethod(f *codegen.File, iface ifaceSpec, m methodSpec) error {
	params := make([]puregogen.Param, 0, len(m.Params)+1)
	params = append(params, puregogen.Param{Name: "self", Type: "*" + iface.Name})
	for _, p := range m.Params {
		params = append(params, puregogen.Param{Name: p.Name, Type: fmt.Sprint(p.Type)})
	}

	// Build argument list using puregogen's Rule-4-safe conversion rules.
	// Note: Receiver "self" is passed as arg 0 (COM `this` pointer) and excluded from the Go param list.
	goParams := make([]codegen.Param, 0, len(m.Params))
	callArgs := make([]string, 0, len(m.Params)+1)
	callArgs = append(callArgs, "uintptr(unsafe.Pointer(self))")
	for _, p := range m.Params {
		typStr := fmt.Sprint(p.Type)
		conv, _, err := puregogen.ArgToUintptr(p.Name, typStr)
		if err != nil {
			return err
		}
		goParams = append(goParams, codegen.Param{Name: p.Name, Type: typStr})
		callArgs = append(callArgs, conv)
	}

	var retExpr string
	switch m.ReturnType {
	case "":
		// void
	case "error":
		op := m.WrapOp
		if op == "" {
			op = iface.Name + "::" + m.Name
		}
		retExpr = fmt.Sprintf("hrError(%q, hresult(uint32(r)))", op)
	case "hresult":
		retExpr = "hresult(uint32(r))"
	default:
		var err error
		retExpr, err = puregogen.DefaultReturnExpr(m.ReturnType)
		if err != nil {
			return err
		}
	}

	f.Func(codegen.FuncSpec{
		Receiver: "self *" + iface.Name,
		Name:     m.WrapName,
		Params:   goParams,
		Return:   m.ReturnType,
	}, func() {
		syscallCall := fmt.Sprintf("syscall.SyscallN(self.vtbl.%s, %s)", m.Name, strings.Join(callArgs, ", "))
		if m.ReturnType != "" {
			f.P("r, _, _ := ", syscallCall)
			f.P("return ", retExpr)
		} else {
			f.P(syscallCall)
		}
	})
	return nil
}

func collectSpecImports(spec *parsedCOMSpec) []importSpec {
	needed := make(map[string]bool)
	for _, iface := range spec.Interfaces {
		for _, m := range iface.Methods {
			if m.WrapName == "" {
				continue
			}
			for _, p := range m.Params {
				typStr := fmt.Sprint(p.Type)
				for pkg := range spec.Imports {
					if strings.Contains(typStr, pkg+".") {
						needed[pkg] = true
					}
				}
			}
			for pkg := range spec.Imports {
				if strings.Contains(m.ReturnType, pkg+".") {
					needed[pkg] = true
				}
			}
		}
	}
	var out []importSpec
	for pkg := range needed {
		if pkg == "fmt" || pkg == "syscall" || pkg == "unsafe" {
			continue
		}
		out = append(out, spec.Imports[pkg])
	}
	return out
}
