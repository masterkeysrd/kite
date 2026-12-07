package main

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

// PackageInfo holds extracted exported declarations for a single Go package.
type PackageInfo struct {
	Dir     string
	Name    string
	Fset    *token.FileSet
	Structs map[string]*StructInfo
	Aliases map[string]string
	Vars    map[string]*VarInfo
	Funcs   map[string]*FuncInfo
}

// StructInfo describes an exported Go struct type.
type StructInfo struct {
	Name   string
	Doc    string
	Fields []StructField
}

// StructField describes an exported field on a struct type.
type StructField struct {
	Name string
	Type string
	Doc  string
}

// VarInfo describes an exported package-level variable declaration.
type VarInfo struct {
	Name    string
	Doc     string
	Init    ast.Expr
	File    string
	Line    int
	RawExpr string
}

// FuncInfo describes an exported package-level function declaration.
type FuncInfo struct {
	Name string
	Doc  string
	File string
}

// PackageLoader parses and caches Go packages relative to RepoRoot.
type PackageLoader struct {
	RepoRoot string
	cache    map[string]*PackageInfo
}

// NewPackageLoader returns a PackageLoader rooted at repoRoot.
func NewPackageLoader(repoRoot string) *PackageLoader {
	return &PackageLoader{
		RepoRoot: repoRoot,
		cache:    make(map[string]*PackageInfo),
	}
}

// Load parses (or returns from cache) the non-test Go files in pkgRelDir relative to RepoRoot.
func (l *PackageLoader) Load(pkgRelDir string) (*PackageInfo, error) {
	clean := filepath.Clean(pkgRelDir)
	if info, ok := l.cache[clean]; ok {
		return info, nil
	}

	absDir := filepath.Join(l.RepoRoot, clean)
	entries, err := os.ReadDir(absDir)
	if err != nil {
		return nil, fmt.Errorf("read package dir %q: %w", clean, err)
	}

	var goFiles []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		goFiles = append(goFiles, filepath.Join(absDir, name))
	}
	sort.Strings(goFiles)
	if len(goFiles) == 0 {
		return nil, fmt.Errorf("no Go source files found in %q", clean)
	}

	fset := token.NewFileSet()
	info := &PackageInfo{
		Dir:     clean,
		Fset:    fset,
		Structs: make(map[string]*StructInfo),
		Aliases: make(map[string]string),
		Vars:    make(map[string]*VarInfo),
		Funcs:   make(map[string]*FuncInfo),
	}

	for _, filePath := range goFiles {
		file, err := parser.ParseFile(fset, filePath, nil, parser.ParseComments)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", filePath, err)
		}
		if hasBuildIgnore(file) {
			continue
		}
		if info.Name == "" {
			info.Name = file.Name.Name
		}
		baseName := filepath.Base(filePath)
		collectFileDecls(info, file, baseName)
	}

	l.cache[clean] = info
	return info, nil
}

func hasBuildIgnore(file *ast.File) bool {
	for _, cg := range file.Comments {
		if cg.Pos() > file.Package {
			break
		}
		for _, c := range cg.List {
			trimmed := strings.TrimSpace(c.Text)
			if trimmed == "//go:build ignore" || trimmed == "// +build ignore" {
				return true
			}
		}
	}
	return false
}

func collectFileDecls(info *PackageInfo, file *ast.File, baseName string) {
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if d.Recv != nil || !d.Name.IsExported() {
				continue
			}
			info.Funcs[d.Name.Name] = &FuncInfo{
				Name: d.Name.Name,
				Doc:  strings.TrimSpace(d.Doc.Text()),
				File: baseName,
			}
		case *ast.GenDecl:
			switch d.Tok {
			case token.TYPE:
				for _, spec := range d.Specs {
					ts, ok := spec.(*ast.TypeSpec)
					if !ok || !ts.Name.IsExported() {
						continue
					}
					doc := strings.TrimSpace(ts.Doc.Text())
					if doc == "" && len(d.Specs) == 1 {
						doc = strings.TrimSpace(d.Doc.Text())
					}
					switch underlying := ts.Type.(type) {
					case *ast.StructType:
						info.Structs[ts.Name.Name] = extractStruct(info.Fset, ts.Name.Name, doc, underlying)
					case *ast.Ident:
						info.Aliases[ts.Name.Name] = underlying.Name
					}
				}
			case token.VAR:
				for _, spec := range d.Specs {
					vs, ok := spec.(*ast.ValueSpec)
					if !ok {
						continue
					}
					doc := strings.TrimSpace(vs.Doc.Text())
					if doc == "" && len(d.Specs) == 1 {
						doc = strings.TrimSpace(d.Doc.Text())
					}
					for i, ident := range vs.Names {
						if !ident.IsExported() {
							continue
						}
						var initExpr ast.Expr
						var rawExpr string
						if i < len(vs.Values) {
							initExpr = vs.Values[i]
							rawExpr = formatExpr(info.Fset, initExpr)
						}
						pos := info.Fset.Position(ident.Pos())
						info.Vars[ident.Name] = &VarInfo{
							Name:    ident.Name,
							Doc:     doc,
							Init:    initExpr,
							File:    baseName,
							Line:    pos.Line,
							RawExpr: rawExpr,
						}
					}
				}
			}
		}
	}
}

