package main

import (
	"encoding/hex"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/masterkeysrd/kite/internal/tools/codegen"
)

type parsedGUID struct {
	Raw   string
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

type methodSpec struct {
	Name       string
	Comment    string
	WrapName   string
	WrapOp     string
	Params     []codegen.Param
	ReturnType string
}

type ifaceSpec struct {
	Name       string
	Doc        string
	Parent     string // embedded interface name (e.g. "iUnknown", "idxgiObject")
	IID        *parsedGUID
	IIDName    string
	WantSlots  int // > 0 to assert exact total vtable slot count
	VTableOnly bool
	Methods    []methodSpec
}

type importSpec struct {
	alias string
	path  string
	pkg   string
}

type parsedCOMSpec struct {
	PkgName    string
	Interfaces []ifaceSpec
	Imports    map[string]importSpec
}

func parseSpecFile(pkgDir, specFile string) (*parsedCOMSpec, error) {
	path := filepath.Join(pkgDir, specFile)
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}

	imports := make(map[string]importSpec)
	for _, imp := range file.Imports {
		impPath, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			continue
		}
		var alias string
		if imp.Name != nil {
			alias = imp.Name.Name
		}
		if alias == "_" || alias == "." {
			continue
		}
		pkg := alias
		if pkg == "" {
			pkg = impPath
			if idx := strings.LastIndex(pkg, "/"); idx >= 0 {
				pkg = pkg[idx+1:]
			}
		}
		imports[pkg] = importSpec{alias: alias, path: impPath, pkg: pkg}
	}

	var ifaces []ifaceSpec
	for _, decl := range file.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.TYPE {
			continue
		}
		for _, s := range gd.Specs {
			ts, ok := s.(*ast.TypeSpec)
			if !ok {
				continue
			}
			it, ok := ts.Type.(*ast.InterfaceType)
			if !ok {
				continue
			}
			rawDoc := ts.Doc
			if rawDoc == nil && len(gd.Specs) == 1 {
				rawDoc = gd.Doc
			}
			iface, err := parseInterface(fset, ts.Name.Name, rawDoc, it)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", ts.Name.Name, err)
			}
			ifaces = append(ifaces, iface)
		}
	}
	if len(ifaces) == 0 {
		return nil, fmt.Errorf("no interface declarations found in %s", path)
	}

	if err := validateSlots(ifaces); err != nil {
		return nil, err
	}

	return &parsedCOMSpec{
		PkgName:    file.Name.Name,
		Interfaces: ifaces,
		Imports:    imports,
	}, nil
}

func parseInterface(fset *token.FileSet, name string, doc *ast.CommentGroup, it *ast.InterfaceType) (ifaceSpec, error) {
	spec := ifaceSpec{Name: name}

	if doc != nil {
		var docLines []string
		for _, c := range doc.List {
			text := strings.TrimSpace(strings.TrimPrefix(c.Text, "//"))
			switch {
			case strings.HasPrefix(text, "gencom:iid-name "):
				spec.IIDName = strings.TrimSpace(strings.TrimPrefix(text, "gencom:iid-name "))
			case strings.HasPrefix(text, "gencom:iid "):
				raw := strings.TrimSpace(strings.TrimPrefix(text, "gencom:iid "))
				g, err := parseGUID(raw)
				if err != nil {
					return spec, err
				}
				spec.IID = &g
			case strings.HasPrefix(text, "gencom:slots "):
				nStr := strings.TrimSpace(strings.TrimPrefix(text, "gencom:slots "))
				n, err := strconv.Atoi(nStr)
				if err != nil || n < 3 {
					return spec, fmt.Errorf("invalid gencom:slots %q", nStr)
				}
				spec.WantSlots = n
			case text == "gencom:vtable-only":
				spec.VTableOnly = true
			default:
				docLines = append(docLines, text)
			}
		}
		spec.Doc = strings.TrimSpace(strings.Join(docLines, "\n"))
	}

	if spec.IID != nil && spec.IIDName == "" {
		spec.IIDName = defaultIIDName(name)
	}

	if it.Methods == nil {
		return spec, nil
	}

	for _, field := range it.Methods.List {
		// Embedded parent interface (e.g. iUnknown, idxgiObject).
		if len(field.Names) == 0 {
			ident, ok := field.Type.(*ast.Ident)
			if !ok {
				return spec, fmt.Errorf("unsupported embedded type %q (expected local interface name)", codegen.FormatExpr(fset, field.Type))
			}
			if spec.Parent != "" {
				return spec, fmt.Errorf("multiple embedded parent interfaces (%s, %s)", spec.Parent, ident.Name)
			}
			spec.Parent = ident.Name
			continue
		}

		ft, ok := field.Type.(*ast.FuncType)
		if !ok {
			return spec, fmt.Errorf("unexpected non-method member %s", field.Names[0].Name)
		}
		ms, err := parseMethod(fset, field.Names[0].Name, field.Doc, field.Comment, ft)
		if err != nil {
			return spec, fmt.Errorf("method %s: %w", field.Names[0].Name, err)
		}
		spec.Methods = append(spec.Methods, ms)
	}

	return spec, nil
}

