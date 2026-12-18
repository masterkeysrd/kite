package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	"github.com/masterkeysrd/kite/internal/tools/codegen"
)

type importSpec struct {
	alias string
	path  string
	pkg   string
}

type extraSelector struct {
	VarName  string
	Selector string
}

type classSpec struct {
	VarName   string
	ClassName string
}

type trampolineSpec struct {
	VarName    string
	Params     []codegen.Param
	ReturnType string
	Stret      bool
}

type methodSpec struct {
	Name            string
	Doc             string
	Selector        string
	SelectorVar     string
	Params          []codegen.Param
	IDArgs          map[string]bool
	ReturnType      string
	Stret           bool
	ForceTrampoline bool
}

type wrapperSpec struct {
	Name    string
	Doc     string
	NoIsNil bool
	HasID   bool
	HasPtr  bool
	FromID  bool
	FromPtr bool
	Retain  bool
	Release bool
	Methods []methodSpec
}

type parsedObjCSpec struct {
	Standalone     bool
	PkgName        string
	Imports        map[string]importSpec
	ExtraSelectors []extraSelector
	Classes        []classSpec
	Trampolines    []trampolineSpec
	Wrappers       []wrapperSpec
	WrapperNames   map[string]bool
}

func parseSpecFile(pkgDir, specFile string) (*parsedObjCSpec, error) {
	path := filepath.Join(pkgDir, specFile)
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}

	out := &parsedObjCSpec{
		Standalone:   hasDirective(file.Doc, "genobjc:standalone"),
		PkgName:      file.Name.Name,
		Imports:      make(map[string]importSpec),
		WrapperNames: make(map[string]bool),
	}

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
		out.Imports[pkg] = importSpec{alias: alias, path: impPath, pkg: pkg}
	}

	referenced := selectorTypes(file)
	for _, decl := range file.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok {
			continue
		}
		switch gd.Tok {
		case token.CONST:
			if hasDirective(gd.Doc, "genobjc:selectors") {
				sels, err := parseExtraSelectors(gd)
				if err != nil {
					return nil, err
				}
				out.ExtraSelectors = append(out.ExtraSelectors, sels...)
			}
			if hasDirective(gd.Doc, "genobjc:classes") {
				sels, err := parseExtraSelectors(gd)
				if err != nil {
					return nil, err
				}
				for _, s := range sels {
					out.Classes = append(out.Classes, classSpec{VarName: s.VarName, ClassName: s.Selector})
				}
			}
		case token.TYPE:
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
				opaque := rawDoc == nil && len(it.Methods.List) == 0 && referenced[ts.Name.Name]
				if !opaque && !hasObjCDirective(rawDoc, it) {
					continue
				}

				if hasDirective(rawDoc, "genobjc:trampolines") {
					tramps, err := parseTrampolines(fset, it)
					if err != nil {
						return nil, fmt.Errorf("%s: %w", ts.Name.Name, err)
					}
					out.Trampolines = append(out.Trampolines, tramps...)
					continue
				}
				w, err := parseWrapper(fset, ts.Name.Name, rawDoc, it)
				if err != nil {
					return nil, fmt.Errorf("%s: %w", ts.Name.Name, err)
				}
				out.Wrappers = append(out.Wrappers, w)
				out.WrapperNames[w.Name] = true
			}
		}
	}

	return out, nil
}

func selectorTypes(file *ast.File) map[string]bool {
	types := make(map[string]bool)
	for node := range ast.Preorder(file) {
		field, ok := node.(*ast.Field)
		if !ok || !hasObjCComment(field.Doc) {
			continue
		}
		for member := range ast.Preorder(field.Type) {
			arg, ok := member.(*ast.Field)
			if !ok {
				continue
			}
			if id, ok := arg.Type.(*ast.Ident); ok {
				types[id.Name] = true
			}
		}
	}

	return types
}

