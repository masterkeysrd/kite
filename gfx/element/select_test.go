package element

import (
	"testing"

	"github.com/masterkeysrd/kite/core/event"
)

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

func TestSelectUserChoiceFiresInputBeforeChange(t *testing.T) {
	first := Option("a", "First")
	s := Select(first, Option("b", "Second"))
	var order []event.EventType
	for _, typ := range []event.EventType{event.EventInput, event.EventChange} {
		s.AddEventListener(typ, func(e event.Event) { order = append(order, e.Type()) })
	}

	s.choose(first)

	want := []event.EventType{event.EventInput, event.EventChange}
	if len(order) != 2 || order[0] != want[0] || order[1] != want[1] {
		t.Fatalf("events = %v, want %v", order, want)
	}

	order = nil
	s.SetValue("b")
	if len(order) != 1 || order[0] != event.EventChange {
		t.Errorf("SetValue events = %v, want only change", order)
	}
}
