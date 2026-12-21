package engine

import (
	"testing"

	"github.com/masterkeysrd/kite/core/a11y"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
)

// a11yFixture is a rendered document with a projector. Its root is the body,
// where projection starts.
type a11yFixture struct {
	*ixFixture
	projector *AccessibilityProjector
}

func newA11yFixture(t testing.TB) *a11yFixture {
	t.Helper()

	base := newIXFixture(t)
	base.root = base.doc.Body()

	return &a11yFixture{
		ixFixture: base,
		projector: NewAccessibilityProjector(),
	}
}

// element appends a sized box carrying attrs under parent.
func (f *a11yFixture) element(parent dom.Element, attrs map[string]string) dom.Element {
	el := f.box(parent, map[string]string{"w": "40", "h": "10"})

	for name, value := range attrs {
		if name == "tabindex" {
			el.SetTabIndex(0)

			continue
		}

		el.SetAttribute(name, value)
	}

	return el
}

// project renders and projects the document.
func (f *a11yFixture) project(t testing.TB) (a11y.Tree, bool) {
	t.Helper()

	f.render(t)

	return f.projector.Project(f.doc, f.pipeline.DocumentLayout())
}

func (f *a11yFixture) nodeOf(t testing.TB, tree a11y.Tree, el dom.Element) a11y.Node {
	t.Helper()

	id := f.projector.ids[el]

	node, ok := tree.Node(id)
	if !ok {
		t.Fatalf("element %s (id %d) is not in the tree", el.TagName(), id)
	}

	return node
}

func TestProjectorProjectsRolesNamesAndStates(t *testing.T) {
	f := newA11yFixture(t)
	button := f.element(f.root, map[string]string{
		"role":       "button",
		"aria-label": "Save",
		"tabindex":   "0",
	})
	box := f.element(f.root, map[string]string{
		"role":          "checkbox",
		"aria-checked":  "mixed",
		"aria-expanded": "false",
	})
	slider := f.element(f.root, map[string]string{
		"role":          "slider",
		"aria-valuenow": "3",
		"aria-valuemin": "0",
		"aria-valuemax": "10",
		"aria-live":     "polite",
	})

	tree, changed := f.project(t)
	if !changed {
		t.Fatal("first projection reported no change")
	}

	root, ok := tree.Node(tree.Root)
	if !ok || len(root.Children) != 3 {
		t.Fatalf("root = %+v, %v; want three children", root, ok)
	}

	save := f.nodeOf(t, tree, button)
	if save.Role != "button" || save.Name != "Save" || save.ParentID != root.ID {
		t.Errorf("button node = %+v", save)
	}

	wantActions := a11y.ActionFocus | a11y.ActionPress
	if !save.States.Has(a11y.StateFocusable) || !save.Actions.Has(wantActions) {
		t.Errorf("button states/actions = %b/%b", save.States, save.Actions)
	}

	check := f.nodeOf(t, tree, box)
	wantStates := a11y.StateMixed | a11y.StateCollapsed
	if !check.States.Has(wantStates) || check.States.Has(a11y.StateChecked) {
		t.Errorf("checkbox states = %b", check.States)
	}

	if !check.Actions.Has(a11y.ActionExpand) || check.Actions.Has(a11y.ActionCollapse) {
		t.Errorf("checkbox actions = %b", check.Actions)
	}

	value := f.nodeOf(t, tree, slider)
	if !value.HasValueNow || value.ValueNow != 3 || value.ValueMax != 10 || value.Live != "polite" {
		t.Errorf("slider node = %+v", value)
	}
}

func TestProjectorSkipsHiddenAndFlattensPresentation(t *testing.T) {
	f := newA11yFixture(t)
	hidden := f.element(f.root, map[string]string{"aria-hidden": "true", "role": "button"})
	inner := f.element(hidden, map[string]string{"role": "button"})
	wrapper := f.element(f.root, map[string]string{"role": "presentation"})
	kept := f.element(wrapper, map[string]string{"role": "button"})
	focusable := f.element(f.root, map[string]string{"role": "none", "tabindex": "0"})

	tree, _ := f.project(t)

	for _, el := range []dom.Element{hidden, inner, wrapper} {
		if _, ok := f.projector.ids[el]; ok {
			t.Errorf("%s with role %q was projected", el.TagName(), dom.RoleOf(el))
		}
	}

	node := f.nodeOf(t, tree, kept)
	if node.ParentID != tree.Root {
		t.Errorf("flattened child parent = %d, want root %d", node.ParentID, tree.Root)
	}

	if got := f.nodeOf(t, tree, focusable); !got.States.Has(a11y.StateFocusable) {
		t.Errorf("focusable presentation node dropped its focus state: %+v", got)
	}
}

