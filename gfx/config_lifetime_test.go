package gfx

import (
	"go/ast"
	"go/parser"
	"go/token"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

// configLifetimes classifies every WindowConfig and PanelConfig field. An
// empty setter means the field is applied at creation only; otherwise the
// field is live and the value names its setter on the handle type. Adding a
// config field fails TestConfigFieldLifetimes until it is listed here.
var configLifetimes = map[string]map[string]string{
	"WindowConfig": {
		"Title":                 "SetTitle",
		"Width":                 "",
		"Height":                "",
		"MinWidth":              "",
		"MinHeight":             "",
		"FixedSize":             "",
		"Frameless":             "",
		"TitleBarStyle":         "SetTitleBarStyle",
		"Hidden":                "",
		"ClearColor":            "",
		"Backdrop":              "SetBackdrop",
		"ColorSchemePreference": "SetColorSchemePreference",
		"Transparent":           "",
		"AppMenu":               "SetAppMenu",
		"AppMenuPreference":     "SetAppMenuPreference",
		"ContextMenuPreference": "SetContextMenuPreference",
		"CanvasID":              "",
		"MacOS":                 "",
		"Windows":               "",
		"Linux":                 "",
	},
	"PanelConfig": {
		"Width":                 "",
		"Height":                "",
		"AutoHeight":            "",
		"ClearColor":            "",
		"Backdrop":              "SetBackdrop",
		"ColorSchemePreference": "SetColorSchemePreference",
		"Transparent":           "",
		"StayOpenOnBlur":        "",
		"Pinned":                "SetPinned",
		"StartVisible":          "",
		"MacOS":                 "",
		"Windows":               "",
		"Linux":                 "",
	},
}

var (
	creationDoc = regexp.MustCompile(`\(creation\)`)
	liveDoc     = regexp.MustCompile(`\(live: \[(\w+)\.(\w+)\]\)`)
)

func TestConfigFieldLifetimes(t *testing.T) {
	tests := []struct {
		name   string
		cfg    reflect.Type
		handle reflect.Type
	}{
		{"WindowConfig", reflect.TypeFor[WindowConfig](), reflect.TypeFor[*WindowHandle]()},
		{"PanelConfig", reflect.TypeFor[PanelConfig](), reflect.TypeFor[*PanelHandle]()},
	}
	docs := configFieldDocs(t)
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			table := configLifetimes[tc.name]
			seen := make(map[string]bool)
			for f := range tc.cfg.Fields() {
				seen[f.Name] = true
				setter, ok := table[f.Name]
				if !ok {
					t.Errorf("field %s is unclassified: add it to configLifetimes as "+
						"creation-only or live with its setter", f.Name)
					continue
				}
				if setter != "" {
					if _, ok := tc.handle.MethodByName(setter); !ok {
						t.Errorf("live field %s: %s has no method %s",
							f.Name, tc.handle, setter)
					}
				}
				checkLifetimeDoc(t, tc.name, f.Name, setter, docs[tc.name][f.Name])
			}
			for name := range table {
				if !seen[name] {
					t.Errorf("configLifetimes lists %s.%s, which does not exist",
						tc.name, name)
				}
			}
		})
	}
}

func checkLifetimeDoc(t *testing.T, cfg, field, setter, doc string) {
	t.Helper()
	handle := strings.TrimSuffix(cfg, "Config") + "Handle"
	if setter == "" {
		if !creationDoc.MatchString(doc) || liveDoc.MatchString(doc) {
			t.Errorf("%s.%s is creation-only: its doc comment must say %q and not "+
				"name a setter, got %q", cfg, field, "(creation)", doc)
		}
		return
	}
	want := "[" + handle + "." + setter + "]"
	m := liveDoc.FindStringSubmatch(doc)
	if m == nil || m[1]+"."+m[2] != handle+"."+setter {
		t.Errorf("%s.%s is live: its doc comment must say (live: %s), got %q",
			cfg, field, want, doc)
	}
}

func configFieldDocs(t *testing.T) map[string]map[string]string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "config.go", nil, parser.ParseComments)
	if err != nil {
		t.Fatalf("parse config.go: %v", err)
	}
	out := make(map[string]map[string]string)
	for _, decl := range file.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok {
			continue
		}
		for _, spec := range gd.Specs {
			ts, ok := spec.(*ast.TypeSpec)
			if !ok {
				continue
			}
			st, ok := ts.Type.(*ast.StructType)
			if !ok || configLifetimes[ts.Name.Name] == nil {
				continue
			}
			fields := make(map[string]string)
			for _, f := range st.Fields.List {
				doc := strings.Join(strings.Fields(f.Doc.Text()), " ")
				for _, n := range f.Names {
					fields[n.Name] = doc
				}
			}
			out[ts.Name.Name] = fields
		}
	}
	return out
}
