package main

import (
	"fmt"
	"go/ast"
	"sort"
	"strings"
)

// ElementsGenerator renders the Available elements catalog table for a port
// ("term" or "gfx") by inspecting the port's reactive tags and imperative element
// constructors via Go AST, failing if any exported tag is omitted or constructor
// is missing.
type ElementsGenerator struct{}

var _ Generator = (*ElementsGenerator)(nil)

func (g *ElementsGenerator) Name() string { return "elements" }

type elementRowSpec struct {
	reactive      []string // exported tag var names in the reactive package
	aliases       []string // exported alias var names in the reactive package (shown in parens)
	reactiveExtra string   // optional non-tag reactive display (e.g. "`kitex.Text`, `kitex.Textf`")
	imperative    []string // exported constructor func names in the imperative element package
	impNote       string   // optional trailing note on imperative column (e.g. " (or `string`)")
	docOverride   string   // optional description override when combining unrelated tags
}

type portCatalog struct {
	reactivePkg   string
	imperativePkg string
	rows          []elementRowSpec
}

var portCatalogs = map[string]portCatalog{
	"term": {
		reactivePkg:   "term",
		imperativePkg: "term/element",
		rows: []elementRowSpec{
			{reactive: []string{"Box"}, aliases: []string{"Div"}, imperative: []string{"Box"}},
			{reactive: []string{"Canvas"}, imperative: []string{"Canvas"}},
			{reactive: []string{"Span"}, imperative: []string{"Span"}},
			{
				reactiveExtra: "`kitex.Text`, `kitex.Textf`",
				imperative:    []string{"Text"},
				impNote:       " (or `string`)",
				docOverride:   "Text leaf node; update containers in place with `.SetText(...)`.",
			},
			{reactive: []string{"Br"}, imperative: []string{"Br"}},
			{reactive: []string{"Label"}, imperative: []string{"Label"}},
			{reactive: []string{"Button"}, imperative: []string{"Button"}},
			{reactive: []string{"Input"}, imperative: []string{"Input"}},
			{reactive: []string{"TextArea"}, aliases: []string{"Textarea"}, imperative: []string{"TextArea"}},
			{reactive: []string{"Checkbox"}, imperative: []string{"Checkbox"}},
			{reactive: []string{"RadioGroup", "Radio"}, imperative: []string{"RadioGroup", "Radio"}},
			{reactive: []string{"Select", "Option"}, imperative: []string{"Select", "Option"}},
			{reactive: []string{"Form"}, imperative: []string{"Form"}},
			{
				reactive:    []string{"UL", "OL", "LI"},
				imperative:  []string{"UL", "OL", "LI"},
				docOverride: "Bulleted (`UL`) and numbered (`OL`) lists of `LI` items.",
			},
			{
				reactive:   []string{"Table", "THead", "TBody", "TFoot", "TR", "TH", "TD"},
				imperative: []string{"Table", "THead", "TBody", "TFoot", "TR", "TH", "TD"},
			},
			{reactive: []string{"Overlay"}, imperative: []string{"Overlay"}},
			{reactive: []string{"Dialog"}, imperative: []string{"Dialog"}},
		},
	},
	"gfx": {
		reactivePkg:   "gfx",
		imperativePkg: "gfx/element",
		rows: []elementRowSpec{
			{reactive: []string{"View"}, aliases: []string{"Div"}, imperative: []string{"View"}},
			{reactive: []string{"Text"}, imperative: []string{"Text"}},
			{reactive: []string{"Span"}, imperative: []string{"Span"}},
			{reactive: []string{"Br"}, imperative: []string{"Br"}},
			{reactive: []string{"Label"}, imperative: []string{"Label"}},
			{reactive: []string{"Button"}, imperative: []string{"Button"}},
			{reactive: []string{"TextInput"}, imperative: []string{"TextInput"}},
			{reactive: []string{"TextArea"}, imperative: []string{"TextArea"}},
			{reactive: []string{"Checkbox"}, imperative: []string{"Checkbox"}},
			{reactive: []string{"RadioGroup", "Radio"}, imperative: []string{"RadioGroup", "Radio"}},
			{reactive: []string{"Select", "SelectOption"}, imperative: []string{"Select", "Option"}},
			{reactive: []string{"Progress"}, imperative: []string{"Progress"}},
			{reactive: []string{"Image"}, imperative: []string{"Image"}},
			{
				reactive:    []string{"UL", "OL", "LI"},
				imperative:  []string{"UL", "OL", "LI"},
				docOverride: "Bulleted (`UL`) and numbered (`OL`) lists of `LI` items.",
			},
			{
				reactive:   []string{"Table", "THead", "TBody", "TFoot", "TR", "TH", "TD"},
				imperative: []string{"Table", "THead", "TBody", "TFoot", "TR", "TH", "TD"},
			},
			{reactive: []string{"Overlay"}, imperative: []string{"Overlay"}},
			{reactive: []string{"Dialog"}, imperative: []string{"Dialog"}},
		},
	},
}

