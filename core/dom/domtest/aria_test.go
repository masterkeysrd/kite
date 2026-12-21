package domtest_test

import (
	"iter"
	"maps"
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/dom/domtest"
)

type ariaDoc struct {
	dom.Document
	byID map[string]dom.Element
}

func (d *ariaDoc) GetElementByID(id string) dom.Element { return d.byID[id] }

func (d *ariaDoc) Overlays() iter.Seq[dom.Element] { return func(func(dom.Element) bool) {} }

func (d *ariaDoc) ChildNodes() iter.Seq[dom.Node] {
	var nodes []dom.Node
	for _, id := range slices.Sorted(maps.Keys(d.byID)) {
		if el := d.byID[id]; el.ParentElement() == nil {
			nodes = append(nodes, el)
		}
	}

	return slices.Values(nodes)
}

type ariaEl struct {
	dom.Element
	doc      *ariaDoc
	id       string
	text     string
	attrs    map[string]string
	parent   dom.Element
	children []dom.Node
}

func (e *ariaEl) ID() string                     { return e.id }
func (e *ariaEl) TagName() string                { return "box" }
func (e *ariaEl) TextContent() string            { return e.text }
func (e *ariaEl) OwnerDocument() dom.Document    { return e.doc }
func (e *ariaEl) ParentElement() dom.Element     { return e.parent }
func (e *ariaEl) Parent() dom.Node               { return nil }
func (e *ariaEl) ChildNodes() iter.Seq[dom.Node] { return slices.Values(e.children) }
func (e *ariaEl) HasAttributes() bool            { return len(e.attrs) > 0 }
func (e *ariaEl) Inert() bool {
	_, ok := e.attrs["inert"]

	return ok
}
func (e *ariaEl) HasAttribute(n string) bool {
	_, ok := e.attrs[n]

	return ok
}
func (e *ariaEl) Attribute(n string) (string, bool) {
	v, ok := e.attrs[n]

	return v, ok
}

func newAriaDoc() *ariaDoc { return &ariaDoc{byID: map[string]dom.Element{}} }

func (d *ariaDoc) add(id, text string, parent *ariaEl, attrs ...string) *ariaEl {
	el := &ariaEl{doc: d, id: id, text: text, attrs: map[string]string{}}
	for i := 0; i+1 < len(attrs); i += 2 {
		el.attrs[attrs[i]] = attrs[i+1]
	}

	if parent != nil {
		el.parent = parent
		parent.children = append(parent.children, el)
	}

	d.byID[id] = el

	return el
}

func TestARIAMatchers(t *testing.T) {
	doc := newAriaDoc()
	doc.add("desc", "Helpful", nil)

	domtest.Expect(t, doc.add("btn", "", nil,
		"role", "button", "aria-pressed", "true", "aria-describedby", "desc",
		"aria-busy", "true",
	)).
		ToHaveRole(dom.RoleButton).
		ToBePressed().
		ToBeEnabled().
		ToBeBusy().
		ToHaveAccessibleDescription("Helpful")

	domtest.Expect(t, doc.add("exp", "", nil, "aria-expanded", "true")).ToBeExpanded()
	domtest.Expect(t, doc.add("col", "", nil, "aria-expanded", "false")).ToBeCollapsed()
	domtest.Expect(t, doc.add("sel", "", nil, "aria-selected", "true")).ToBeSelected()
	domtest.Expect(t, doc.add("mix", "", nil, "aria-checked", "mixed")).ToBeMixed()
	domtest.Expect(t, doc.add("dis", "", nil, "aria-disabled", "true")).ToBeDisabled(true)
	domtest.Expect(t, doc.add("val", "", nil, "aria-valuenow", "4.5")).ToHaveValueNow(4.5)
}

type recorder struct {
	testing.TB
	errors int
}

func (r *recorder) Helper() {}

func (r *recorder) Errorf(string, ...any) { r.errors++ }

func TestARIAMatchersReportFailures(t *testing.T) {
	doc := newAriaDoc()
	rec := &recorder{TB: t}

	domtest.Expect(rec, doc.add("plain", "", nil)).
		ToBeExpanded().ToBeCollapsed().ToBeSelected().ToBeMixed().ToBePressed().
		ToBeBusy().ToHaveValueNow(1).ToHaveRole(dom.RoleButton)

	if rec.errors != 8 {
		t.Errorf("errors = %d, want 8", rec.errors)
	}
}

func TestQueriesSkipAriaHidden(t *testing.T) {
	doc := newAriaDoc()
	hidden := doc.add("h", "", nil, "role", "button", "aria-label", "Go", "aria-hidden", "true")
	shown := doc.add("s", "", nil, "role", "button", "aria-label", "Go")
	doc.add("c", "", hidden, "role", "button", "aria-label", "Go")

	queries := domtest.Within(doc)

	roles := queries.QueryAllByRole(dom.RoleButton, "Go")
	if len(roles) != 1 || roles[0] != dom.Element(shown) {
		t.Errorf("role matches = %v, want only the visible button", roles)
	}

	labels := queries.QueryAllByLabelText("Go")
	if len(labels) != 1 || labels[0] != dom.Element(shown) {
		t.Errorf("label matches = %v, want only the visible button", labels)
	}
}

func TestQueriesSkipInert(t *testing.T) {
	doc := newAriaDoc()
	wrapper := doc.add("w", "", nil, "inert", "")
	doc.add("c", "", wrapper, "role", "button", "aria-label", "Go")
	shown := doc.add("s", "", nil, "role", "button", "aria-label", "Go")

	queries := domtest.Within(doc)

	roles := queries.QueryAllByRole(dom.RoleButton, "Go")
	if len(roles) != 1 || roles[0] != dom.Element(shown) {
		t.Errorf("role matches = %v, want only the interactive button", roles)
	}

	labels := queries.QueryAllByLabelText("Go")
	if len(labels) != 1 || labels[0] != dom.Element(shown) {
		t.Errorf("label matches = %v, want only the interactive button", labels)
	}
}
