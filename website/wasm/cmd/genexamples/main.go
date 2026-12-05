// Command genexamples compiles curated single-file programs under examples/term/
// into portable WASM demo packages under website/wasm/term/examples/.
package main

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const (
	demoPkgPath     = "github.com/masterkeysrd/kite/website/wasm/term/demo"
	examplesImport  = "github.com/masterkeysrd/kite/website/wasm/term/examples"
	termExamplesDir = "examples/term"

	gfxDemoPkgPath    = "github.com/masterkeysrd/kite/website/wasm/gfx/demo"
	gfxExamplesImport = "github.com/masterkeysrd/kite/website/wasm/gfx/examples"
	gfxExamplesDir    = "examples/gfx"
)

// exampleSpec describes one curated example. Terminal examples set cols and
// rows; GFX examples set gfx, width and height (logical pixels).
type exampleSpec struct {
	dir         string
	demoName    string
	cols        int
	rows        int
	cursorBlink bool
	gfx         bool
	width       int
	height      int
}

type target struct {
	pkgPath     string
	importPath  string
	examplesDir string
	outSubdir   string
}

var (
	termTarget = target{demoPkgPath, examplesImport, termExamplesDir, "term"}
	gfxTarget  = target{gfxDemoPkgPath, gfxExamplesImport, gfxExamplesDir, "gfx"}
)

func (s exampleSpec) target() target {
	if s.gfx {
		return gfxTarget
	}
	return termTarget
}

var manifest = []exampleSpec{
	// Controls & Overlays (8)
	{dir: "button", demoName: "example-button", cols: 52, rows: 21},
	{dir: "input", demoName: "example-input", cols: 80, rows: 24, cursorBlink: true},
	{dir: "textarea", demoName: "example-textarea", cols: 80, rows: 24, cursorBlink: true},
	{dir: "checkbox_radio", demoName: "example-checkbox_radio", cols: 80, rows: 24},
	{dir: "select", demoName: "example-select", cols: 80, rows: 24},
	{dir: "dialog", demoName: "example-dialog", cols: 80, rows: 24},
	{dir: "overlay", demoName: "example-overlay", cols: 80, rows: 24},
	{dir: "overlay_tweaks", demoName: "example-overlay_tweaks", cols: 80, rows: 24},

	// Layout, Focus & Animation (9)
	{dir: "flex", demoName: "example-flex", cols: 80, rows: 57},
	{dir: "grid", demoName: "example-grid", cols: 92, rows: 24},
	{dir: "table", demoName: "example-table", cols: 56, rows: 42},
	{dir: "list", demoName: "example-list", cols: 80, rows: 33},
	{dir: "responsive", demoName: "example-responsive", cols: 84, rows: 24},
	{dir: "opacity", demoName: "example-opacity", cols: 80, rows: 33},
	{dir: "spatial_navigation", demoName: "example-spatial_navigation", cols: 86, rows: 33},
	{dir: "animation", demoName: "example-animation", cols: 120, rows: 37},
	{dir: "grid_animation", demoName: "example-grid_animation", cols: 56, rows: 22},

	// Kitex (7)
	{dir: "kitex_demo", demoName: "example-kitex_demo", cols: 80, rows: 38},
	{dir: "kitex_hooks", demoName: "example-kitex_hooks", cols: 64, rows: 18},
	{dir: "kitex_context_demo", demoName: "example-kitex_context_demo", cols: 80, rows: 45},
	{dir: "kitex_ref_demo", demoName: "example-kitex_ref_demo", cols: 88, rows: 39, cursorBlink: true},
	{dir: "kitex_effects_demo", demoName: "example-kitex_effects_demo", cols: 80, rows: 34},
	{dir: "kitex_autocomplete_demo", demoName: "example-kitex_autocomplete_demo", cols: 76, rows: 52, cursorBlink: true},
	{dir: "reducer", demoName: "example-reducer", cols: 96, rows: 36, cursorBlink: true},

	// Ecosystem & Apps (6)
	{dir: "form_demo", demoName: "example-form_demo", cols: 68, rows: 40, cursorBlink: true},
	{dir: "kites_demo", demoName: "example-kites_demo", cols: 96, rows: 26},
	{dir: "wind_demo", demoName: "example-wind_demo", cols: 80, rows: 22},
	{dir: "flight_demo", demoName: "example-flight_demo", cols: 56, rows: 20},
	{dir: "stage", demoName: "example-stage", cols: 128, rows: 44, cursorBlink: true},
	{dir: "app1", demoName: "example-app1", cols: 100, rows: 48},
}

