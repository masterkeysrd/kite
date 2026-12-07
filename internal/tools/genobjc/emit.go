package main

import (
	"fmt"
	"sort"
	"strings"
	"unicode"

	"github.com/masterkeysrd/kite/internal/tools/codegen"
)

const (
	objcImportPath       = "github.com/ebitengine/purego/objc"
	foundationImportPath = "github.com/masterkeysrd/kite/internal/darwin/foundation"
)

type resolvedTrampoline struct {
	VarName    string
	Params     []codegen.Param // includes leading objc.ID, objc.SEL
	ReturnType string
	Stret      bool
}

func renderObjC(spec *parsedObjCSpec, buildTag, hint string) ([]byte, error) {
	isFoundation := spec.PkgName == "foundation"
	f := codegen.NewFile(spec.PkgName, hint)
	if buildTag != "" {
		f.SetBuildTag(buildTag)
	}
	if isFoundation {
		f.SetSelfImport(foundationImportPath)
	}

	// Collect and deduplicate selectors (VarName -> selector string).
	selByVar := make(map[string]string)
	for _, es := range spec.ExtraSelectors {
		if prev, exists := selByVar[es.VarName]; exists && prev != es.Selector {
			return nil, fmt.Errorf("selector var %s mapped to both %q and %q", es.VarName, prev, es.Selector)
		}
		selByVar[es.VarName] = es.Selector
	}
	for _, w := range spec.Wrappers {
		for _, m := range w.Methods {
			if prev, exists := selByVar[m.SelectorVar]; exists && prev != m.Selector {
				return nil, fmt.Errorf("selector var %s mapped to both %q and %q", m.SelectorVar, prev, m.Selector)
			}
			selByVar[m.SelectorVar] = m.Selector
		}
	}

	// Collect all trampolines (explicit + auto-generated for float/struct methods).
	trampsBySig := make(map[string]string) // signature key -> varName
	var trampolines []resolvedTrampoline
	addTrampoline := func(tr resolvedTrampoline) {
		trampolines = append(trampolines, tr)
	}

	for _, tr := range spec.Trampolines {
		addTrampoline(resolvedTrampoline{
			VarName:    tr.VarName,
			Params:     tr.Params,
			ReturnType: tr.ReturnType,
			Stret:      tr.Stret,
		})
	}

	methodTramp := make(map[string]string) // "Wrapper.Method" -> trampoline varName
	for _, w := range spec.Wrappers {
		for _, m := range w.Methods {
			if !needsTrampoline(m, spec.WrapperNames) {
				continue
			}
			params := make([]codegen.Param, 0, len(m.Params)+2)
			params = append(params,
				codegen.Param{Type: "objc.ID"},
				codegen.Param{Type: "objc.SEL"},
			)
			for _, p := range m.Params {
				params = append(params, codegen.Param{Type: trampType(fmt.Sprint(p.Type), spec.WrapperNames)})
			}
			retType := trampType(m.ReturnType, spec.WrapperNames)
			key := trampolineSigKey(params, retType, m.Stret)
			varName, exists := trampsBySig[key]
			if !exists {
				varName = "msg" + w.Name + m.Name
				trampsBySig[key] = varName
				addTrampoline(resolvedTrampoline{
					VarName:    varName,
					Params:     params,
					ReturnType: retType,
					Stret:      m.Stret,
				})
			}
			methodTramp[w.Name+"."+m.Name] = varName
		}
	}

	// Register extra spec imports referenced by trampolines or wrapper methods.
	for _, imp := range collectSpecImports(spec, trampolines) {
		if imp.alias != "" {
			f.ImportAs(imp.alias, imp.path)
		} else {
			f.Import(imp.path)
		}
	}

	// Emit class lookup table + loadClasses() helper when //genobjc:classes is declared.
	if len(spec.Classes) > 0 {
		f.P("var (")
		for _, c := range spec.Classes {
			f.P(c.VarName, " ", f.Qual(objcImportPath, "ID"))
		}
		f.P(")")
		f.P()

		f.Func(codegen.FuncSpec{Name: "loadClasses"}, func() {
			for _, c := range spec.Classes {
				f.P(c.VarName, " = ", f.Qual(objcImportPath, "ID"), "(", f.Qual(objcImportPath, "GetClass"), "(", fmt.Sprintf("%q", c.ClassName), "))")
			}
		})
	}

	// Emit selector table.
	if len(selByVar) > 0 {
		selNames := make([]string, 0, len(selByVar))
		for name := range selByVar {
			selNames = append(selNames, name)
		}
		sort.Strings(selNames)

		f.P("var (")
		for _, name := range selNames {
			f.P(name, " = ", f.Qual(objcImportPath, "RegisterName"), "(", fmt.Sprintf("%q", selByVar[name]), ")")
		}
		f.P(")")
		f.P()
	}

	// Emit msgSend trampolines + init() registration.
	if len(trampolines) > 0 {
		f.Import(objcImportPath)
		f.P("var (")
		for _, tr := range trampolines {
			f.P(tr.VarName, " ", formatFuncType(tr.Params, tr.ReturnType))
		}
		f.P(")")
		f.P()

		f.Func(codegen.FuncSpec{Name: "init"}, func() {
			for _, tr := range trampolines {
				regFn := "RegisterMsgSend"
				if tr.Stret {
					regFn = "RegisterMsgSendStret"
				}
				f.P(f.Qual(foundationImportPath, regFn), "(&", tr.VarName, ")")
			}
		})
	}

	// Emit wrapper structs + methods.
	for _, w := range spec.Wrappers {
		recv := receiverVar(w.Name)

		if w.FromID {
			f.Func(codegen.FuncSpec{
				Name:   w.Name + "FromID",
				Params: []codegen.Param{{Name: "id", Type: f.Qual(objcImportPath, "ID")}},
				Return: w.Name,
			}, func() {
				f.P("return ", w.Name, "{id}")
			})
		}
		if w.FromPtr {
			f.Func(codegen.FuncSpec{
				Name:   w.Name + "FromPtr",
				Params: []codegen.Param{{Name: "ptr", Type: "uintptr"}},
				Return: w.Name,
			}, func() {
				f.P("return ", w.Name, "{", f.Qual(objcImportPath, "ID"), "(ptr)}")
			})
		}

		if w.Doc != "" {
			f.Comment(w.Doc)
		}
		f.Struct(w.Name, func(s *codegen.Struct) {
			s.Field("id", f.Qual(objcImportPath, "ID"))
		})

		if !w.NoIsNil {
			f.Func(codegen.FuncSpec{
				Receiver: recv + " " + w.Name,
				Name:     "IsNil",
				Return:   "bool",
			}, func() {
				f.P("return ", recv, ".id == 0")
			})
		}
		if w.HasID {
			f.Func(codegen.FuncSpec{
				Receiver: recv + " " + w.Name,
				Name:     "ID",
				Return:   f.Qual(objcImportPath, "ID"),
			}, func() {
				f.P("return ", recv, ".id")
			})
		}
		if w.HasPtr {
			f.Func(codegen.FuncSpec{
				Receiver: recv + " " + w.Name,
				Name:     "Ptr",
				Return:   "uintptr",
			}, func() {
				f.P("return uintptr(", recv, ".id)")
			})
		}
		if w.Retain {
			f.Func(codegen.FuncSpec{
				Receiver: recv + " " + w.Name,
				Name:     "Retain",
				Return:   w.Name,
			}, func() {
				f.P("return ", w.Name, "{", f.Qual(foundationImportPath, "Retain"), "(", recv, ".id)}")
			})
		}
		if w.Release {
			f.Func(codegen.FuncSpec{
				Receiver: recv + " " + w.Name,
				Name:     "Release",
			}, func() {
				f.P(f.Qual(foundationImportPath, "Release"), "(", recv, ".id)")
			})
		}

		for _, m := range w.Methods {
			if err := emitWrapperMethod(f, w, recv, m, methodTramp[w.Name+"."+m.Name], spec.WrapperNames); err != nil {
				return nil, fmt.Errorf("%s.%s: %w", w.Name, m.Name, err)
			}
		}
	}

	return f.Bytes()
}

