package main

import (
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/masterkeysrd/kite/internal/tools/codegen"
)

type propSpec struct {
	name     string
	vdomName string
	doc      string
	custom   []codegen.FieldSpec
}

type importSpec struct {
	alias string
	path  string
	pkg   string // identifier used in code (alias if set, else last path segment)
}

type parsedPort struct {
	pkgName    string
	baseFields []codegen.FieldSpec
	specs      []propSpec
	imports    map[string]importSpec // pkg identifier -> importSpec
}

type config struct {
	pkgDir     string
	baseFile   string
	specFile   string
	outFile    string
	vdomDir    string
	vdomOut    string
	genCmdHint string
	check      bool
}

func main() {
	var cfg config
	flag.StringVar(&cfg.pkgDir, "pkg", ".", "port package directory")
	flag.StringVar(&cfg.baseFile, "base", "tags.go", "source file in -pkg defining ElementProps")
	flag.StringVar(&cfg.specFile, "spec", "props_spec.go", "spec file in -pkg defining custom *Props structs")
	flag.StringVar(&cfg.outFile, "out", "props_gen.go", "output filename inside -pkg")
	flag.StringVar(&cfg.vdomDir, "vdom", "", "optional internal vdom package directory")
	flag.StringVar(&cfg.vdomOut, "vdom-out", "props_gen.go", "output filename inside -vdom")
	flag.StringVar(&cfg.genCmdHint, "hint", "", "optional go generate command shown in header comment")
	flag.BoolVar(&cfg.check, "check", false, "verify generated files are up to date without writing")
	flag.Parse()

	changed, err := run(cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "genprops: %v\n", err)
		os.Exit(1)
	}
	if cfg.check && len(changed) > 0 {
		fmt.Fprintf(os.Stderr, "genprops: %d file(s) out of date:\n  - %s\n", len(changed), strings.Join(changed, "\n  - "))
		os.Exit(1)
	}
}

func run(cfg config) ([]string, error) {
	port, err := parsePort(cfg)
	if err != nil {
		return nil, err
	}

	hint := cfg.genCmdHint
	if hint == "" {
		hint = fmt.Sprintf("go generate ./%s", port.pkgName)
	}

	var outputs []codegen.Output

	pubPath := filepath.Join(cfg.pkgDir, cfg.outFile)
	pubSrc, err := renderFile(port, port.pkgName, hint, false)
	if err != nil {
		return nil, fmt.Errorf("render %s: %w", pubPath, err)
	}
	outputs = append(outputs, codegen.Output{Path: pubPath, Content: pubSrc})

	if cfg.vdomDir != "" {
		vdomPkg, err := detectPkgName(cfg.vdomDir, "vdom")
		if err != nil {
			return nil, err
		}
		vdomPath := filepath.Join(cfg.vdomDir, cfg.vdomOut)
		vdomSrc, err := renderFile(port, vdomPkg, hint, true)
		if err != nil {
			return nil, fmt.Errorf("render %s: %w", vdomPath, err)
		}
		outputs = append(outputs, codegen.Output{Path: vdomPath, Content: vdomSrc})
	}

	return codegen.WriteOrCheck(outputs, cfg.check)
}

func parsePort(cfg config) (*parsedPort, error) {
	fset := token.NewFileSet()
	imports := make(map[string]importSpec)

	basePath := filepath.Join(cfg.pkgDir, cfg.baseFile)
	baseAST, err := parser.ParseFile(fset, basePath, nil, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("parse base %s: %w", basePath, err)
	}
	collectImports(baseAST, imports)

	baseFields, foundBase := extractStructFields(fset, baseAST, "ElementProps")
	if !foundBase {
		return nil, fmt.Errorf("ElementProps struct not found in %s", basePath)
	}

	specPath := filepath.Join(cfg.pkgDir, cfg.specFile)
	specAST, err := parser.ParseFile(fset, specPath, nil, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("parse spec %s: %w", specPath, err)
	}
	collectImports(specAST, imports)

	specs, err := extractPropSpecs(fset, specAST)
	if err != nil {
		return nil, fmt.Errorf("extract specs from %s: %w", specPath, err)
	}
	if len(specs) == 0 {
		return nil, fmt.Errorf("no exported *Props struct definitions found in %s", specPath)
	}

	return &parsedPort{
		pkgName:    baseAST.Name.Name,
		baseFields: baseFields,
		specs:      specs,
		imports:    imports,
	}, nil
}

func collectImports(file *ast.File, out map[string]importSpec) {
	for _, imp := range file.Imports {
		path, err := strconv.Unquote(imp.Path.Value)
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
			pkg = path
			if idx := strings.LastIndex(pkg, "/"); idx >= 0 {
				pkg = pkg[idx+1:]
			}
		}
		out[pkg] = importSpec{alias: alias, path: path, pkg: pkg}
	}
}

func extractStructFields(fset *token.FileSet, file *ast.File, structName string) ([]codegen.FieldSpec, bool) {
	for _, decl := range file.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.TYPE {
			continue
		}
		for _, s := range gd.Specs {
			ts, ok := s.(*ast.TypeSpec)
			if !ok || ts.Name.Name != structName {
				continue
			}
			st, ok := ts.Type.(*ast.StructType)
			if !ok {
				continue
			}
			return codegen.ReadStructFields(fset, st.Fields), true
		}
	}
	return nil, false
}

