package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/masterkeysrd/kite/internal/tools/codegen"
)

type bindKind uint8

const (
	bindFunc    bindKind = iota // purego.RegisterFunc -> typed func field
	bindSyscall                 // dlsym uintptr field + Rule-4 purego.SyscallN method
	bindAddr                    // raw dlsym uintptr field
	bindDeref                   // dlsym + *(**uintptr) dereference -> uintptr field
)

type symbolSpec struct {
	GoName     string
	CName      string
	Kind       bindKind
	Optional   bool
	Wrap       bool
	Params     []codegen.Param
	ReturnType string
	Doc        string
}

type libSpec struct {
	Name       string // interface name
	StructName string // generated Go struct name
	Candidates []string
	Build      string
	Flags      string // e.g. "RTLD_LAZY|RTLD_LOCAL"
	Symbols    []symbolSpec
}

type importSpec struct {
	alias string
	path  string
	pkg   string
}

type parsedCABISpec struct {
	PkgName string
	Imports map[string]importSpec
	Libs    []libSpec
}

func parseSpecFile(pkgDir, specFile string) (*parsedCABISpec, error) {
	path := filepath.Join(pkgDir, specFile)
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}

	out := &parsedCABISpec{
		PkgName: file.Name.Name,
		Imports: make(map[string]importSpec),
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
			if !hasLibraryDirective(rawDoc) {
				continue
			}

			lib, err := parseLib(fset, ts.Name.Name, rawDoc, it)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", ts.Name.Name, err)
			}
			out.Libs = append(out.Libs, lib)
		}
	}
	if len(out.Libs) == 0 {
		return nil, fmt.Errorf("no library interface declarations found in %s", path)
	}
	return out, nil
}

func parseLib(fset *token.FileSet, name string, doc *ast.CommentGroup, it *ast.InterfaceType) (libSpec, error) {
	lib := libSpec{
		Name:       name,
		StructName: name,
		Flags:      "RTLD_LAZY|RTLD_LOCAL",
	}
	if doc != nil {
		for _, c := range doc.List {
			text := strings.TrimSpace(strings.TrimPrefix(c.Text, "//"))
			switch {
			case strings.HasPrefix(text, "gencabi:lib "):
				rest := strings.TrimSpace(strings.TrimPrefix(text, "gencabi:lib "))
				tokens, err := splitQuoted(rest)
				if err != nil {
					return lib, err
				}
				lib.Candidates = append(lib.Candidates, tokens...)
			case strings.HasPrefix(text, "gencabi:build "):
				lib.Build = strings.TrimSpace(strings.TrimPrefix(text, "gencabi:build "))
			case strings.HasPrefix(text, "gencabi:flags "):
				lib.Flags = strings.TrimSpace(strings.TrimPrefix(text, "gencabi:flags "))
			case strings.HasPrefix(text, "gencabi:struct "):
				lib.StructName = strings.TrimSpace(strings.TrimPrefix(text, "gencabi:struct "))
			}
		}
	}
	if len(lib.Candidates) == 0 {
		return lib, fmt.Errorf("missing //gencabi:lib directive")
	}

	if it.Methods == nil {
		return lib, nil
	}
	for _, field := range it.Methods.List {
		if len(field.Names) == 0 {
			return lib, fmt.Errorf("embedded interfaces are not supported")
		}
		ft, ok := field.Type.(*ast.FuncType)
		if !ok {
			return lib, fmt.Errorf("unexpected non-method member %s", field.Names[0].Name)
		}
		sym, err := parseSymbol(fset, field.Names[0].Name, field.Doc, ft)
		if err != nil {
			return lib, fmt.Errorf("%s: %w", field.Names[0].Name, err)
		}
		lib.Symbols = append(lib.Symbols, sym)
	}
	return lib, nil
}

func parseSymbol(fset *token.FileSet, name string, doc *ast.CommentGroup, ft *ast.FuncType) (symbolSpec, error) {
	sym := symbolSpec{GoName: name}
	hasKind := false
	if doc != nil {
		var notes []string
		for _, c := range doc.List {
			text := strings.TrimSpace(strings.TrimPrefix(c.Text, "//"))
			switch {
			case strings.HasPrefix(text, "gencabi:sym "):
				sym.Kind = bindFunc
				sym.CName = strings.TrimSpace(strings.TrimPrefix(text, "gencabi:sym "))
				hasKind = true
			case strings.HasPrefix(text, "gencabi:syscall "):
				sym.Kind = bindSyscall
				sym.CName = strings.TrimSpace(strings.TrimPrefix(text, "gencabi:syscall "))
				hasKind = true
			case strings.HasPrefix(text, "gencabi:addr "):
				sym.Kind = bindAddr
				sym.CName = strings.TrimSpace(strings.TrimPrefix(text, "gencabi:addr "))
				hasKind = true
			case strings.HasPrefix(text, "gencabi:deref "):
				sym.Kind = bindDeref
				sym.CName = strings.TrimSpace(strings.TrimPrefix(text, "gencabi:deref "))
				hasKind = true
			case text == "gencabi:wrap":
				sym.Wrap = true
			case text == "gencabi:optional":
				sym.Optional = true
			default:
				notes = append(notes, text)
			}
		}
		sym.Doc = strings.TrimSpace(strings.Join(notes, "\n"))
	}
	if !hasKind || sym.CName == "" {
		return sym, fmt.Errorf("missing //gencabi:{sym|syscall|addr|deref} directive")
	}

	if ft.Params != nil {
		for _, p := range ft.Params.List {
			typStr := codegen.FormatExpr(fset, p.Type)
			if len(p.Names) == 0 {
				if sym.Kind == bindSyscall {
					return sym, fmt.Errorf("gencabi:syscall parameters must be named")
				}
				sym.Params = append(sym.Params, codegen.Param{Type: typStr})
				continue
			}
			for _, ident := range p.Names {
				sym.Params = append(sym.Params, codegen.Param{Name: ident.Name, Type: typStr})
			}
		}
	}
	if ft.Results != nil && len(ft.Results.List) > 0 {
		if len(ft.Results.List) != 1 || len(ft.Results.List[0].Names) > 1 {
			return sym, fmt.Errorf("supports at most one return value")
		}
		sym.ReturnType = codegen.FormatExpr(fset, ft.Results.List[0].Type)
	}
	return sym, nil
}

func hasLibraryDirective(doc *ast.CommentGroup) bool {
	if doc == nil {
		return false
	}
	for _, c := range doc.List {
		text := strings.TrimSpace(strings.TrimPrefix(c.Text, "//"))
		if strings.HasPrefix(text, "gencabi:") {
			return true
		}
	}

	return false
}

func splitQuoted(s string) ([]string, error) {
	var out []string
	var cur strings.Builder
	inQuote := false
	hasTok := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inQuote {
			if c == '"' {
				inQuote = false
				continue
			}
			cur.WriteByte(c)
			continue
		}
		switch c {
		case '"':
			inQuote = true
			hasTok = true
		case ' ', '\t':
			if hasTok {
				out = append(out, cur.String())
				cur.Reset()
				hasTok = false
			}
		default:
			cur.WriteByte(c)
			hasTok = true
		}
	}
	if inQuote {
		return nil, fmt.Errorf("unterminated quote in %q", s)
	}
	if hasTok {
		out = append(out, cur.String())
	}
	return out, nil
}
