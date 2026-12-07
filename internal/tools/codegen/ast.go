package codegen

import (
	"bytes"
	"go/ast"
	"go/printer"
	"go/token"
	"strings"
)

// FieldSpec describes an exported struct field extracted from a Go AST.
type FieldSpec struct {
	Name string
	Type string
	Doc  string
}

// HasBuildIgnore reports whether file carries a `//go:build ignore` or
// `// +build ignore` constraint before its package clause.
func HasBuildIgnore(file *ast.File) bool {
	if file == nil {
		return false
	}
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

// ReadStructFields extracts all exported named fields from fl in declaration order.
func ReadStructFields(fset *token.FileSet, fl *ast.FieldList) []FieldSpec {
	if fl == nil {
		return nil
	}
	var fields []FieldSpec
	for _, f := range fl.List {
		if len(f.Names) == 0 {
			continue
		}
		typStr := FormatExpr(fset, f.Type)
		doc := strings.TrimSpace(f.Doc.Text())
		if doc == "" {
			doc = strings.TrimSpace(f.Comment.Text())
		}
		for _, ident := range f.Names {
			if !ident.IsExported() {
				continue
			}
			fields = append(fields, FieldSpec{
				Name: ident.Name,
				Type: typStr,
				Doc:  doc,
			})
		}
	}
	return fields
}

// FormatExpr prints expr as Go source code using fset.
func FormatExpr(fset *token.FileSet, expr ast.Expr) string {
	if expr == nil {
		return ""
	}
	var buf bytes.Buffer
	if err := printer.Fprint(&buf, fset, expr); err != nil {
		return ""
	}
	return buf.String()
}