func emitWrapperMethod(f *codegen.File, w wrapperSpec, recv string, m methodSpec, trampVar string, wrappers map[string]bool) error {
	if m.Doc != "" {
		f.Comment(m.Doc)
	}

	if trampVar != "" {
		f.Func(codegen.FuncSpec{
			Receiver: recv + " " + w.Name,
			Name:     m.Name,
			Params:   m.Params,
			Return:   m.ReturnType,
		}, func() {
			args := make([]string, 0, len(m.Params)+2)
			args = append(args, recv+".id", m.SelectorVar)
			for _, p := range m.Params {
				typStr := fmt.Sprint(p.Type)
				if wrappers[typStr] {
					args = append(args, p.Name+".id")
				} else {
					args = append(args, p.Name)
				}
			}
			call := fmt.Sprintf("%s(%s)", trampVar, strings.Join(args, ", "))
			switch {
			case m.ReturnType == "":
				f.P(call)
			case wrappers[m.ReturnType]:
				f.P("return ", m.ReturnType, "{", call, "}")
			default:
				f.P("return ", call)
			}
		})
		return nil
	}

	if len(m.Params) > 5 {
		return fmt.Errorf("SendN supports up to 5 arguments (got %d); annotate with //genobjc:trampoline", len(m.Params))
	}

	f.Func(codegen.FuncSpec{
		Receiver: recv + " " + w.Name,
		Name:     m.Name,
		Params:   m.Params,
		Return:   m.ReturnType,
	}, func() {
		// Special zero-arg helpers: SendBool and SendPtr.
		if len(m.Params) == 0 && m.ReturnType == "bool" {
			f.P("return ", f.Qual(foundationImportPath, "SendBool"), "(", recv, ".id, ", m.SelectorVar, ")")
			return
		}
		if len(m.Params) == 0 && m.ReturnType == "unsafe.Pointer" {
			f.Import("unsafe")
			f.P("return ", f.Qual(foundationImportPath, "SendPtr"), "(", recv, ".id, ", m.SelectorVar, ")")
			return
		}

		sendName := fmt.Sprintf("Send%d", len(m.Params))
		sendArgs := make([]any, 0, 4+len(m.Params)*3)
		sendArgs = append(sendArgs, f.Qual(foundationImportPath, sendName), "(", recv, ".id, ", m.SelectorVar)
		for _, p := range m.Params {
			sendArgs = append(sendArgs, ", ")
			typStr := fmt.Sprint(p.Type)
			switch {
			case typStr == "string":
				sendArgs = append(sendArgs, "uintptr(", f.Qual(foundationImportPath, "NewString"), "(", p.Name, ").ID())")
			case m.IDArgs[p.Name]:
				sendArgs = append(sendArgs, "uintptr(", p.Name, ".ID())")
			case typStr == "bool":
				sendArgs = append(sendArgs, f.Qual(foundationImportPath, "BoolArg"), "(", p.Name, ")")
			case wrappers[typStr]:
				sendArgs = append(sendArgs, "uintptr(", p.Name, ".id)")
			case typStr == "uintptr":
				sendArgs = append(sendArgs, p.Name)
			case typStr == "unsafe.Pointer":
				f.Import("unsafe")
				sendArgs = append(sendArgs, "uintptr(", p.Name, ")")
			case strings.HasPrefix(typStr, "*"):
				f.Import("unsafe")
				sendArgs = append(sendArgs, "uintptr(unsafe.Pointer(", p.Name, "))")
			default:
				sendArgs = append(sendArgs, "uintptr(", p.Name, ")")
			}
		}
		sendArgs = append(sendArgs, ")")

		switch {
		case m.ReturnType == "":
			f.P(sendArgs...)
		case m.ReturnType == "string":
			line := append([]any{"return ", f.Qual(foundationImportPath, "StringFromID"), "("}, sendArgs...)
			line = append(line, ").GoString()")
			f.P(line...)
		case m.ReturnType == "objc.ID":
			f.Import(objcImportPath)
			f.P(append([]any{"return "}, sendArgs...)...)
		case wrappers[m.ReturnType]:
			line := append([]any{"return ", m.ReturnType, "{"}, sendArgs...)
			line = append(line, "}")
			f.P(line...)
		case m.ReturnType == "bool":
			line := append([]any{"return uint8("}, sendArgs...)
			line = append(line, ") != 0")
			f.P(line...)
		default:
			line := append([]any{"return ", m.ReturnType, "("}, sendArgs...)
			line = append(line, ")")
			f.P(line...)
		}
	})
	return nil
}

