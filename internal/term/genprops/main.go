package main

import (
	"bytes"
	"fmt"
	"go/format"
	"os"
)

type field struct {
	name string
	typ  string
}

type propSpec struct {
	name   string
	doc    string
	custom []field
}

var baseFields = []field{
	{"Attributes", "map[string]string"},
	{"Key", "string"},
	{"ID", "string"},
	{"Class", "string"},
	{"Style", "style.Style"},
	{"Hidden", "bool"},
	{"Disabled", "bool"},
	{"CursorNavigable", "bool"},
	{"OnKeyDown", "func(*event.KeyEvent)"},
	{"OnKeyDownCapture", "func(*event.KeyEvent)"},
	{"OnKeyUp", "func(*event.KeyEvent)"},
	{"OnKeyUpCapture", "func(*event.KeyEvent)"},
	{"OnKeyPress", "func(*event.KeyEvent)"},
	{"OnKeyPressCapture", "func(*event.KeyEvent)"},
	{"OnMouseDown", "func(*event.MouseEvent)"},
	{"OnMouseDownCapture", "func(*event.MouseEvent)"},
	{"OnMouseUp", "func(*event.MouseEvent)"},
	{"OnMouseUpCapture", "func(*event.MouseEvent)"},
	{"OnMouseMove", "func(*event.MouseEvent)"},
	{"OnMouseMoveCapture", "func(*event.MouseEvent)"},
	{"OnClick", "func(*event.MouseEvent)"},
	{"OnClickCapture", "func(*event.MouseEvent)"},
	{"OnDrag", "func(*event.MouseEvent)"},
	{"OnDragCapture", "func(*event.MouseEvent)"},
	{"OnWheel", "func(*event.WheelEvent)"},
	{"OnWheelCapture", "func(*event.WheelEvent)"},
	{"OnFocus", "func(*event.FocusEvent)"},
	{"OnFocusCapture", "func(*event.FocusEvent)"},
	{"OnBlur", "func(*event.FocusEvent)"},
	{"OnBlurCapture", "func(*event.FocusEvent)"},
	{"OnFocusIn", "func(*event.FocusEvent)"},
	{"OnFocusInCapture", "func(*event.FocusEvent)"},
	{"OnFocusOut", "func(*event.FocusEvent)"},
	{"OnFocusOutCapture", "func(*event.FocusEvent)"},
	{"OnChange", "func(*event.ChangeEvent)"},
	{"OnChangeCapture", "func(*event.ChangeEvent)"},
	{"OnInput", "func(*event.InputEvent)"},
	{"OnInputCapture", "func(*event.InputEvent)"},
	{"OnScroll", "func(*event.ScrollEvent)"},
	{"OnScrollCapture", "func(*event.ScrollEvent)"},
	{"OnSelectionChange", "func(*event.SelectionChangeEvent)"},
	{"OnSelectionChangeCapture", "func(*event.SelectionChangeEvent)"},
	{"OnPaste", "func(*event.ClipboardEvent)"},
	{"OnPasteCapture", "func(*event.ClipboardEvent)"},
	{"OnCopy", "func(*event.ClipboardEvent)"},
	{"OnCopyCapture", "func(*event.ClipboardEvent)"},
	{"OnCut", "func(*event.ClipboardEvent)"},
	{"OnCutCapture", "func(*event.ClipboardEvent)"},
	{"OnMouseEnter", "func(*event.MouseEvent)"},
	{"OnMouseLeave", "func(*event.MouseEvent)"},
	{"OnMouseOver", "func(*event.MouseEvent)"},
	{"OnMouseOverCapture", "func(*event.MouseEvent)"},
	{"OnMouseOut", "func(*event.MouseEvent)"},
	{"OnMouseOutCapture", "func(*event.MouseEvent)"},
	{"Ref", "kitex.RefSetter"},
}

