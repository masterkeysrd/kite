package dom_test

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/domtest"
)

func newDoc(t *testing.T) (dom.Document, *domtest.StandaloneHost) {
	t.Helper()

	doc := internaldom.NewDocument()
	host := domtest.NewStandaloneHost(doc, nil, nil)
	internaldom.BindHost(doc, host)

	return doc, host
}

func add(doc dom.Document, tag, id string, attrs ...string) dom.Element {
	el := doc.CreateElement(tag)
	if id != "" {
		el.SetID(id)
	}

	for i := 0; i+1 < len(attrs); i += 2 {
		el.SetAttribute(attrs[i], attrs[i+1])
	}

	doc.Body().Append(el)

	return el
}

type checkControl struct {
	dom.Element
	checked  bool
	disabled bool
}

func (c checkControl) Checked() bool    { return c.checked }
func (c checkControl) IsDisabled() bool { return c.disabled }

func TestRoleConstants(t *testing.T) {
	roles := map[dom.Role]string{
		dom.RoleBanner: "banner", dom.RoleComplementary: "complementary",
		dom.RoleContentInfo: "contentinfo", dom.RoleMain: "main",
		dom.RoleNavigation: "navigation", dom.RoleSearch: "search",
		dom.RoleAlert: "alert", dom.RoleAlertDialog: "alertdialog",
		dom.RoleLink: "link", dom.RoleHeading: "heading", dom.RoleSlider: "slider",
		dom.RoleSpinButton: "spinbutton", dom.RoleSwitch: "switch", dom.RoleTree: "tree",
		dom.RoleTreeItem: "treeitem", dom.RoleGrid: "grid", dom.RoleGridCell: "gridcell",
		dom.RoleMenuItemCheckbox: "menuitemcheckbox", dom.RoleMenuItemRadio: "menuitemradio",
		dom.RoleSeparator: "separator", dom.RoleStatus: "status", dom.RoleTimer: "timer",
		dom.RoleToolbar: "toolbar", dom.RoleTooltip: "tooltip", dom.RoleMeter: "meter",
		dom.RoleScrollBar: "scrollbar", dom.RoleSearchBox: "searchbox", dom.RoleNone: "none",
		dom.RoleGroup: "group", dom.RoleArticle: "article", dom.RoleFeed: "feed",
		dom.RoleFigure: "figure", dom.RoleMath: "math", dom.RoleNote: "note",
		dom.RoleDocument: "document", dom.RoleApplication: "application",
		dom.RoleRowHeader: "rowheader",
	}

	doc, _ := newDoc(t)
	for role, want := range roles {
		if string(role) != want {
			t.Errorf("role %q, want %q", role, want)
		}

		el := add(doc, "box", "", "role", " "+want+" ")
		if got := dom.RoleOf(el); got != role {
			t.Errorf("RoleOf(role=%q) = %q", want, got)
		}
	}
}

func TestAriaOfExplicit(t *testing.T) {
	doc, _ := newDoc(t)
	target := add(doc, "box", "target")
	other := add(doc, "box", "other")
	el := add(doc, "box", "el",
		"role", "slider",
		"aria-checked", " MIXED ",
		"aria-pressed", "true",
		"aria-expanded", "false",
		"aria-selected", "true",
		"aria-live", "Polite",
		"aria-orientation", "vertical",
		"aria-haspopup", "dialog",
		"aria-invalid", "spelling",
		"aria-current", "page",
		"aria-sort", "descending",
		"aria-level", "3",
		"aria-posinset", "2",
		"aria-setsize", "9",
		"aria-rowcount", "-1",
		"aria-colcount", "4",
		"aria-rowindex", "5",
		"aria-colindex", "6",
		"aria-valuenow", "7.5",
		"aria-valuemin", "0",
		"aria-valuemax", "10",
		"aria-valuetext", " medium ",
		"aria-roledescription", "dial",
		"aria-placeholder", "type",
		"aria-keyshortcuts", "Alt+K",
		"aria-hidden", "true",
		"aria-disabled", "true",
		"aria-readonly", "true",
		"aria-required", "true",
		"aria-modal", "true",
		"aria-busy", "true",
		"aria-multiline", "true",
		"aria-multiselectable", "true",
		"aria-atomic", "true",
		"aria-activedescendant", "target",
		"aria-controls", "target missing other target",
		"aria-owns", "other",
		"aria-errormessage", "target",
	)

	got := dom.AriaOf(el)
	if got.Role != dom.RoleSlider || got.Checked != dom.CheckedMixed ||
		got.Pressed != dom.PressedTrue || got.Expanded != dom.ExpandedFalse ||
		got.Selected != dom.SelectedTrue || got.Live != dom.LivePolite ||
		got.Orientation != dom.AriaOrientationVertical ||
		got.HasPopup != dom.AriaHasPopupDialog || got.Invalid != dom.AriaInvalidSpelling ||
		got.Current != dom.AriaCurrentPage || got.Sort != dom.AriaSortDescending {
		t.Errorf("enums wrong: %+v", got)
	}

	if got.Level != 3 || got.PosInSet != 2 || got.SetSize != 9 || got.RowCount != -1 ||
		got.ColCount != 4 || got.RowIndex != 5 || got.ColIndex != 6 {
		t.Errorf("ints wrong: %+v", got)
	}

	if got.ValueNow != 7.5 || got.ValueMin != 0 || got.ValueMax != 10 ||
		!got.HasValueNow || !got.HasValueMin || !got.HasValueMax {
		t.Errorf("values wrong: %+v", got)
	}

	if got.ValueText != "medium" || got.RoleDescription != "dial" ||
		got.Placeholder != "type" || got.KeyShortcuts != "Alt+K" {
		t.Errorf("text wrong: %+v", got)
	}

	if !got.Hidden || !got.Disabled || !got.ReadOnly || !got.Required || !got.Modal ||
		!got.Busy || !got.Multiline || !got.Multiselectable || !got.Atomic {
		t.Errorf("flags wrong: %+v", got)
	}

	if got.ActiveDescendant != target {
		t.Errorf("ActiveDescendant = %v", got.ActiveDescendant)
	}

	if len(got.Controls) != 2 || got.Controls[0] != target || got.Controls[1] != other {
		t.Errorf("Controls = %v, want target, other", got.Controls)
	}

	if len(got.Owns) != 1 || len(got.ErrorMessage) != 1 || len(got.LabelledBy) != 0 {
		t.Errorf("refs wrong: %+v", got)
	}
}