// gfxManifest lists the examples/gfx programs published on the website. The
// clipboard and open examples stay out because they need native services.
var gfxManifest = []exampleSpec{
	{dir: "dashboard", demoName: "example-dashboard", gfx: true, width: 640, height: 420},
	{dir: "counter", demoName: "example-counter", gfx: true, width: 460, height: 260},
	{dir: "form_demo", demoName: "example-form_demo", gfx: true, width: 440, height: 390},
	{dir: "dropdown", demoName: "example-dropdown", gfx: true, width: 420, height: 440},
	{dir: "toasts", demoName: "example-toasts", gfx: true, width: 600, height: 380},
	{dir: "todo", demoName: "example-todo", gfx: true, width: 460, height: 540},
	{dir: "theme", demoName: "example-theme", gfx: true, width: 520, height: 470},
	{dir: "gallery", demoName: "example-gallery", gfx: true, width: 640, height: 520},
}

func main() {
	repoRoot, err := findRepoRoot()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	for _, set := range []struct {
		specs []exampleSpec
		t     target
	}{{manifest, termTarget}, {gfxManifest, gfxTarget}} {
		examplesDir := filepath.Join(repoRoot, set.t.examplesDir)
		outDir := filepath.Join(repoRoot, "website", "wasm", set.t.outSubdir, "examples")
		if err := runSpecs(set.specs, examplesDir, outDir); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
}

func findRepoRoot() (string, error) {
	wd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	dir := wd
	for {
		examplesPath := filepath.Join(dir, termExamplesDir)
		websiteMod := filepath.Join(dir, "website", "go.mod")
		if isDir(examplesPath) && fileExists(websiteMod) {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("could not locate repository root from %s", wd)
		}
		dir = parent
	}
}

func isDir(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.IsDir()
}

func fileExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}

func run(examplesDir, outDir string) error {
	return runSpecs(manifest, examplesDir, outDir)
}

func runSpecs(specs []exampleSpec, examplesDir, outDir string) error {
	for _, spec := range specs {
		srcPath := filepath.Join(examplesDir, spec.dir, "main.go")
		src, err := os.ReadFile(srcPath)
		if err != nil {
			return fmt.Errorf("read %s: %w", srcPath, err)
		}

		generated, err := generateExample(src, spec)
		if err != nil {
			return fmt.Errorf("generate %s: %w", spec.dir, err)
		}

		pkgDir := filepath.Join(outDir, spec.dir)
		if err := os.MkdirAll(pkgDir, 0o755); err != nil {
			return fmt.Errorf("mkdir %s: %w", pkgDir, err)
		}
		dstPath := filepath.Join(pkgDir, "example_gen.go")
		if err := os.WriteFile(dstPath, generated, 0o644); err != nil {
			return fmt.Errorf("write %s: %w", dstPath, err)
		}
	}

	regBytes, err := generateRegistry(specs)
	if err != nil {
		return fmt.Errorf("generate registry: %w", err)
	}
	regPath := filepath.Join(outDir, "register_gen.go")
	if err := os.WriteFile(regPath, regBytes, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", regPath, err)
	}
	return nil
}