var specs = []propSpec{
	{
		name:   "LabelProps",
		doc:    "LabelProps specifies attributes for Label elements.",
		custom: []field{{"For", "string"}},
	},
	{
		name: "ButtonProps",
		doc:  "ButtonProps specifies attributes for Button elements.",
		custom: []field{
			{"OnPress", "func()"},
			{"Active", "bool"},
			{"Type", "string"},
		},
	},
	{
		name: "CheckboxProps",
		doc:  "CheckboxProps specifies attributes for Checkbox elements.",
		custom: []field{
			{"Checked", "bool"},
			{"OnCheckedChange", "func(bool)"},
			{"UncheckedGlyph", "string"},
			{"CheckedGlyph", "string"},
			{"Name", "string"},
		},
	},
	{
		name: "RadioGroupProps",
		doc:  "RadioGroupProps specifies attributes for RadioGroup elements.",
		custom: []field{
			{"Value", "string"},
			{"OnValueChange", "func(string)"},
		},
	},
	{
		name: "RadioProps",
		doc:  "RadioProps specifies attributes for Radio elements.",
		custom: []field{
			{"Value", "string"},
			{"UncheckedGlyph", "string"},
			{"CheckedGlyph", "string"},
			{"Name", "string"},
		},
	},
	{
		name: "SelectProps",
		doc:  "SelectProps specifies attributes for Select elements.",
		custom: []field{
			{"Value", "string"},
			{"OnValueChange", "func(string)"},
			{"Name", "string"},
		},
	},
	{
		name: "OptionProps",
		doc:  "OptionProps specifies attributes for Option elements.",
		custom: []field{
			{"Text", "string"},
			{"Value", "string"},
		},
	},
	{
		name: "InputProps",
		doc:  "InputProps specifies attributes for Input elements.",
		custom: []field{
			{"OnValueChange", "func(string)"},
			{"Value", "string"},
			{"Name", "string"},
			{"Placeholder", "string"},
			{"PlaceholderStyle", "style.Style"},
			{"Mask", "rune"},
			{"Password", "bool"},
		},
	},
	{
		name: "TextAreaProps",
		doc:  "TextAreaProps specifies attributes for TextArea elements.",
		custom: []field{
			{"OnValueChange", "func(string)"},
			{"Value", "string"},
			{"Name", "string"},
			{"Placeholder", "string"},
			{"PlaceholderStyle", "style.Style"},
		},
	},
	{
		name: "TDProps",
		doc:  "TDProps specifies attributes for TD elements.",
		custom: []field{
			{"ColSpan", "int"},
			{"RowSpan", "int"},
		},
	},
	{
		name: "OverlayProps",
		doc:  "OverlayProps specifies attributes for Overlay elements.",
		custom: []field{
			{"Anchor", "dom.Element"},
			{"ZIndex", "int"},
			{"Placement", "geom.Placement"},
			{"Flip", "bool"},
		},
	},
	{
		name: "DialogProps",
		doc:  "DialogProps specifies attributes for Dialog elements.",
		custom: []field{
			{"ZIndex", "int"},
		},
	},
	{
		name: "FormProps",
		doc:  "FormProps specifies attributes for Form elements.",
		custom: []field{
			{"OnSubmit", "func(map[string]any)"},
		},
	},
}

func main() {
	generate("term", "props_gen.go")
	generate("vdom", "../internal/term/vdom/props_gen.go")
}

func generate(pkg, path string) {
	var buf bytes.Buffer
	buf.WriteString("// Code generated by go generate ./term; DO NOT EDIT.\n\n")
	fmt.Fprintf(&buf, "package %s\n\n", pkg)
	buf.WriteString("import (\n\t\"github.com/masterkeysrd/kite/kitex\"\n")
	buf.WriteString("\t\"github.com/masterkeysrd/kite/core/dom\"\n")
	buf.WriteString("\t\"github.com/masterkeysrd/kite/core/event\"\n")
	buf.WriteString("\t\"github.com/masterkeysrd/kite/core/geom\"\n")
	buf.WriteString("\t\"github.com/masterkeysrd/kite/term/style\"\n")
	buf.WriteString(")\n\n")

	for _, s := range specs {
		fmt.Fprintf(&buf, "// %s\n", s.doc)
		fmt.Fprintf(&buf, "type %s struct {\n", s.name)
		for _, f := range baseFields {
			fmt.Fprintf(&buf, "\t%s %s\n", f.name, f.typ)
		}
		for _, f := range s.custom {
			fmt.Fprintf(&buf, "\t%s %s\n", f.name, f.typ)
		}
		buf.WriteString("}\n\n")

		fmt.Fprintf(&buf, "func (p %s) elementProps() ElementProps {\n", s.name)
		buf.WriteString("\treturn ElementProps{\n")
		for _, f := range baseFields {
			fmt.Fprintf(&buf, "\t\t%s: p.%s,\n", f.name, f.name)
		}
		buf.WriteString("\t}\n")
		buf.WriteString("}\n\n")

		if pkg == "vdom" {
			continue
		}
		fmt.Fprintf(&buf, "func (p %s) HostRef() kitex.RefSetter {\n", s.name)
		buf.WriteString("\treturn p.Ref\n")
		buf.WriteString("}\n\n")

		fmt.Fprintf(&buf, "func (p %s) withStyle(s style.Style) %s {\n", s.name, s.name)
		buf.WriteString("\tp.Style = s\n")
		buf.WriteString("\treturn p\n")
		buf.WriteString("}\n\n")
	}

	formatted, err := format.Source(buf.Bytes())
	if err != nil {
		fmt.Fprintf(os.Stderr, "format.Source failed: %v\n", err)
		os.Exit(1)
	}

	if err := os.WriteFile(path, formatted, 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "WriteFile failed: %v\n", err)
		os.Exit(1)
	}
}
