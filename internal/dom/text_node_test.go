package dom

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
)

func TestSplitText(t *testing.T) {
	d := NewDocument()
	body := d.Body()
	left := d.CreateTextNode("é字🙂")
	last := d.CreateElement("end")
	body.Append(left, last)
	span, outer := d.CreateRange(), d.CreateRange()
	checkRange(t, span, left, 1, left, 3)
	checkRange(t, outer, body, 1, body, 2)
	span.Detach()
	for _, offset := range []int{-1, 4} {
		if _, err := left.SplitText(offset); err != dom.IndexSizeError {
			t.Fatalf("invalid offset %d: %v", offset, err)
		}
	}

	right, err := left.SplitText(1)
	if err != nil || left.Data() != "é" || right.Data() != "字🙂" {
		t.Fatalf("split failed: %v", err)
	}
	if left.NextSibling() != right || right.NextSibling() != last {
		t.Fatal("incorrect sibling order")
	}
	if span.StartContainer() != left || span.EndContainer() != right || span.EndOffset() != 2 {
		t.Fatal("incorrect split boundaries")
	}
	if outer.StartOffset() != 2 || outer.EndOffset() != 3 {
		t.Fatal("parent boundaries did not advance exactly once")
	}

	body.RemoveChild(right)
	checkRange(t, span, right, 1, right, 2)
	tail, err := right.SplitText(0)
	if err != nil || tail.Parent() != nil || span.EndOffset() != 0 || !span.IsCollapsed() {
		t.Fatalf("detached split: %v", err)
	}
}