func (g *ElementsGenerator) Render(req Request) (string, error) {
	port := strings.TrimSpace(req.Args["port"])
	if port == "" {
		return "", fmt.Errorf(`elements directive requires port="term" or port="gfx"`)
	}
	cat, ok := portCatalogs[port]
	if !ok {
		return "", fmt.Errorf("unknown port %q (expected term or gfx)", port)
	}

	rPkg, err := req.Packages.Load(cat.reactivePkg)
	if err != nil {
		return "", err
	}
	iPkg, err := req.Packages.Load(cat.imperativePkg)
	if err != nil {
		return "", err
	}

	discoveredTags := discoverPortTags(rPkg)
	covered := make(map[string]bool, len(discoveredTags))

	var b strings.Builder
	b.WriteString("| Reactive tag (Kitex) | Imperative (`element`) | Use it for |\n")
	b.WriteString("| --- | --- | --- |\n")

	for _, row := range cat.rows {
		for _, name := range row.reactive {
			if _, exists := rPkg.Vars[name]; !exists {
				return "", fmt.Errorf("catalog references reactive tag %s.%s, not found in package %s", rPkg.Name, name, cat.reactivePkg)
			}
			covered[name] = true
		}
		for _, alias := range row.aliases {
			if _, exists := rPkg.Vars[alias]; !exists {
				return "", fmt.Errorf("catalog references reactive alias %s.%s, not found in package %s", rPkg.Name, alias, cat.reactivePkg)
			}
			covered[alias] = true
		}
		for _, ctor := range row.imperative {
			if _, exists := iPkg.Funcs[ctor]; !exists {
				return "", fmt.Errorf("catalog references imperative constructor element.%s, not found in package %s", ctor, cat.imperativePkg)
			}
		}

		reactiveCell := formatReactiveCell(rPkg.Name, row)
		impCell := formatImperativeCell(row)
		desc := row.docOverride
		if desc == "" && len(row.reactive) > 0 {
			primary := row.reactive[0]
			desc = FormatDoc(rPkg.Vars[primary].Doc, primary)
		}
		if desc == "" {
			return "", fmt.Errorf("missing Go doc comment for element row %q in %s", reactiveCell, cat.reactivePkg)
		}
		fmt.Fprintf(&b, "| %s | %s | %s |\n", reactiveCell, impCell, desc)
	}

	var missing []string
	for name := range discoveredTags {
		if !covered[name] {
			missing = append(missing, rPkg.Name+"."+name)
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		return "", fmt.Errorf("exported element tag(s) missing from genref %q catalog: %s", port, strings.Join(missing, ", "))
	}

	return strings.TrimRight(b.String(), "\n"), nil
}

func formatReactiveCell(pkgName string, row elementRowSpec) string {
	if row.reactiveExtra != "" {
		return row.reactiveExtra
	}
	parts := make([]string, 0, len(row.reactive))
	for _, name := range row.reactive {
		parts = append(parts, fmt.Sprintf("`%s.%s`", pkgName, name))
	}
	cell := strings.Join(parts, ", ")
	if len(row.aliases) > 0 {
		aliasParts := make([]string, 0, len(row.aliases))
		for _, a := range row.aliases {
			aliasParts = append(aliasParts, fmt.Sprintf("`%s.%s`", pkgName, a))
		}
		cell += " (" + strings.Join(aliasParts, ", ") + ")"
	}
	return cell
}

func formatImperativeCell(row elementRowSpec) string {
	parts := make([]string, 0, len(row.imperative))
	for _, ctor := range row.imperative {
		parts = append(parts, fmt.Sprintf("`element.%s`", ctor))
	}
	return strings.Join(parts, ", ") + row.impNote
}

// discoverPortTags finds all exported tag constructors and direct aliases to them
// in a port's root package (e.g. var Button = newContainerTag... / registerContainer... / var Div = View).
func discoverPortTags(pkg *PackageInfo) map[string]bool {
	tags := make(map[string]bool)
	for name, v := range pkg.Vars {
		if isTagInitCall(v.Init) {
			tags[name] = true
		}
	}
	// Include direct aliases pointing to a discovered tag (e.g. var Div = View, var Textarea = TextArea).
	for {
		added := false
		for name, v := range pkg.Vars {
			if tags[name] {
				continue
			}
			if ident, ok := v.Init.(*ast.Ident); ok && tags[ident.Name] {
				tags[name] = true
				added = true
			}
		}
		if !added {
			break
		}
	}
	return tags
}

func isTagInitCall(expr ast.Expr) bool {
	call, ok := expr.(*ast.CallExpr)
	if !ok {
		return false
	}
	fn := call.Fun
	// Unwrap generic instantiation (newContainerTag[BoxProps] or newLeafTag[InputProps]).
	switch x := fn.(type) {
	case *ast.IndexExpr:
		fn = x.X
	case *ast.IndexListExpr:
		fn = x.X
	}
	ident, ok := fn.(*ast.Ident)
	if !ok {
		return false
	}
	switch ident.Name {
	case "newContainerTag", "newLeafTag", "registerContainer":
		return true
	default:
		return false
	}
}