func TestAriaOfZeroAndNil(t *testing.T) {
	doc, _ := newDoc(t)
	got := dom.AriaOf(add(doc, "box", ""))

	if got.Checked != dom.CheckedUnset || got.HasValueNow || got.Live != dom.LiveOff ||
		got.ActiveDescendant != nil || got.Disabled {
		t.Errorf("zero state not default: %+v", got)
	}

	if dom.AriaOf(nil).Role != "" {
		t.Error("AriaOf(nil) must be zero")
	}
}

func TestAriaOfImplicit(t *testing.T) {
	doc, _ := newDoc(t)
	base := add(doc, "box", "")

	checked := dom.AriaOf(checkControl{Element: base, checked: true, disabled: true})
	if checked.Checked != dom.CheckedTrue || !checked.Disabled {
		t.Errorf("checked control: %+v", checked)
	}

	unchecked := dom.AriaOf(checkControl{Element: base})
	if unchecked.Checked != dom.CheckedFalse || unchecked.Disabled {
		t.Errorf("unchecked control: %+v", unchecked)
	}

	live := []struct {
		role string
		attr string
		want dom.LiveMode
	}{
		{"alert", "", dom.LiveAssertive},
		{"status", "", dom.LivePolite},
		{"log", "", dom.LivePolite},
		{"alert", "polite", dom.LivePolite},
		{"alert", "off", dom.LiveOff},
		{"group", "", dom.LiveOff},
	}

	for _, tc := range live {
		el := add(doc, "box", "", "role", tc.role)
		if tc.attr != "" {
			el.SetAttribute("aria-live", tc.attr)
		}

		if got := dom.AriaOf(el).Live; got != tc.want {
			t.Errorf("role %s live %q = %v, want %v", tc.role, tc.attr, got, tc.want)
		}
	}
}

func TestAccessibleNameOrder(t *testing.T) {
	doc, _ := newDoc(t)
	add(doc, "span", "a").Append(doc.CreateTextNode("First"))
	add(doc, "span", "b").Append(doc.CreateTextNode("Second"))

	tests := []struct {
		name string
		el   dom.Element
		want string
	}{
		{
			name: "labelledby beats label",
			el:   add(doc, "box", "", "aria-labelledby", "a b missing", "aria-label", "x"),
			want: "First Second",
		},
		{
			name: "aria-label",
			el:   add(doc, "box", "", "aria-label", "  Hello   there "),
			want: "Hello there",
		},
		{
			name: "role content link",
			el:   add(doc, "box", "", "role", "link"),
			want: "",
		},
		{name: "none", el: add(doc, "box", ""), want: ""},
	}

	for _, tc := range tests {
		if got := dom.AccessibleName(tc.el); got != tc.want {
			t.Errorf("%s: name = %q, want %q", tc.name, got, tc.want)
		}
	}

	for _, role := range []string{
		"link", "heading", "switch", "treeitem", "gridcell", "rowheader", "tooltip",
		"menuitemcheckbox", "menuitemradio",
	} {
		el := add(doc, "box", "", "role", role)
		el.Append(doc.CreateTextNode(" Content "))

		if got := dom.AccessibleName(el); got != "Content" {
			t.Errorf("role %s name = %q, want Content", role, got)
		}
	}
}