func hasObjCComment(group *ast.CommentGroup) bool {
	if group == nil {
		return false
	}
	for _, c := range group.List {
		text := strings.TrimSpace(strings.TrimPrefix(c.Text, "//"))
		if strings.HasPrefix(text, "genobjc:") {
			return true
		}
	}

	return false
}

func hasObjCDirective(doc *ast.CommentGroup, it *ast.InterfaceType) bool {
	if hasObjCComment(doc) {
		return true
	}
	for _, field := range it.Methods.List {
		if hasObjCComment(field.Doc) {
			return true
		}
	}

	return false
}

func hasDirective(cg *ast.CommentGroup, directive string) bool {
	if cg == nil {
		return false
	}
	for _, c := range cg.List {
		if strings.TrimSpace(strings.TrimPrefix(c.Text, "//")) == directive {
			return true
		}
	}
	return false
}

func parseExtraSelectors(gd *ast.GenDecl) ([]extraSelector, error) {
	var out []extraSelector
	for _, s := range gd.Specs {
		vs, ok := s.(*ast.ValueSpec)
		if !ok {
			continue
		}
		for i, ident := range vs.Names {
			if i >= len(vs.Values) {
				return nil, fmt.Errorf("selector %s missing string value", ident.Name)
			}
			lit, ok := vs.Values[i].(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return nil, fmt.Errorf("selector %s must be a string literal", ident.Name)
			}
			val, err := strconv.Unquote(lit.Value)
			if err != nil {
				return nil, fmt.Errorf("selector %s: %w", ident.Name, err)
			}
			out = append(out, extraSelector{VarName: ident.Name, Selector: val})
		}
	}
	return out, nil
}

func parseTrampolines(fset *token.FileSet, it *ast.InterfaceType) ([]trampolineSpec, error) {
	if it.Methods == nil {
		return nil, nil
	}
	var out []trampolineSpec
	for _, field := range it.Methods.List {
		if len(field.Names) == 0 {
			continue
		}
		ft, ok := field.Type.(*ast.FuncType)
		if !ok {
			continue
		}
		var tr trampolineSpec
		tr.VarName = field.Names[0].Name
		if field.Doc != nil {
			for _, c := range field.Doc.List {
				if strings.TrimSpace(strings.TrimPrefix(c.Text, "//")) == "genobjc:stret" {
					tr.Stret = true
				}
			}
		}
		if ft.Params != nil {
			for _, p := range ft.Params.List {
				typStr := codegen.FormatExpr(fset, p.Type)
				if len(p.Names) == 0 {
					tr.Params = append(tr.Params, codegen.Param{Type: typStr})
					continue
				}
				for _, ident := range p.Names {
					tr.Params = append(tr.Params, codegen.Param{Name: ident.Name, Type: typStr})
				}
			}
		}
		if ft.Results != nil && len(ft.Results.List) > 0 {
			if len(ft.Results.List) != 1 {
				return nil, fmt.Errorf("trampoline %s supports at most one return value", tr.VarName)
			}
			tr.ReturnType = codegen.FormatExpr(fset, ft.Results.List[0].Type)
		}
		out = append(out, tr)
	}
	return out, nil
}

