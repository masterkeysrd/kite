package main

import (
	"bytes"
	"flag"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/printer"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

type fieldSpec struct {
	name string
	typ  string
	doc  string
}

type propSpec struct {
	name     string
	vdomName string
	doc      string
	custom   []fieldSpec
}

type importSpec struct {
	alias string
	path  string
	pkg   string // identifier used in code (alias if set, else last path segment)
}

type parsedPort struct {
	pkgName    string
	baseFields []fieldSpec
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

	var changed []string

	pubPath := filepath.Join(cfg.pkgDir, cfg.outFile)
	pubSrc, err := renderFile(port, port.pkgName, hint, false)
	if err != nil {
		return nil, fmt.Errorf("render %s: %w", pubPath, err)
	}
	if diff, err := writeOrCheck(pubPath, pubSrc, cfg.check); err != nil {
		return nil, err
	} else if diff {
		changed = append(changed, pubPath)
	}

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
		if diff, err := writeOrCheck(vdomPath, vdomSrc, cfg.check); err != nil {
			return nil, err
		} else if diff {
			changed = append(changed, vdomPath)
		}
	}

	return changed, nil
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

func extractStructFields(fset *token.FileSet, file *ast.File, structName string) ([]fieldSpec, bool) {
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
			return readFieldList(fset, st.Fields), true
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
				custom:   readFieldList(fset, st.Fields),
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

func readFieldList(fset *token.FileSet, fl *ast.FieldList) []fieldSpec {
	if fl == nil {
		return nil
	}
	var fields []fieldSpec
	for _, f := range fl.List {
		if len(f.Names) == 0 {
			continue
		}
		typStr := formatExpr(fset, f.Type)
		doc := strings.TrimSpace(f.Doc.Text())
		if doc == "" {
			doc = strings.TrimSpace(f.Comment.Text())
		}
		for _, ident := range f.Names {
			if !ident.IsExported() {
				continue
			}
			fields = append(fields, fieldSpec{
				name: ident.Name,
				typ:  typStr,
				doc:  doc,
			})
		}
	}
	return fields
}

func formatExpr(fset *token.FileSet, expr ast.Expr) string {
	var buf bytes.Buffer
	_ = printer.Fprint(&buf, fset, expr)
	return buf.String()
}

func renderFile(port *parsedPort, pkgName, hint string, isVdom bool) ([]byte, error) {
	usedImports := collectUsedImports(port, isVdom)

	var buf bytes.Buffer
	fmt.Fprintf(&buf, "// Code generated by %s; DO NOT EDIT.\n\n", hint)
	fmt.Fprintf(&buf, "package %s\n\n", pkgName)

	if len(usedImports) > 0 {
		buf.WriteString("import (\n")
		for _, imp := range usedImports {
			if imp.alias != "" {
				fmt.Fprintf(&buf, "\t%s %q\n", imp.alias, imp.path)
			} else {
				fmt.Fprintf(&buf, "\t%q\n", imp.path)
			}
		}
		buf.WriteString(")\n\n")
	}

	if isVdom {
		buf.WriteString("// ElementProps defines the shared host properties for VDOM elements.\n")
		buf.WriteString("type ElementProps struct {\n")
		for _, f := range port.baseFields {
			fmt.Fprintf(&buf, "\t%s %s\n", f.name, f.typ)
		}
		buf.WriteString("}\n\n")
	}

	for _, s := range port.specs {
		structName := s.name
		if isVdom {
			structName = s.vdomName
		}
		if !isVdom && s.doc != "" {
			writeDocComment(&buf, "", s.doc)
		}
		fmt.Fprintf(&buf, "type %s struct {\n", structName)
		for _, f := range port.baseFields {
			if !isVdom && f.doc != "" {
				writeDocComment(&buf, "\t", f.doc)
			}
			fmt.Fprintf(&buf, "\t%s %s\n", f.name, f.typ)
		}
		for _, f := range s.custom {
			if !isVdom && f.doc != "" {
				writeDocComment(&buf, "\t", f.doc)
			}
			fmt.Fprintf(&buf, "\t%s %s\n", f.name, f.typ)
		}
		buf.WriteString("}\n\n")

		fmt.Fprintf(&buf, "func (p %s) elementProps() ElementProps {\n", structName)
		buf.WriteString("\treturn ElementProps{\n")
		for _, f := range port.baseFields {
			fmt.Fprintf(&buf, "\t\t%s: p.%s,\n", f.name, f.name)
		}
		buf.WriteString("\t}\n")
		buf.WriteString("}\n\n")

		if isVdom {
			continue
		}

		fmt.Fprintf(&buf, "// HostRef returns the ref setter for the host element.\n")
		fmt.Fprintf(&buf, "func (p %s) HostRef() kitex.RefSetter {\n", structName)
		buf.WriteString("\treturn p.Ref\n")
		buf.WriteString("}\n\n")

		fmt.Fprintf(&buf, "func (p %s) withStyle(s style.Style) %s {\n", structName, structName)
		buf.WriteString("\tp.Style = s\n")
		buf.WriteString("\treturn p\n")
		buf.WriteString("}\n\n")
	}

	formatted, err := format.Source(buf.Bytes())
	if err != nil {
		return nil, fmt.Errorf("format.Source failed: %w\n%s", err, buf.String())
	}
	return formatted, nil
}

func writeDocComment(buf *bytes.Buffer, indent, doc string) {
	for _, line := range strings.Split(doc, "\n") {
		if line == "" {
			fmt.Fprintf(buf, "%s//\n", indent)
		} else {
			fmt.Fprintf(buf, "%s// %s\n", indent, line)
		}
	}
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
		scanType(f.typ)
	}
	for _, s := range port.specs {
		for _, f := range s.custom {
			scanType(f.typ)
		}
	}
	if !isVdom {
		needed["kitex"] = true
		needed["style"] = true
	}

	var stdlib, thirdParty []importSpec
	for pkg := range needed {
		imp, ok := port.imports[pkg]
		if !ok {
			continue
		}
		if !strings.Contains(imp.path, ".") {
			stdlib = append(stdlib, imp)
		} else {
			thirdParty = append(thirdParty, imp)
		}
	}
	sort.Slice(stdlib, func(i, j int) bool { return stdlib[i].path < stdlib[j].path })
	sort.Slice(thirdParty, func(i, j int) bool { return thirdParty[i].path < thirdParty[j].path })
	return append(stdlib, thirdParty...)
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

func writeOrCheck(path string, content []byte, check bool) (bool, error) {
	existing, err := os.ReadFile(path)
	if err == nil && bytes.Equal(existing, content) {
		return false, nil
	}
	if check {
		return true, nil
	}
	if err := os.WriteFile(path, content, 0o644); err != nil {
		return false, fmt.Errorf("write %s: %w", path, err)
	}
	return true, nil
}