func needsTrampoline(m methodSpec, wrappers map[string]bool) bool {
	if m.ForceTrampoline || m.Stret || len(m.Params) > 5 {
		return true
	}
	if m.ReturnType != "" && !isSendScalar(m.ReturnType, wrappers, false) {
		return true
	}
	for _, p := range m.Params {
		if !isSendScalar(fmt.Sprint(p.Type), wrappers, m.IDArgs[p.Name]) {
			return true
		}
	}
	return false
}

// isSendScalar reports whether typ passes cleanly in a single uintptr register
// via foundation.Send0..Send5 (excluding floats and structs).
func isSendScalar(typ string, wrappers map[string]bool, isIDArg bool) bool {
	if isIDArg || wrappers[typ] {
		return true
	}
	switch typ {
	case "string", "bool", "int", "int8", "int16", "int32", "int64",
		"uint", "uint8", "uint16", "uint32", "uint64", "uintptr",
		"objc.ID", "objc.Class", "objc.SEL", "unsafe.Pointer":
		return true
	case "float32", "float64":
		return false
	}
	// Pointer types pass via uintptr(unsafe.Pointer(p)).
	if strings.HasPrefix(typ, "*") {
		return true
	}
	// Qualified types like foundation.Rect, foundation.Size, foundation.Point are structs.
	if strings.Contains(typ, ".") {
		return false
	}
	// Known local struct names like ClearColor / Region / NSRange should be marked
	// via //genobjc:trampoline if local; local integer enums (PixelFormat, LoadAction,
	// StorageMode, etc.) are scalar enums. For safety, if a local type ends with
	// "Color", "Rect", "Size", "Point", "Range", or "Region", treat it as a struct.
	for _, suffix := range []string{"Color", "Rect", "Size", "Point", "Range", "Region"} {
		if strings.HasSuffix(typ, suffix) {
			return false
		}
	}
	return true
}