func generateExample(src []byte, spec exampleSpec) ([]byte, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, spec.dir+"/main.go", src, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("parse: %w", err)
	}

	appField, err := detectAppField(file)
	if err != nil {
		return nil, err
	}
	var (
		importSpecs []*ast.ImportSpec
		keptDecls   []ast.Decl
		removedMain *ast.FuncDecl
		importEnd   token.Pos
	)
	for _, decl := range file.Decls {
		if gd, ok := decl.(*ast.GenDecl); ok && gd.Tok == token.IMPORT {
			if gd.End() > importEnd {
				importEnd = gd.End()
			}
			for _, s := range gd.Specs {
				if ispec, ok := s.(*ast.ImportSpec); ok {
					importSpecs = append(importSpecs, ispec)
				}
			}
			continue
		}
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Name.Name == "main" {
			removedMain = fn
			continue
		}
		keptDecls = append(keptDecls, decl)
	}

	usedPkgs := collectUsedPackages(keptDecls)
	imports, err := filterImports(importSpecs, usedPkgs, spec.target().pkgPath)
	if err != nil {
		return nil, err
	}

	pkgName := packageName(spec.dir)
	keptComments := filterComments(file.Comments, importEnd, removedMain)
	bodyCode, err := formatDecls(fset, pkgName, keptDecls, keptComments)
	if err != nil {
		return nil, err
	}

	var buf bytes.Buffer
	buf.WriteString("// Code generated by genexamples. DO NOT EDIT.\n\n")
	fmt.Fprintf(&buf, "// Package %s provides a generated WASM demo for %s/%s.\n", pkgName, spec.target().examplesDir, spec.dir)
	fmt.Fprintf(&buf, "package %s\n\n", pkgName)
	buf.WriteString("import (\n")
	writeImportGroup(&buf, imports, true)
	writeImportGroup(&buf, imports, false)
	buf.WriteString(")\n\n")
	buf.WriteString("func init() {\n")
	buf.WriteString("\tdemo.Register(demo.Spec{\n")
	fmt.Fprintf(&buf, "\t\tName: %q,\n", spec.demoName)
	if spec.gfx {
		fmt.Fprintf(&buf, "\t\tWidth: %d,\n", spec.width)
		fmt.Fprintf(&buf, "\t\tHeight: %d,\n", spec.height)
	} else {
		fmt.Fprintf(&buf, "\t\tCols: %d,\n", spec.cols)
		fmt.Fprintf(&buf, "\t\tRows: %d,\n", spec.rows)
		if spec.cursorBlink {
			buf.WriteString("\t\tCursorBlink: true,\n")
		}
	}
	fmt.Fprintf(&buf, "\t\t%s: App,\n", appField)
	buf.WriteString("\t})\n")
	buf.WriteString("}\n\n")
	fmt.Fprintf(&buf, "//snippet:start %s\n", spec.demoName)
	buf.Write(bodyCode)
	buf.WriteString("\n//snippet:end\n")

	formatted, err := format.Source(buf.Bytes())
	if err != nil {
		return nil, fmt.Errorf("format generated file: %w\n%s", err, buf.String())
	}
	return formatted, nil
}

func detectAppField(file *ast.File) (string, error) {
	importsByAlias := make(map[string]string, len(file.Imports))
	for _, spec := range file.Imports {
		impPath, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			continue
		}
		name := path.Base(impPath)
		if spec.Name != nil {
			name = spec.Name.Name
		}
		importsByAlias[name] = impPath
	}

	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if d.Recv != nil || d.Name.Name != "App" {
				continue
			}
			if d.Type.TypeParams != nil && d.Type.TypeParams.NumFields() > 0 {
				return "", fmt.Errorf("func App must not have type parameters")
			}
			if d.Type.Params != nil && d.Type.Params.NumFields() > 0 {
				return "", fmt.Errorf("func App must take no parameters")
			}
			if d.Type.Results == nil || d.Type.Results.NumFields() != 1 {
				return "", fmt.Errorf("func App must return exactly one result")
			}
			sel, ok := d.Type.Results.List[0].Type.(*ast.SelectorExpr)
			if !ok {
				return "", fmt.Errorf("func App must return dom.Element or kitex.Node")
			}
			pkg, ok := sel.X.(*ast.Ident)
			if !ok {
				return "", fmt.Errorf("func App must return dom.Element or kitex.Node")
			}
			impPath := importsByAlias[pkg.Name]
			switch {
			case (pkg.Name == "dom" || impPath == "github.com/masterkeysrd/kite/core/dom") && sel.Sel.Name == "Element":
				return "Element", nil
			case (pkg.Name == "kitex" || impPath == "github.com/masterkeysrd/kite/kitex") && sel.Sel.Name == "Node":
				return "Node", nil
			default:
				return "", fmt.Errorf("unsupported func App return type %s.%s", pkg.Name, sel.Sel.Name)
			}

		case *ast.GenDecl:
			if d.Tok != token.VAR {
				continue
			}
			for _, spec := range d.Specs {
				vs, ok := spec.(*ast.ValueSpec)
				if !ok {
					continue
				}
				for i, ident := range vs.Names {
					if ident.Name != "App" {
						continue
					}
					if i >= len(vs.Values) || !isKitexFCCall(vs.Values[i], importsByAlias) {
						return "", fmt.Errorf("var App must be initialized with kitex.FC(...)")
					}
					return "Node", nil
				}
			}
		}
	}
	return "", fmt.Errorf("missing func App() or var App = kitex.FC(...)")
}

func isKitexFCCall(expr ast.Expr, importsByAlias map[string]string) bool {
	call, ok := expr.(*ast.CallExpr)
	if !ok {
		return false
	}
	fun := call.Fun
	switch f := fun.(type) {
	case *ast.IndexExpr:
		fun = f.X
	case *ast.IndexListExpr:
		fun = f.X
	}
	sel, ok := fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	if !ok {
		return false
	}
	impPath := importsByAlias[pkg.Name]
	return (pkg.Name == "kitex" || impPath == "github.com/masterkeysrd/kite/kitex") && sel.Sel.Name == "FC"
}

