package element

import "testing"

func TestSelectOptionRemoval(t *testing.T) {
	first := Option("a", "First")
	second := Option("b", "Second")
	s := Select(first, second).SetValue("a")
	if s.labelNode.Data() != "First" {
		t.Fatal("selected option missing from trigger")
	}
	if first.ReplaceWith() != first || s.FirstChild() != second || second.Parent() != s {
		t.Fatal("wrong option removed")
	}
	if s.labelNode.Data() != selectDefaultPlaceholder {
		t.Error("select retained the removed option")
	}
	s.SetValue("b")
	if s.labelNode.Data() != "Second" {
		t.Error("select lost the remaining option")
	}
}