func TestProjectorResolvesIDReferences(t *testing.T) {
	f := newA11yFixture(t)
	label := f.element(f.root, map[string]string{"id": "label"})
	hiddenLabel := f.element(f.root, map[string]string{"id": "gone", "aria-hidden": "true"})
	control := f.element(f.root, map[string]string{
		"role":             "button",
		"aria-labelledby":  "label gone",
		"aria-controls":    "label",
		"aria-describedby": "gone",
	})

	tree, _ := f.project(t)

	node := f.nodeOf(t, tree, control)
	want := f.projector.ids[label]

	if len(node.LabelledBy) != 1 || node.LabelledBy[0] != want {
		t.Errorf("LabelledBy = %v, want [%d]", node.LabelledBy, want)
	}

	if len(node.Controls) != 1 || node.Controls[0] != want {
		t.Errorf("Controls = %v, want [%d]", node.Controls, want)
	}

	if len(node.DescribedBy) != 0 {
		t.Errorf("DescribedBy = %v, want none for a hidden target", node.DescribedBy)
	}

	if _, ok := f.projector.ids[hiddenLabel]; ok {
		t.Error("hidden label was assigned an ID")
	}
}

func TestProjectorSkipsUnchangedFrames(t *testing.T) {
	f := newA11yFixture(t)
	button := f.element(f.root, map[string]string{"role": "button", "aria-label": "Save"})

	first, changed := f.project(t)
	if !changed || first.Version != 1 {
		t.Fatalf("first = version %d changed %v, want 1 true", first.Version, changed)
	}

	if tree, again := f.project(t); again || len(tree.Nodes) != 0 {
		t.Fatalf("unchanged frame = %+v changed %v, want no update", tree, again)
	}

	button.SetAttribute("aria-label", "Store")

	second, changed := f.project(t)
	if !changed || second.Version != 2 {
		t.Fatalf("second = version %d changed %v, want 2 true", second.Version, changed)
	}

	if got := f.nodeOf(t, second, button); got.Name != "Store" {
		t.Errorf("name = %q, want Store", got.Name)
	}

	if got := f.nodeOf(t, first, button); got.Name != "Save" {
		t.Errorf("earlier snapshot changed to %q", got.Name)
	}
}

func TestProjectorKeepsIDsStableAndReleasesDetached(t *testing.T) {
	f := newA11yFixture(t)
	stable := f.element(f.root, map[string]string{"role": "button"})
	removed := f.element(f.root, map[string]string{"role": "button"})

	f.project(t)

	stableID := f.projector.ids[stable]
	if stableID == 0 || f.projector.ids[removed] == 0 {
		t.Fatal("elements were not assigned IDs")
	}

	removed.Remove()
	tree, changed := f.project(t)

	if !changed {
		t.Fatal("removing an element reported no change")
	}

	if f.projector.ids[stable] != stableID {
		t.Errorf("stable ID changed to %d, want %d", f.projector.ids[stable], stableID)
	}

	if _, ok := f.projector.ids[removed]; ok {
		t.Error("detached element kept its ID")
	}

	if len(f.projector.ids) != len(tree.Nodes) || len(f.projector.byID) != len(tree.Nodes) {
		t.Errorf(
			"ids %d, byID %d, nodes %d",
			len(f.projector.ids), len(f.projector.byID), len(tree.Nodes),
		)
	}
}

func TestProjectorTracksFocus(t *testing.T) {
	f := newA11yFixture(t)
	first := f.element(f.root, map[string]string{"role": "button", "tabindex": "0"})
	second := f.element(f.root, map[string]string{"role": "button", "tabindex": "0"})

	first.Focus()
	f.project(t)

	second.Focus()

	tree, changed := f.project(t)
	wantID := f.projector.ids[second]
	if !changed || tree.Focused != wantID {
		t.Fatalf("focused = %d changed %v, want %d true", tree.Focused, changed, wantID)
	}

	if node := f.nodeOf(t, tree, second); !node.States.Has(a11y.StateFocused) {
		t.Errorf("states = %b, want focused", node.States)
	}

	if node := f.nodeOf(t, tree, first); node.States.Has(a11y.StateFocused) {
		t.Errorf("states = %b, want unfocused", node.States)
	}
}