func parseMethod(fset *token.FileSet, name string, doc, lineComment *ast.CommentGroup, ft *ast.FuncType) (methodSpec, error) {
	ms := methodSpec{Name: name}

	if doc != nil {
		var notes []string
		for _, c := range doc.List {
			text := strings.TrimSpace(strings.TrimPrefix(c.Text, "//"))
			if rest, ok := strings.CutPrefix(text, "gencom:wrap "); ok {
				parts := strings.Fields(rest)
				if len(parts) == 0 {
					return ms, fmt.Errorf("empty gencom:wrap directive")
				}
				ms.WrapName = parts[0]
				if len(parts) > 1 {
					ms.WrapOp = strings.Join(parts[1:], " ")
				}
				continue
			}
			notes = append(notes, text)
		}
		ms.Comment = strings.TrimSpace(strings.Join(notes, " "))
	}
	if ms.Comment == "" && lineComment != nil {
		ms.Comment = strings.TrimSpace(lineComment.Text())
	}

	if ft.Params != nil {
		for _, p := range ft.Params.List {
			typStr := codegen.FormatExpr(fset, p.Type)
			if len(p.Names) == 0 {
				return ms, fmt.Errorf("wrapped method parameters must be named")
			}
			for _, ident := range p.Names {
				ms.Params = append(ms.Params, codegen.Param{Name: ident.Name, Type: typStr})
			}
		}
	}

	if ft.Results != nil && len(ft.Results.List) > 0 {
		if len(ft.Results.List) != 1 || len(ft.Results.List[0].Names) > 1 {
			return ms, fmt.Errorf("gencom:wrap supports at most one return value")
		}
		ms.ReturnType = codegen.FormatExpr(fset, ft.Results.List[0].Type)
	}

	return ms, nil
}

func validateSlots(ifaces []ifaceSpec) error {
	slotCounts := map[string]int{
		"iUnknown": 3, // QueryInterface, AddRef, Release
	}
	for _, iface := range ifaces {
		if iface.Name == "iUnknown" {
			return fmt.Errorf("iUnknown is built in and should not be redeclared in com_spec.go")
		}
		parent := iface.Parent
		if parent == "" {
			return fmt.Errorf("%s must embed iUnknown or another COM interface declared earlier", iface.Name)
		}
		base, ok := slotCounts[parent]
		if !ok {
			return fmt.Errorf("%s embeds unknown or later-declared parent interface %q", iface.Name, parent)
		}
		total := base + len(iface.Methods)
		if iface.WantSlots > 0 && total != iface.WantSlots {
			return fmt.Errorf("%s has %d vtable slots (parent %s=%d + %d methods), want gencom:slots=%d",
				iface.Name, total, parent, base, len(iface.Methods), iface.WantSlots)
		}
		slotCounts[iface.Name] = total
	}
	return nil
}

// defaultIIDName converts "iDWriteFactory5" -> "iidIDWriteFactory5" and "idxgiDevice" -> "iidIDXGIDevice".
func defaultIIDName(ifaceName string) string {
	if ifaceName == "" {
		return "iid"
	}
	if strings.HasPrefix(ifaceName, "i") && len(ifaceName) > 1 {
		return "iidI" + ifaceName[1:]
	}
	return "iid" + strings.ToUpper(ifaceName[:1]) + ifaceName[1:]
}

// parseGUID parses a canonical UUID string like "b859ee5a-d838-4b5b-a2e8-1adc7d93db48"
// (optionally wrapped in "{...}") into Windows GUID fields.
func parseGUID(raw string) (parsedGUID, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "{")
	s = strings.TrimSuffix(s, "}")
	parts := strings.Split(s, "-")
	if len(parts) != 5 || len(parts[0]) != 8 || len(parts[1]) != 4 || len(parts[2]) != 4 || len(parts[3]) != 4 || len(parts[4]) != 12 {
		return parsedGUID{}, fmt.Errorf("invalid GUID %q (expected xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx)", raw)
	}
	d1, err := strconv.ParseUint(parts[0], 16, 32)
	if err != nil {
		return parsedGUID{}, fmt.Errorf("invalid GUID Data1 in %q: %w", raw, err)
	}
	d2, err := strconv.ParseUint(parts[1], 16, 16)
	if err != nil {
		return parsedGUID{}, fmt.Errorf("invalid GUID Data2 in %q: %w", raw, err)
	}
	d3, err := strconv.ParseUint(parts[2], 16, 16)
	if err != nil {
		return parsedGUID{}, fmt.Errorf("invalid GUID Data3 in %q: %w", raw, err)
	}
	d4Bytes, err := hex.DecodeString(parts[3] + parts[4])
	if err != nil || len(d4Bytes) != 8 {
		return parsedGUID{}, fmt.Errorf("invalid GUID Data4 in %q: %w", raw, err)
	}
	var d4 [8]byte
	copy(d4[:], d4Bytes)
	return parsedGUID{
		Raw:   strings.ToLower(s),
		Data1: uint32(d1),
		Data2: uint16(d2),
		Data3: uint16(d3),
		Data4: d4,
	}, nil
}