func trampType(typ string, wrappers map[string]bool) string {
	if wrappers[typ] {
		return "objc.ID"
	}
	return typ
}

func trampolineSigKey(params []codegen.Param, ret string, stret bool) string {
	var b strings.Builder
	if stret {
		b.WriteString("stret:")
	}
	for i, p := range params {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(fmt.Sprint(p.Type))
	}
	b.WriteString("->")
	b.WriteString(ret)
	return b.String()
}

func formatFuncType(params []codegen.Param, ret string) string {
	var b strings.Builder
	b.WriteString("func(")
	for i, p := range params {
		if i > 0 {
			b.WriteString(", ")
		}
		if p.Name != "" {
			b.WriteString(p.Name)
			b.WriteByte(' ')
		}
		b.WriteString(fmt.Sprint(p.Type))
	}
	b.WriteByte(')')
	if ret != "" {
		b.WriteByte(' ')
		b.WriteString(ret)
	}
	return b.String()
}

func receiverVar(typeName string) string {
	runes := []rune(typeName)
	if len(runes) == 0 {
		return "v"
	}
	return string(unicode.ToLower(runes[0]))
}

func collectSpecImports(spec *parsedObjCSpec, tramps []resolvedTrampoline) []importSpec {
	needed := make(map[string]bool)
	scan := func(typ string) {
		for pkg := range spec.Imports {
			if strings.Contains(typ, pkg+".") {
				needed[pkg] = true
			}
		}
	}
	for _, tr := range tramps {
		for _, p := range tr.Params {
			scan(fmt.Sprint(p.Type))
		}
		scan(tr.ReturnType)
	}
	for _, w := range spec.Wrappers {
		for _, m := range w.Methods {
			for _, p := range m.Params {
				scan(fmt.Sprint(p.Type))
			}
			scan(m.ReturnType)
		}
	}
	var out []importSpec
	for pkg := range needed {
		if pkg == "objc" || pkg == "foundation" {
			continue
		}
		out = append(out, spec.Imports[pkg])
	}
	sort.Slice(out, func(i, j int) bool { return out[i].path < out[j].path })
	return out
}