func TestAccessibleNameCycles(t *testing.T) {
	doc, _ := newDoc(t)
	self := add(doc, "box", "self", "aria-labelledby", "self", "role", "button")
	self.Append(doc.CreateTextNode("Me"))

	if got := dom.AccessibleName(self); got != "Me" {
		t.Errorf("self reference = %q, want Me", got)
	}

	one := add(doc, "box", "one", "aria-labelledby", "two")
	two := add(doc, "box", "two", "aria-labelledby", "one", "aria-label", "Two")

	if got := dom.AccessibleName(one); got != "Two" {
		t.Errorf("mutual one = %q, want Two", got)
	}

	if got := dom.AccessibleName(two); got != "Two" {
		t.Errorf("mutual two = %q, want Two", got)
	}
}

func TestAccessibleDescription(t *testing.T) {
	doc, _ := newDoc(t)
	add(doc, "span", "d1").Append(doc.CreateTextNode("Alpha"))
	add(doc, "span", "d2").Append(doc.CreateTextNode("Beta"))

	both := add(doc, "box", "", "aria-describedby", "d1 d2", "aria-description", "ignored")
	if got := dom.AccessibleDescription(both); got != "Alpha Beta" {
		t.Errorf("describedby = %q", got)
	}

	plain := add(doc, "box", "", "aria-description", "  Just   text ")
	if got := dom.AccessibleDescription(plain); got != "Just text" {
		t.Errorf("description = %q", got)
	}

	cycle := add(doc, "box", "cyc", "aria-describedby", "cyc", "aria-description", "fallback")
	if got := dom.AccessibleDescription(cycle); got != "fallback" {
		t.Errorf("cycle = %q", got)
	}

	if dom.AccessibleDescription(nil) != "" {
		t.Error("nil description must be empty")
	}
}

func TestIsAriaHidden(t *testing.T) {
	doc, _ := newDoc(t)
	parent := add(doc, "box", "", "aria-hidden", " TRUE ")
	child := doc.CreateElement("box")
	parent.Append(child)
	visible := add(doc, "box", "", "aria-hidden", "false")

	if !dom.IsAriaHidden(parent) || !dom.IsAriaHidden(child) {
		t.Error("hidden subtree must be hidden")
	}

	if dom.IsAriaHidden(visible) || dom.IsAriaHidden(nil) {
		t.Error("visible and nil must not be hidden")
	}
}

func TestAriaNotify(t *testing.T) {
	doc, host := newDoc(t)
	el := add(doc, "box", "")

	doc.AriaNotify("one", dom.AriaNotifyOptions{})
	el.AriaNotify("two", dom.AriaNotifyOptions{Priority: dom.AriaNotifyHigh})

	got := host.Announcements()
	if len(got) != 2 || got[0].Text != "one" || got[1].Text != "two" ||
		got[1].Options.Priority != dom.AriaNotifyHigh {
		t.Errorf("announcements = %+v", got)
	}

	unhosted := internaldom.NewDocument()
	unhosted.AriaNotify("dropped", dom.AriaNotifyOptions{})
}

func TestWriteAria(t *testing.T) {
	doc, _ := newDoc(t)
	el := add(doc, "box", "", "aria-busy", "true", "data-x", "keep")

	dom.WriteAria(el, dom.AriaProps{
		LabelledBy: "a b",
		Checked:    dom.CheckedMixed,
		Expanded:   dom.ExpandedFalse,
		Live:       dom.LiveAssertive,
		Value:      dom.AriaRange{Set: true, Now: 2.5, Max: 10},
		Modal:      true,
	})

	want := map[string]string{
		"aria-labelledby": "a b",
		"aria-checked":    "mixed",
		"aria-expanded":   "false",
		"aria-live":       "assertive",
		"aria-valuenow":   "2.5",
		"aria-valuemin":   "0",
		"aria-valuemax":   "10",
		"aria-modal":      "true",
		"data-x":          "keep",
	}

	for name, value := range want {
		if got, _ := el.Attribute(name); got != value {
			t.Errorf("%s = %q, want %q", name, got, value)
		}
	}

	if el.HasAttribute("aria-busy") {
		t.Error("undeclared aria-busy must be removed")
	}

	dom.WriteAria(el, dom.AriaProps{})
	if el.HasAttribute("aria-checked") || el.HasAttribute("aria-valuenow") {
		t.Error("dropping props must remove their attributes")
	}
}
