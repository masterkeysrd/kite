package main

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// PropsGenerator renders a Markdown reference table for any exported Go struct
// type (such as ElementProps, TextInputProps, or OverlayConfig) using its AST
// field declarations and Go doc comments.
//
// Supported directive attributes:
//
//	pkg=<rel-dir>         Required Go package directory relative to repo root (e.g. "gfx", "term", "gfx/element").
//	type=<StructName>     Required exported struct (or alias) name in pkg.
//	omit=<BaseStruct>     Optional base struct in pkg whose fields are excluded from the table.
//	omit_suffix=<Suffix>  Optional field-name suffix to exclude (e.g. "Capture").
//	order=alpha|decl      Field ordering within each table (defaults to "alpha").
//	details="<Summary>"   Optional <details><summary>...</summary> wrapper for collapsible drawers.
type PropsGenerator struct{}

var _ Generator = (*PropsGenerator)(nil)

func (g *PropsGenerator) Name() string { return "props" }

func (g *PropsGenerator) Render(req Request) (string, error) {
	pkgDir := strings.TrimSpace(req.Args["pkg"])
	typeName := strings.TrimSpace(req.Args["type"])
	if pkgDir == "" || typeName == "" {
		return "", fmt.Errorf(`props directive requires both pkg="..." and type="..."`)
	}

	pkg, err := req.Packages.Load(pkgDir)
	if err != nil {
		return "", err
	}
	st, err := pkg.ResolveStruct(typeName)
	if err != nil {
		return "", err
	}

	omitted := make(map[string]bool)
	omitType := strings.TrimSpace(req.Args["omit"])
	if omitType != "" {
		base, err := pkg.ResolveStruct(omitType)
		if err != nil {
			return "", fmt.Errorf("resolve omit=%q: %w", omitType, err)
		}
		for _, f := range base.Fields {
			omitted[f.Name] = true
		}
	}

	omitSuffix := strings.TrimSpace(req.Args["omit_suffix"])
	suffixSkipped := 0

	var props, events []StructField
	for _, f := range st.Fields {
		if omitted[f.Name] {
			continue
		}
		if omitSuffix != "" && strings.HasSuffix(f.Name, omitSuffix) {
			suffixSkipped++
			continue
		}
		if isEventField(f) {
			events = append(events, f)
		} else {
			props = append(props, f)
		}
	}
	if len(props) == 0 && len(events) == 0 {
		return "", fmt.Errorf("%s.%s has no remaining fields after filtering", pkgDir, typeName)
	}

	order := strings.TrimSpace(req.Args["order"])
	switch order {
	case "", "alpha":
		byName := func(a, b StructField) int { return cmp.Compare(a.Name, b.Name) }
		slices.SortFunc(props, byName)
		slices.SortFunc(events, byName)
	case "decl":
		// Keep Go struct declaration order.
	default:
		return "", fmt.Errorf(`unknown order %q (expected "alpha" or "decl")`, order)
	}

	var sections []string
	if len(props) > 0 {
		tbl := renderFieldsTable("Property", props)
		if len(events) > 0 {
			sections = append(sections, "**Properties**\n\n"+tbl)
		} else {
			sections = append(sections, tbl)
		}
	}
	if len(events) > 0 {
		tbl := renderFieldsTable("Event", events)
		if suffixSkipped > 0 {
			note := fmt.Sprintf("Every bubbling event prop also has a `*%s` counterpart (%d omitted for brevity).", omitSuffix, suffixSkipped)
			if omitSuffix == "Capture" {
				note = fmt.Sprintf("Every bubbling event prop also has an `On<Event>Capture` counterpart for the capture phase (%d capture handlers omitted).", suffixSkipped)
			}
			tbl += "\n\n" + note
		}
		if len(props) > 0 {
			sections = append(sections, "**Events**\n\n"+tbl)
		} else {
			sections = append(sections, tbl)
		}
	}

	body := strings.Join(sections, "\n\n")
	if omitType != "" {
		body += fmt.Sprintf("\n\nAlso accepts all shared `%s` fields.", omitType)
	}

	if summary := strings.TrimSpace(req.Args["details"]); summary != "" {
		return fmt.Sprintf("<details>\n<summary>%s</summary>\n\n%s\n\n</details>", formatSummaryHTML(summary), body), nil
	}
	return body, nil
}

func isEventField(f StructField) bool {
	return strings.HasPrefix(f.Name, "On") && strings.HasPrefix(f.Type, "func(")
}

func renderFieldsTable(firstCol string, rows []StructField) string {
	var table strings.Builder
	fmt.Fprintf(&table, "| %s | Type | Description |\n", firstCol)
	table.WriteString("| --- | --- | --- |\n")
	for _, f := range rows {
		desc := FormatDoc(f.Doc, f.Name)
		if desc == "" {
			desc = "—"
		}
		typ := strings.ReplaceAll(f.Type, "|", `\|`)
		fmt.Fprintf(&table, "| `%s` | `%s` | %s |\n", f.Name, typ, desc)
	}
	return strings.TrimRight(table.String(), "\n")
}

// formatSummaryHTML converts backtick code spans inside an HTML <summary> tag
// into <code>...</code> elements so they render cleanly on both GitHub and Starlight.
func formatSummaryHTML(s string) string {
	var b strings.Builder
	inCode := false
	for i := 0; i < len(s); i++ {
		if s[i] == '`' {
			if inCode {
				b.WriteString("</code>")
			} else {
				b.WriteString("<code>")
			}
			inCode = !inCode
			continue
		}
		b.WriteByte(s[i])
	}
	if inCode {
		b.WriteString("</code>")
	}
	return b.String()
}