func extractStruct(fset *token.FileSet, name, doc string, st *ast.StructType) *StructInfo {
	out := &StructInfo{Name: name, Doc: doc}
	if st.Fields == nil {
		return out
	}
	for _, field := range st.Fields.List {
		if len(field.Names) == 0 {
			continue
		}
		typStr := formatExpr(fset, field.Type)
		fieldDoc := strings.TrimSpace(field.Doc.Text())
		if fieldDoc == "" {
			fieldDoc = strings.TrimSpace(field.Comment.Text())
		}
		for _, ident := range field.Names {
			if !ident.IsExported() {
				continue
			}
			out.Fields = append(out.Fields, StructField{
				Name: ident.Name,
				Type: typStr,
				Doc:  fieldDoc,
			})
		}
	}
	return out
}

// ResolveStruct resolves typeName in pkg, following local type aliases and named
// definitions backed by another struct in the same package (e.g. type ViewProps ElementProps).
func (p *PackageInfo) ResolveStruct(typeName string) (*StructInfo, error) {
	seen := make(map[string]bool)
	cur := typeName
	for {
		if seen[cur] {
			return nil, fmt.Errorf("cyclic type alias %q in package %q", typeName, p.Dir)
		}
		seen[cur] = true
		if st, ok := p.Structs[cur]; ok {
			return st, nil
		}
		next, ok := p.Aliases[cur]
		if !ok {
			return nil, fmt.Errorf("exported struct %q not found in package %q", typeName, p.Dir)
		}
		cur = next
	}
}

func formatExpr(fset *token.FileSet, expr ast.Expr) string {
	if expr == nil {
		return ""
	}
	var buf bytes.Buffer
	if err := printer.Fprint(&buf, fset, expr); err != nil {
		return ""
	}
	return buf.String()
}

var goDocLinkRe = regexp.MustCompile(`\[([A-Za-z0-9_.*]+)\]`)

// replaceGoDocLinks converts Go doc links ([Foo]) into inline code (`Foo`),
// skipping bracketed text inside double quotes (such as `"[X]"`).
func replaceGoDocLinks(s string) string {
	var b strings.Builder
	inQuote := false
	for i := 0; i < len(s); {
		if s[i] == '"' {
			inQuote = !inQuote
			b.WriteByte(s[i])
			i++
			continue
		}
		if !inQuote && s[i] == '[' {
			if m := goDocLinkRe.FindStringSubmatchIndex(s[i:]); m != nil && m[0] == 0 {
				b.WriteByte('`')
				b.WriteString(s[i+m[2] : i+m[3]])
				b.WriteByte('`')
				i += m[1]
				continue
			}
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

// FormatDoc cleans a Go doc comment into a single-line Markdown description suitable
// for table cells: strips an optional leading symbol name prefix, converts Go doc
// links ([Foo]) into inline code (`Foo`), collapses whitespace, and escapes pipes.
func FormatDoc(raw, symbolPrefix string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	// Take only the first paragraph for concise table descriptions.
	if idx := strings.Index(s, "\n\n"); idx >= 0 {
		s = s[:idx]
	}
	lines := strings.Split(s, "\n")
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
	}
	s = strings.Join(lines, " ")
	s = replaceGoDocLinks(s)
	if symbolPrefix != "" && strings.HasPrefix(s, symbolPrefix+" ") {
		rest := strings.TrimSpace(strings.TrimPrefix(s, symbolPrefix+" "))
		if afterIs, ok := strings.CutPrefix(rest, "is "); ok {
			for _, starter := range []string{"the ", "a ", "an ", "one ", "what ", "how "} {
				if strings.HasPrefix(afterIs, starter) {
					rest = afterIs
					break
				}
			}
		}
		if rest != "" {
			s = capitalizeFirst(rest)
		}
	}
	s = strings.ReplaceAll(s, "|", `\|`)
	return s
}

func capitalizeFirst(s string) string {
	runes := []rune(s)
	if len(runes) == 0 {
		return s
	}
	runes[0] = unicode.ToUpper(runes[0])
	return string(runes)
}
