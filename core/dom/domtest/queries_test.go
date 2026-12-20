package domtest

import (
	"iter"
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
)

type queryFragment struct {
	dom.DocumentFragment
	children []dom.Node
}

var _ dom.DocumentFragment = (*queryFragment)(nil)

func (f *queryFragment) ChildNodes() iter.Seq[dom.Node] { return slices.Values(f.children) }

func TestWithinFragment(t *testing.T) {
	item := &control{label: "entry"}
	fragment := &queryFragment{children: []dom.Node{item}}
	queries := Within(fragment)
	if queries.GetNodeByID("entry") != item {
		t.Fatal("fragment query lost child identity")
	}
	fragment.children = nil
	if queries.GetNodeByID("entry") != nil {
		t.Error("query retained a transferred child")
	}
}