func parseWrapper(fset *token.FileSet, name string, doc *ast.CommentGroup, it *ast.InterfaceType) (wrapperSpec, error) {
	w := wrapperSpec{Name: name}
	if doc != nil {
		var docLines []string
		for _, c := range doc.List {
			text := strings.TrimSpace(strings.TrimPrefix(c.Text, "//"))
			switch text {
			case "genobjc:id":
				w.HasID = true
			case "genobjc:ptr":
				w.HasPtr = true
			case "genobjc:from-id":
				w.FromID = true
			case "genobjc:from-ptr":
				w.FromPtr = true
			case "genobjc:retain":
				w.Retain = true
			case "genobjc:release":
				w.Release = true
			case "genobjc:no-isnil":
				w.NoIsNil = true
			default:
				docLines = append(docLines, text)
			}
		}
		w.Doc = strings.TrimSpace(strings.Join(docLines, "\n"))
	}

	if it.Methods == nil {
		return w, nil
	}
	for _, field := range it.Methods.List {
		if len(field.Names) == 0 {
			return w, fmt.Errorf("embedded interfaces are not supported in wrapper %s", name)
		}
		ft, ok := field.Type.(*ast.FuncType)
		if !ok {
			return w, fmt.Errorf("unexpected member %s in %s", field.Names[0].Name, name)
		}
		m, err := parseMethod(fset, field.Names[0].Name, field.Doc, ft)
		if err != nil {
			return w, fmt.Errorf("%s.%s: %w", name, field.Names[0].Name, err)
		}
		w.Methods = append(w.Methods, m)
	}
	return w, nil
}

func parseMethod(fset *token.FileSet, name string, doc *ast.CommentGroup, ft *ast.FuncType) (methodSpec, error) {
	m := methodSpec{Name: name, IDArgs: make(map[string]bool)}
	if doc != nil {
		var docLines []string
		for _, c := range doc.List {
			text := strings.TrimSpace(strings.TrimPrefix(c.Text, "//"))
			switch {
			case strings.HasPrefix(text, "genobjc:sel "):
				m.Selector = strings.TrimSpace(strings.TrimPrefix(text, "genobjc:sel "))
			case strings.HasPrefix(text, "genobjc:sel-var "):
				m.SelectorVar = strings.TrimSpace(strings.TrimPrefix(text, "genobjc:sel-var "))
			case strings.HasPrefix(text, "genobjc:id-arg "):
				for arg := range strings.FieldsSeq(strings.TrimPrefix(text, "genobjc:id-arg ")) {
					m.IDArgs[arg] = true
				}
			case text == "genobjc:stret":
				m.Stret = true
				m.ForceTrampoline = true
			case text == "genobjc:trampoline":
				m.ForceTrampoline = true
			default:
				docLines = append(docLines, text)
			}
		}
		m.Doc = strings.TrimSpace(strings.Join(docLines, "\n"))
	}
	if m.Selector == "" {
		return m, fmt.Errorf("missing //genobjc:sel directive")
	}
	if m.SelectorVar == "" {
		m.SelectorVar = selectorVarName(m.Selector)
	}

	if ft.Params != nil {
		for _, p := range ft.Params.List {
			typStr := codegen.FormatExpr(fset, p.Type)
			if len(p.Names) == 0 {
				return m, fmt.Errorf("method parameters must be named")
			}
			for _, ident := range p.Names {
				m.Params = append(m.Params, codegen.Param{Name: ident.Name, Type: typStr})
			}
		}
	}
	if ft.Results != nil && len(ft.Results.List) > 0 {
		if len(ft.Results.List) != 1 || len(ft.Results.List[0].Names) > 1 {
			return m, fmt.Errorf("supports at most one return value")
		}
		m.ReturnType = codegen.FormatExpr(fset, ft.Results.List[0].Type)
	}

	// Validate Objective-C selector arity against Go parameter count.
	colons := strings.Count(m.Selector, ":")
	if colons != len(m.Params) {
		return m, fmt.Errorf("selector %q expects %d argument(s) (colons), got %d Go parameter(s)", m.Selector, colons, len(m.Params))
	}

	return m, nil
}

// selectorVarName converts "setVertexBuffer:offset:atIndex:" -> "selSetVertexBufferOffsetAtIndex".
func selectorVarName(sel string) string {
	parts := strings.Split(sel, ":")
	var b strings.Builder
	b.WriteString("sel")
	for _, part := range parts {
		if part == "" {
			continue
		}
		runes := []rune(part)
		runes[0] = unicode.ToUpper(runes[0])
		b.WriteString(string(runes))
	}
	return b.String()
}
