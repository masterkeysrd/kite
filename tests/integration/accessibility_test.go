package integration_test

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/gfx"
	g "github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/term"
	s "github.com/masterkeysrd/kite/term/element"
)

func TestImplicitRoles(t *testing.T) {
	for _, tc := range []struct {
		role dom.Role
		term dom.Element
		gfx  dom.Element
	}{
		{dom.RoleGeneric, s.NewBody(), g.Text("")},
		{dom.RoleGeneric, s.Box(), g.Box()},
		{dom.RoleGeneric, s.Span(), g.Span()},
		{dom.RoleGeneric, s.Label(), g.Label()},
		{dom.RoleGeneric, s.Overlay(nil), g.Overlay()},
		{dom.RolePresentation, s.Br(), g.Br()},
		{dom.RoleForm, s.Form(), nil},
		{dom.RoleButton, s.Button(), g.Button()},
		{dom.RoleCheckbox, s.Checkbox(false), g.Checkbox(false)},
		{dom.RoleRadio, s.Radio(""), g.Radio("")},
		{dom.RoleRadioGroup, s.RadioGroup(), g.RadioGroup()},
		{dom.RoleTextbox, s.Input(""), g.TextInput("")},
		{dom.RoleTextbox, s.TextArea(""), g.TextArea("")},
		{dom.RoleCombobox, s.Select(), g.Select()},
		{dom.RoleOption, s.Option("A", "a"), g.Option("a", "A")},
		{dom.RoleDialog, s.Dialog(), g.Dialog()},
		{dom.RoleProgressBar, nil, g.Progress(0)},
		{dom.RoleImage, s.Canvas(1, 1, s.CanvasBlock), g.Image(nil)},
		{dom.RoleList, s.UL(), g.UL()},
		{dom.RoleList, s.OL(), g.OL()},
		{dom.RoleListItem, s.LI(), g.LI()},
		{dom.RoleTable, s.Table(), g.Table()},
		{dom.RoleRowGroup, s.THead(), g.THead()},
		{dom.RoleRowGroup, s.TBody(), g.TBody()},
		{dom.RoleRowGroup, s.TFoot(), g.TFoot()},
		{dom.RoleRow, s.TR(), g.TR()},
		{dom.RoleCell, s.TD(), g.TD()},
		{dom.RoleColumnHeader, s.TH(), g.TH()},
	} {
		for _, el := range []dom.Element{tc.term, tc.gfx} {
			if el == nil {
				continue
			}
			el.RemoveAttribute("role")
			if got := dom.RoleOf(el); got != tc.role {
				t.Errorf("%T <%s>: role %q, want %q", el, el.TagName(), got, tc.role)
			}
			el.SetAttribute("role", "region")
			if got := dom.RoleOf(el); got != dom.RoleRegion {
				t.Errorf("%T: override = %q, want region", el, got)
			}
		}
	}
}

func TestAccessibleName(t *testing.T) {
	for _, tc := range []struct {
		doc    dom.Document
		button dom.Element
		field  dom.Element
		label  dom.Element
		wrap   dom.Element
		option dom.Element
	}{
		{
			doc:    term.NewDocument(),
			button: s.Button("Save"),
			field:  s.Input("private"),
			label:  s.Label("Confirm").For("ok"),
			wrap:   s.Label("User  name"),
			option: s.Option("Red", "r"),
		},
		{
			doc:    gfx.NewDocument(),
			button: g.Button("Save"),
			field:  g.TextInput("private"),
			label:  g.Label("Confirm").For("ok"),
			wrap:   g.Label("User  name"),
			option: g.Option("r", "Red"),
		},
	} {
		check := func(el dom.Element, want string) {
			t.Helper()
			if got := dom.AccessibleName(el); got != want {
				t.Errorf("%T: name %q, want %q", el, got, want)
			}
		}
		check(tc.button, "Save")
		check(tc.field, "")
		check(tc.option, "Red")
		doc := tc.doc
		tc.button.SetID("ok")
		tc.wrap.AppendChild(tc.field)
		for _, el := range []dom.Element{tc.label, tc.button, tc.wrap} {
			doc.Body().AppendChild(el)
		}
		check(tc.field, "User name")
		check(tc.button, "Confirm")
		tc.button.SetAttribute("aria-label", "Send")
		check(tc.button, "Send")
	}
}
