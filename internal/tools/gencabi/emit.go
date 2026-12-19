package main

import (
	"fmt"
	"sort"
	"strings"
	"unicode"

	"github.com/masterkeysrd/kite/internal/tools/codegen"
	"github.com/masterkeysrd/kite/internal/tools/puregogen"
)

const puregoImportPath = "github.com/ebitengine/purego"

func renderCABI(spec *parsedCABISpec, buildTag, hint string) ([]byte, error) {
	f := codegen.NewFile(spec.PkgName, hint)
	if buildTag != "" {
		f.SetBuildTag(buildTag)
	}

	f.Import("fmt")
	f.Import(puregoImportPath)

	needsDeref := false
	for _, lib := range spec.Libs {
		for _, sym := range lib.Symbols {
			if sym.Kind == bindDeref {
				needsDeref = true
			}
		}
	}
	if needsDeref {
		f.Import("unsafe")
	}

	for _, imp := range collectSpecImports(spec) {
		if imp.alias != "" {
			f.ImportAs(imp.alias, imp.path)
		} else {
			f.Import(imp.path)
		}
	}

	for _, lib := range spec.Libs {
		f.Struct(lib.StructName, func(s *codegen.Struct) {
			s.Field("handle", "uintptr")
			for _, sym := range lib.Symbols {
				switch sym.Kind {
				case bindFunc:
					s.Field(sym.GoName, formatFuncType(sym))
				case bindSyscall:
					s.Field(syscallFieldName(sym.GoName), "uintptr")
				case bindAddr, bindDeref:
					s.Field(sym.GoName, "uintptr")
				}
			}
		})

		flagsExpr := formatFlagsExpr(lib.Flags)
		f.Func(codegen.FuncSpec{
			Receiver: "l *" + lib.StructName,
			Name:     "load",
			Return:   "error",
		}, func() {
			f.P("var handle uintptr")
			f.P("var err error")
			candParts := make([]string, len(lib.Candidates))
			for i, c := range lib.Candidates {
				candParts[i] = fmt.Sprintf("%q", c)
			}
			f.P("for _, name := range []string{", strings.Join(candParts, ", "), "} {")
			f.P("handle, err = ", f.Qual(puregoImportPath, "Dlopen"), "(name, ", flagsExpr, ")")
			f.P("if err == nil {")
			f.P("break")
			f.P("}")
			f.P("}")
			f.P("if err != nil {")
			f.P(`return fmt.Errorf("`, spec.PkgName, `: dlopen failed: %w", err)`)
			f.P("}")
			f.P("l.handle = handle")

			for _, sym := range lib.Symbols {
				emitBindSymbol(f, spec.PkgName, sym)
			}
			f.P("return nil")
		})

		for _, sym := range lib.Symbols {
			if sym.Kind != bindSyscall {
				continue
			}
			pgParams := make([]puregogen.Param, 0, len(sym.Params))
			for _, p := range sym.Params {
				pgParams = append(pgParams, puregogen.Param{Name: p.Name, Type: fmt.Sprint(p.Type)})
			}
			if err := puregogen.EmitSyscallWrapper(f, puregogen.Func{
				Doc:      sym.Doc,
				Receiver: "l *" + lib.StructName,
				Name:     sym.GoName,
				ProcExpr: "l." + syscallFieldName(sym.GoName),
				Backend:  puregogen.BackendPurego,
				Params:   pgParams,
				Return:   puregogen.Return{Type: sym.ReturnType},
			}); err != nil {
				return nil, fmt.Errorf("%s.%s: %w", lib.Name, sym.GoName, err)
			}
		}
	}

	return f.Bytes()
}

func emitBindSymbol(f *codegen.File, pkgName string, sym symbolSpec) {
	f.P("{")
	f.P("addr, err := ", f.Qual(puregoImportPath, "Dlsym"), "(handle, ", fmt.Sprintf("%q", sym.CName), ")")
	if sym.Optional {
		f.P("if err == nil && addr != 0 {")
		emitAssignSymbol(f, pkgName, sym)
		f.P("}")
	} else {
		f.P("if err != nil || addr == 0 {")
		f.P(`return fmt.Errorf("`, pkgName, `: symbol `, sym.CName, ` unavailable: %w", err)`)
		f.P("}")
		emitAssignSymbol(f, pkgName, sym)
	}
	f.P("}")
}

func emitAssignSymbol(f *codegen.File, pkgName string, sym symbolSpec) {
	switch sym.Kind {
	case bindFunc:
		puregogen.EmitRegisterFuncBinding(f, "l."+sym.GoName, "addr")
	case bindSyscall:
		f.P("l.", syscallFieldName(sym.GoName), " = addr")
	case bindAddr:
		f.P("l.", sym.GoName, " = addr")
	case bindDeref:
		f.P("val := *(**uintptr)(unsafe.Pointer(&addr))")
		if !sym.Optional {
			f.P("if val == nil || *val == 0 {")
			f.P(`return fmt.Errorf("`, pkgName, `: nil global symbol `, sym.CName, `")`)
			f.P("}")
			f.P("l.", sym.GoName, " = *val")
		} else {
			f.P("if val != nil {")
			f.P("l.", sym.GoName, " = *val")
			f.P("}")
		}
	}
}

func syscallFieldName(goName string) string {
	runes := []rune(goName)
	if len(runes) == 0 {
		return "sym"
	}
	runes[0] = unicode.ToUpper(runes[0])
	return "sym" + string(runes)
}

func formatFlagsExpr(raw string) string {
	parts := strings.Split(raw, "|")
	for i, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" && !strings.Contains(p, ".") {
			p = "purego." + p
		}
		parts[i] = p
	}
	return strings.Join(parts, "|")
}

func formatFuncType(sym symbolSpec) string {
	var b strings.Builder
	b.WriteString("func(")
	for i, p := range sym.Params {
		if sym.Wrap {
			b.WriteByte('\n')
		} else if i > 0 {
			b.WriteString(", ")
		}
		if p.Name != "" {
			b.WriteString(p.Name)
			b.WriteByte(' ')
		}
		_, _ = fmt.Fprint(&b, p.Type)
		if sym.Wrap {
			b.WriteByte(',')
		}
	}
	if sym.Wrap {
		b.WriteByte('\n')
	}
	b.WriteByte(')')
	if sym.ReturnType != "" {
		b.WriteByte(' ')
		b.WriteString(sym.ReturnType)
	}

	return b.String()
}

func collectSpecImports(spec *parsedCABISpec) []importSpec {
	needed := make(map[string]bool)
	scan := func(typ string) {
		for pkg := range spec.Imports {
			if strings.Contains(typ, pkg+".") {
				needed[pkg] = true
			}
		}
	}
	for _, lib := range spec.Libs {
		for _, sym := range lib.Symbols {
			for _, p := range sym.Params {
				scan(fmt.Sprint(p.Type))
			}
			scan(sym.ReturnType)
		}
	}
	var out []importSpec
	for pkg := range needed {
		if pkg == "fmt" || pkg == "purego" {
			continue
		}
		out = append(out, spec.Imports[pkg])
	}
	sort.Slice(out, func(i, j int) bool { return out[i].path < out[j].path })
	return out
}