func TestProjectorHandleAction(t *testing.T) {
	f := newA11yFixture(t)
	clicks := map[string]int{}

	count := func(name string) dom.Listener {
		return func(dom.Event) { clicks[name]++ }
	}

	button := f.element(f.root, map[string]string{"role": "button", "tabindex": "0"})
	button.AddEventListener(event.EventClick, count("button"))

	disabled := f.element(f.root, map[string]string{
		"role":          "button",
		"tabindex":      "0",
		"aria-disabled": "true",
	})
	disabled.AddEventListener(event.EventClick, count("disabled"))

	collapsed := f.element(f.root, map[string]string{"role": "button", "aria-expanded": "false"})
	collapsed.AddEventListener(event.EventClick, count("collapsed"))

	f.project(t)

	idOf := func(el dom.Element) a11y.NodeID { return f.projector.ids[el] }

	tests := []struct {
		name   string
		req    a11y.ActionRequest
		want   bool
		clicks map[string]int
	}{
		{
			name:   "press clicks",
			req:    a11y.ActionRequest{NodeID: idOf(button), Action: a11y.ActionKindPress},
			want:   true,
			clicks: map[string]int{"button": 1},
		},
		{
			name: "press ignores disabled",
			req:  a11y.ActionRequest{NodeID: idOf(disabled), Action: a11y.ActionKindPress},
			want: false,
		},
		{
			name:   "expand clicks a collapsed node",
			req:    a11y.ActionRequest{NodeID: idOf(collapsed), Action: a11y.ActionKindExpand},
			want:   true,
			clicks: map[string]int{"collapsed": 1},
		},
		{
			name: "collapse leaves a collapsed node",
			req:  a11y.ActionRequest{NodeID: idOf(collapsed), Action: a11y.ActionKindCollapse},
			want: true,
		},
		{
			name: "expand needs aria-expanded",
			req:  a11y.ActionRequest{NodeID: idOf(button), Action: a11y.ActionKindExpand},
			want: false,
		},
		{
			name: "scroll into view",
			req:  a11y.ActionRequest{NodeID: idOf(button), Action: a11y.ActionKindScrollIntoView},
			want: true,
		},
		{
			name: "set value unsupported",
			req:  a11y.ActionRequest{NodeID: idOf(button), Action: a11y.ActionKindSetValue},
			want: false,
		},
		{
			name: "unknown node",
			req:  a11y.ActionRequest{NodeID: 9999, Action: a11y.ActionKindPress},
			want: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			clear(clicks)

			if got := f.projector.HandleAction(f.doc, tc.req); got != tc.want {
				t.Errorf("HandleAction = %v, want %v", got, tc.want)
			}

			for name, want := range tc.clicks {
				if clicks[name] != want {
					t.Errorf("%s clicks = %d, want %d", name, clicks[name], want)
				}
			}

			total := 0
			for _, n := range clicks {
				total += n
			}

			if total != len(tc.clicks) {
				t.Errorf("clicks = %v, want %v", clicks, tc.clicks)
			}
		})
	}
}

func TestProjectorFocusAction(t *testing.T) {
	f := newA11yFixture(t)
	button := f.element(f.root, map[string]string{"role": "button", "tabindex": "0"})
	plain := f.element(f.root, map[string]string{"role": "generic"})

	f.project(t)

	focus := a11y.ActionRequest{NodeID: f.projector.ids[button], Action: a11y.ActionKindFocus}
	if !f.projector.HandleAction(f.doc, focus) || !f.doc.IsElementFocused(button) {
		t.Error("focus action did not focus the button")
	}

	skip := a11y.ActionRequest{NodeID: f.projector.ids[plain], Action: a11y.ActionKindFocus}
	if f.projector.HandleAction(f.doc, skip) {
		t.Error("focus action succeeded on an unfocusable element")
	}
}

func TestProjectorResolveAfterRemoval(t *testing.T) {
	f := newA11yFixture(t)
	button := f.element(f.root, map[string]string{"role": "button"})

	f.project(t)

	id := f.projector.ids[button]
	if f.projector.Resolve(id) != button {
		t.Fatal("Resolve did not return the projected element")
	}

	button.Remove()
	f.project(t)

	if f.projector.Resolve(id) != nil || f.projector.Resolve(0) != nil {
		t.Error("Resolve returned a stale or zero element")
	}
}

func BenchmarkAccessibilityProject(b *testing.B) {
	f := newA11yFixture(b)

	for range 50 {
		group := f.element(f.root, map[string]string{"role": "group"})

		for range 10 {
			f.element(group, map[string]string{
				"role":       "button",
				"aria-label": "Item",
				"tabindex":   "0",
			})
		}
	}

	f.render(b)
	layout := f.pipeline.DocumentLayout()

	if _, changed := f.projector.Project(f.doc, layout); !changed {
		b.Fatal("first projection reported no change")
	}

	b.ReportAllocs()
	b.ResetTimer()

	for range b.N {
		if _, changed := f.projector.Project(f.doc, layout); changed {
			b.Fatal("unchanged frame reported a change")
		}
	}
}
