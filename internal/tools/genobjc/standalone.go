package main

import (
	"fmt"
	"strings"

	"github.com/masterkeysrd/kite/internal/tools/codegen"
)

// Standalone wrappers use objc.Send's native return ABI, including amd64 stret.
func renderStandalone(f *codegen.File, spec *parsedObjCSpec) ([]byte, error) {
	if len(spec.Trampolines) != 0 {
		return nil, fmt.Errorf("standalone: explicit trampolines require Foundation")
	}
	for _, imp := range spec.Imports {
		if imp.path != objcImportPath && imp.path != "github.com/ebitengine/purego" {
			return nil, fmt.Errorf("standalone: unsupported import %q", imp.path)
		}
	}

	for _, w := range spec.Wrappers {
		if w.HasID || w.HasPtr || w.FromID || w.FromPtr || w.Retain || w.Release {
			return nil, fmt.Errorf("standalone: %s requires explicit methods", w.Name)
		}
		if w.Doc != "" {
			f.Comment(w.Doc)
		}
		f.Struct(w.Name, func(s *codegen.Struct) {
			s.Field("id", f.Qual(objcImportPath, "ID"))
		})
	}

	for _, w := range spec.Wrappers {
		for _, m := range w.Methods {
			if err := standaloneMethod(f, w.Name, m, spec.WrapperNames); err != nil {
				return nil, fmt.Errorf("%s.%s: %w", w.Name, m.Name, err)
			}
		}
	}

	return f.Bytes()
}

func standaloneMethod(f *codegen.File, name string, m methodSpec, wrappers map[string]bool) error {
	if m.ReturnType == "string" || len(m.IDArgs) != 0 || m.ForceTrampoline {
		return fmt.Errorf("standalone: use a native signature without bridges or trampolines")
	}

	recv := receiverVar(name)
	args := []string{m.SelectorVar}
	for _, p := range m.Params {
		typ := fmt.Sprint(p.Type)
		if typ == "string" {
			return fmt.Errorf("standalone: use objc.ID for NSString")
		}
		arg := p.Name
		if wrappers[typ] {
			arg += ".id"
		}
		args = append(args, arg)
	}

	if m.Doc != "" {
		f.Comment(m.Doc)
	}
	f.Func(codegen.FuncSpec{
		Receiver: recv + " " + name,
		Name:     m.Name,
		Params:   m.Params,
		Return:   m.ReturnType,
	}, func() {
		params := strings.Join(args, ", ")
		switch {
		case m.ReturnType == "":
			f.P(recv, ".id.Send(", params, ")")
		case wrappers[m.ReturnType]:
			f.P("return ", m.ReturnType, "{id: objc.Send[objc.ID](", recv, ".id, ", params, ")}")
		default:
			f.P("return objc.Send[", m.ReturnType, "](", recv, ".id, ", params, ")")
		}
	})

	return nil
}