func extractPropSpecs(fset *token.FileSet, file *ast.File) ([]propSpec, error) {
	var out []propSpec
	for _, decl := range file.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.TYPE {
			continue
		}
		for _, s := range gd.Specs {
			ts, ok := s.(*ast.TypeSpec)
			if !ok || !ts.Name.IsExported() {
				continue
			}
			st, ok := ts.Type.(*ast.StructType)
			if !ok {
				continue
			}
			rawDoc := ts.Doc
			if rawDoc == nil && len(gd.Specs) == 1 {
				rawDoc = gd.Doc
			}
			docText, vdomName := parseSpecDoc(rawDoc)
			if vdomName == "" {
				vdomName = ts.Name.Name
			}
			out = append(out, propSpec{
				name:     ts.Name.Name,
				vdomName: vdomName,
				doc:      docText,
				custom:   codegen.ReadStructFields(fset, st.Fields),
			})
		}
	}
	return out, nil
}

func parseSpecDoc(cg *ast.CommentGroup) (doc string, vdomName string) {
	if cg == nil {
		return "", ""
	}
	var docLines []string
	for _, c := range cg.List {
		text := strings.TrimSpace(strings.TrimPrefix(c.Text, "//"))
		if rest, ok := strings.CutPrefix(text, "genprops:vdom "); ok {
			vdomName = strings.TrimSpace(rest)
			continue
		}
		docLines = append(docLines, text)
	}
	return strings.TrimSpace(strings.Join(docLines, "\n")), vdomName
}

func renderFile(port *parsedPort, pkgName, hint string, isVdom bool) ([]byte, error) {
	g := codegen.NewFile(pkgName, hint)
	for _, imp := range collectUsedImports(port, isVdom) {
		if imp.alias != "" {
			g.ImportAs(imp.alias, imp.path)
		} else {
			g.Import(imp.path)
		}
	}

	if isVdom {
		g.Comment("ElementProps defines the shared host properties for VDOM elements.")
		g.Struct("ElementProps", func(st *codegen.Struct) {
			for _, f := range port.baseFields {
				st.Field(f.Name, f.Type)
			}
		})
	}

	for _, s := range port.specs {
		structName := s.name
		if isVdom {
			structName = s.vdomName
		}
		if !isVdom && s.doc != "" {
			g.Comment(s.doc)
		}
		g.Struct(structName, func(st *codegen.Struct) {
			for _, f := range port.baseFields {
				if !isVdom && f.Doc != "" {
					st.Comment(f.Doc)
				}
				st.Field(f.Name, f.Type)
			}
			for _, f := range s.custom {
				if !isVdom && f.Doc != "" {
					st.Comment(f.Doc)
				}
				st.Field(f.Name, f.Type)
			}
		})

		g.Func(codegen.FuncSpec{
			Receiver: "p " + structName,
			Name:     "elementProps",
			Return:   "ElementProps",
		}, func() {
			g.P("return ElementProps{")
			for _, f := range port.baseFields {
				g.P(f.Name, ": p.", f.Name, ",")
			}
			g.P("}")
		})

		if isVdom {
			continue
		}

		g.Comment("HostRef returns the ref setter for the host element.")
		g.Func(codegen.FuncSpec{
			Receiver: "p " + structName,
			Name:     "HostRef",
			Return:   "kitex.RefSetter",
		}, func() {
			g.P("return p.Ref")
		})

		g.Func(codegen.FuncSpec{
			Receiver: "p " + structName,
			Name:     "withStyle",
			Params:   []codegen.Param{{Name: "s", Type: "style.Style"}},
			Return:   structName,
		}, func() {
			g.P("p.Style = s")
			g.P("return p")
		})
	}

	return g.Bytes()
}

func collectUsedImports(port *parsedPort, isVdom bool) []importSpec {
	needed := make(map[string]bool)
	scanType := func(t string) {
		for pkg := range port.imports {
			if referencesPkg(t, pkg) {
				needed[pkg] = true
			}
		}
	}
	for _, f := range port.baseFields {
		scanType(f.Type)
	}
	for _, s := range port.specs {
		for _, f := range s.custom {
			scanType(f.Type)
		}
	}
	if !isVdom {
		needed["kitex"] = true
		needed["style"] = true
	}

	var used []importSpec
	for pkg := range needed {
		imp, ok := port.imports[pkg]
		if !ok {
			continue
		}
		used = append(used, imp)
	}
	sort.Slice(used, func(i, j int) bool { return used[i].path < used[j].path })
	return used
}

// referencesPkg reports whether Go type expression t references package identifier pkg as `pkg.Ident`.
func referencesPkg(t, pkg string) bool {
	needle := pkg + "."
	for idx := 0; idx < len(t); {
		pos := strings.Index(t[idx:], needle)
		if pos < 0 {
			return false
		}
		abs := idx + pos
		if abs == 0 || !isIdentChar(t[abs-1]) {
			return true
		}
		idx = abs + len(needle)
	}
	return false
}

func isIdentChar(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_'
}

func detectPkgName(dir, fallback string) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", fmt.Errorf("read vdom dir %q: %w", dir, err)
	}
	fset := token.NewFileSet()
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(dir, e.Name()), nil, parser.PackageClauseOnly)
		if err == nil && f.Name != nil {
			return f.Name.Name, nil
		}
	}
	return fallback, nil
}
