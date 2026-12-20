package dom

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
)

func TestLiveRangeMutations(t *testing.T) {
	d := NewDocument()
	parent := d.Body()
	child := d.CreateElement("span")
	text := d.CreateTextNode("aébc")
	child.AppendChild(text)
	parent.AppendChild(child)
	r := d.CreateRange()
	checkRange(t, r, text, 1, text, 4)
	clone := r.CloneRange()
	d.Selection().AddRange(r)
	outer := d.CreateRange()
	if err := outer.SelectNode(child); err != nil {
		t.Fatal(err)
	}
	parent.Prepend(d.CreateTextNode("before"))
	if outer.StartOffset() != 0 || outer.EndOffset() != 2 {
		t.Fatal("insertion should shift only offsets after the insertion point")
	}

	text.SetData("aé")
	for _, live := range []dom.Range{r, clone} {
		if live.EndOffset() != 2 || live.String() != "é" {
			t.Fatal("text endpoint was not clamped to rune length")
		}
	}
	child.Remove()
	for _, live := range []dom.Range{r, clone} {
		if !live.IsCollapsed() || live.StartContainer() != parent || live.StartOffset() != 1 {
			t.Fatal("descendant was not moved to the former child index")
		}
	}
	if outer.EndOffset() != 1 || outer.String() != "before" {
		t.Fatal("parent boundary did not track removal")
	}
}

func TestLiveRangeAdoption(t *testing.T) {
	d := NewDocument()
	text := d.CreateTextNode("detached")
	r := d.CreateRange()
	if err := r.SelectNodeContents(text); err != nil {
		t.Fatal(err)
	}
	NewDocument().AdoptNode(text)
	text.SetData("")
	if !r.IsCollapsed() || r.StartContainer() != d || r.StartOffset() != 0 {
		t.Fatal("old document retained a foreign boundary")
	}
}

func TestLiveRangeDeletion(t *testing.T) {
	d := NewDocument()
	text := d.CreateTextNode("abéde")
	d.Body().AppendChild(text)
	r := d.CreateRange()
	checkRange(t, r, text, 2, text, 5)
	s := d.Selection()
	if err := s.SetBaseAndExtent(text, 3, text, 1); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteFromDocument(); err != nil {
		t.Fatal(err)
	}
	if text.Data() != "ade" || !s.IsCollapsed() || s.AnchorOffset() != 1 {
		t.Fatal("wrong caret after deletion")
	}
	if r.StartOffset() != 1 || r.EndOffset() != 3 || r.String() != "de" {
		t.Fatal("deletion did not shift other ranges")
	}
}