func collectUsedPackages(decls []ast.Decl) map[string]bool {
	used := make(map[string]bool)
	for _, decl := range decls {
		ast.Inspect(decl, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			id, ok := sel.X.(*ast.Ident)
			if !ok {
				return true
			}
			if id.Obj == nil || id.Obj.Kind == ast.Pkg {
				used[id.Name] = true
			}
			return true
		})
	}
	return used
}

type importEntry struct {
	alias string
	path  string
}

func filterImports(specs []*ast.ImportSpec, used map[string]bool, demoPath string) ([]importEntry, error) {
	var entries []importEntry
	hasDemo := false
	for _, spec := range specs {
		impPath, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			return nil, fmt.Errorf("invalid import path %s: %w", spec.Path.Value, err)
		}
		var alias, localName string
		if spec.Name != nil {
			alias = spec.Name.Name
			localName = spec.Name.Name
		} else {
			localName = path.Base(impPath)
		}
		if localName == "_" || localName == "." || !used[localName] {
			continue
		}
		if impPath == demoPath && alias == "" {
			hasDemo = true
		}
		entries = append(entries, importEntry{alias: alias, path: impPath})
	}
	if !hasDemo {
		entries = append(entries, importEntry{path: demoPath})
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].path < entries[j].path
	})
	return entries, nil
}

func isStdImport(impPath string) bool {
	first, _, _ := strings.Cut(impPath, "/")
	return !strings.Contains(first, ".")
}

func writeImportGroup(buf *bytes.Buffer, entries []importEntry, std bool) {
	wrote := false
	for _, imp := range entries {
		if isStdImport(imp.path) != std {
			continue
		}
		if !std && !wrote {
			for _, e := range entries {
				if isStdImport(e.path) {
					buf.WriteByte('\n')
					break
				}
			}
		}
		wrote = true
		if imp.alias != "" {
			fmt.Fprintf(buf, "\t%s %q\n", imp.alias, imp.path)
		} else {
			fmt.Fprintf(buf, "\t%q\n", imp.path)
		}
	}
}

func filterComments(groups []*ast.CommentGroup, importEnd token.Pos, removedMain *ast.FuncDecl) []*ast.CommentGroup {
	var mainStart, mainEnd token.Pos
	if removedMain != nil {
		mainStart = removedMain.Pos()
		if removedMain.Doc != nil && removedMain.Doc.Pos() < mainStart {
			mainStart = removedMain.Doc.Pos()
		}
		mainEnd = removedMain.End()
	}

	var kept []*ast.CommentGroup
	for _, cg := range groups {
		if importEnd.IsValid() && cg.End() <= importEnd {
			continue
		}
		if removedMain != nil && cg.Pos() >= mainStart && cg.End() <= mainEnd {
			continue
		}
		kept = append(kept, cg)
	}
	return kept
}

func formatDecls(fset *token.FileSet, pkgName string, decls []ast.Decl, comments []*ast.CommentGroup) ([]byte, error) {
	tmp := &ast.File{
		Name:     ast.NewIdent(pkgName),
		Decls:    decls,
		Comments: comments,
	}
	var buf bytes.Buffer
	if err := format.Node(&buf, fset, tmp); err != nil {
		return nil, fmt.Errorf("format declarations: %w", err)
	}
	text := buf.String()
	prefix := "package " + pkgName + "\n"
	text = strings.TrimPrefix(text, prefix)
	text = strings.TrimSpace(text)
	return []byte(text), nil
}

func packageName(dir string) string {
	if token.IsIdentifier(dir) {
		return dir
	}
	return dir + "demo"
}

func generateRegistry(specs []exampleSpec) ([]byte, error) {
	t := termTarget
	if len(specs) > 0 {
		t = specs[0].target()
	}
	var buf bytes.Buffer
	buf.WriteString("// Code generated by genexamples. DO NOT EDIT.\n\n")
	fmt.Fprintf(&buf, "// Package examples registers curated WASM demos generated from %s/.\n", t.examplesDir)
	buf.WriteString("package examples\n\n")
	buf.WriteString("import (\n")
	for _, spec := range specs {
		fmt.Fprintf(&buf, "\t_ %q\n", t.importPath+"/"+spec.dir)
	}
	buf.WriteString(")\n")

	formatted, err := format.Source(buf.Bytes())
	if err != nil {
		return nil, fmt.Errorf("format registry: %w", err)
	}
	return formatted, nil
}
