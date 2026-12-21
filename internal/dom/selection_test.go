package dom

import (
	"fmt"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
)

func checkRange(t testing.TB, r dom.Range, start dom.Node, from int, end dom.Node, to int) {
	t.Helper()
	if err := r.SetStart(start, from); err != nil {
		t.Fatal(err)
	}
	if err := r.SetEnd(end, to); err != nil {
		t.Fatal(err)
	}
}

func TestComposedSelection(t *testing.T) {
	d := NewDocument()
	s := d.Selection()
	if s.Type() != "None" || len(s.GetComposedRanges()) != 0 {
		t.Fatal("expected empty selection")
	}
	text := d.CreateTextNode("abc")
	d.Body().AppendChild(text)
	if err := s.SetPosition(text, 2); err != nil || s.Type() != "Caret" {
		t.Fatalf("caret: %v", err)
	}
	if err := s.Extend(text, 0); err != nil || s.Type() != "Range" {
		t.Fatalf("range: %v", err)
	}
	fixed := s.GetComposedRanges()
	text.SetData("")
	if len(fixed) != 1 || fixed[0].StartOffset() != 0 || fixed[0].EndOffset() != 2 {
		t.Fatal("snapshot changed with selection")
	}

	host := d.CreateElement("input")
	d.Body().AppendChild(host)
	private := d.CreateTextNode("private")
	AttachUARoot(host, private)
	if err := s.SetBaseAndExtent(private, 2, private, 5); err != nil {
		t.Fatal(err)
	}
	fixed = s.GetComposedRanges()
	if len(fixed) != 1 {
		t.Fatalf("got %d composed ranges", len(fixed))
	}
	if fixed[0].StartContainer() != d.Body() || fixed[0].EndContainer() != d.Body() {
		t.Fatal("private nodes escaped")
	}
	if fixed[0].StartOffset() != 1 || fixed[0].EndOffset() != 2 {
		t.Fatal("snapshot does not surround host")
	}
	r := s.GetRangeAt(0)
	if _, err := r.ComparePoint(private, 2); err != dom.WrongDocumentError {
		t.Fatalf("private point: %v", err)
	}
	if inside, err := r.IsPointInRange(private, 2); inside || err != nil {
		t.Fatalf("private point: %v, %v", inside, err)
	}
}

func TestSelectionDirection(t *testing.T) {
	d := NewDocument()
	left := d.CreateTextNode("ab")
	anchor := d.CreateTextNode("cd")
	right := d.CreateTextNode("ef")
	d.Body().Append(left, anchor, right)
	s := d.Selection()
	for _, tc := range []struct {
		focus dom.Node
		want  dom.SelectionDirection
		name  string
		text  string
	}{
		{focus: left, want: dom.SelectionDirectionBackward, name: "backward", text: "bc"},
		{focus: right, want: dom.SelectionDirectionForward, name: "forward", text: "de"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := s.SetBaseAndExtent(anchor, 1, tc.focus, 1); err != nil {
				t.Fatal(err)
			}
			if s.Direction() != tc.want || s.Direction().String() != tc.name {
				t.Fatalf("direction: %s", s.Direction())
			}
			if err := s.Extend(anchor, 1); err != nil || !s.IsCollapsed() {
				t.Fatalf("extend to anchor: %v", err)
			}
			if err := s.Extend(tc.focus, 1); err != nil {
				t.Fatal(err)
			}
			if s.Direction() != tc.want || s.String() != tc.text || s.AnchorNode() != anchor {
				t.Fatalf("extend: %s %q", s.Direction(), s.String())
			}
			partial := s.ContainsNode(anchor, true) && !s.ContainsNode(anchor, false)
			if s.FocusNode() != tc.focus || !partial {
				t.Fatal("incorrect focus or partial containment")
			}
			r := s.GetRangeAt(0)
			if err := s.CollapseToStart(); err != nil || s.FocusNode() != r.StartContainer() {
				t.Fatalf("collapse to start: %v", err)
			}
			if r.IsCollapsed() || s.Direction().String() != "none" {
				t.Fatal("collapse should replace the range with a directionless caret")
			}
		})
	}
}

func TestSelectionSingleRange(t *testing.T) {
	d := NewDocument()
	s := d.Selection()
	if !s.IsCollapsed() || s.AnchorNode() != nil || s.FocusNode() != nil {
		t.Fatal("expected empty selection")
	}
	for _, err := range []error{s.CollapseToStart(), s.CollapseToEnd(), s.Extend(d, 0)} {
		if err != dom.InvalidStateError {
			t.Errorf("empty selection error = %v", err)
		}
	}
	r := d.CreateRange()
	other := r.CloneRange()
	s.AddRange(r)
	s.AddRange(other)
	if s.RangeCount() != 1 || s.GetRangeAt(0) != r || s.GetRangeAt(1) != nil {
		t.Fatal("second AddRange replaced or extended the selection")
	}
	if err := s.RemoveRange(other); err != dom.NotFoundError {
		t.Fatalf("remove inactive range: %v", err)
	}
	if err := s.RemoveRange(r); err != nil || s.RangeCount() != 0 {
		t.Fatalf("remove active range: %v", err)
	}
	text := d.CreateTextNode("abc")
	d.Body().AppendChild(text)
	if err := s.SelectAllChildren(d.Body()); err != nil || !s.ContainsNode(text, false) {
		t.Fatalf("select all: %v", err)
	}
	if err := s.CollapseToEnd(); err != nil || s.FocusOffset() != 1 {
		t.Fatalf("collapse to end: %v", err)
	}
	if err := s.Collapse(nil, -1); err != nil || s.GetRangeAt(0) != nil {
		t.Fatalf("nil collapse: %v", err)
	}
}

func TestRange_String(t *testing.T) {
	doc := NewDocument()
	div := doc.CreateElement("div")
	doc.AppendChild(div)

	t1 := doc.CreateTextNode("Hello ")
	t2 := doc.CreateTextNode("World")
	div.AppendChild(t1)
	div.AppendChild(t2)

	r := doc.CreateRange()

	// Case 1: Within same text node
	checkRange(t, r, t1, 0, t1, 5)
	if r.String() != "Hello" {
		t.Errorf("expected 'Hello', got %q", r.String())
	}

	// Case 2: Across sibling text nodes
	checkRange(t, r, t1, 0, t2, 5)
	if r.String() != "Hello World" {
		t.Errorf("expected 'Hello World', got %q", r.String())
	}

	// Case 3: Partial across sibling text nodes
	checkRange(t, r, t1, 3, t2, 2)
	if r.String() != "lo Wo" {
		t.Errorf("expected 'lo Wo', got %q", r.String())
	}
}

func TestRange_String_Elements(t *testing.T) {
	doc := NewDocument()
	// <div>
	//   <span>A</span>
	//   <span>B</span>
	//   <span>C</span>
	// </div>
	div := doc.CreateElement("div")
	s1 := doc.CreateElement("span")
	s1.AppendChild(doc.CreateTextNode("A"))
	s2 := doc.CreateElement("span")
	s2.AppendChild(doc.CreateTextNode("B"))
	s3 := doc.CreateElement("span")
	s3.AppendChild(doc.CreateTextNode("C"))
	div.AppendChild(s1)
	div.AppendChild(s2)
	div.AppendChild(s3)
	doc.AppendChild(div)

	r := doc.CreateRange()

	// Range from div start to child index 2 (before s3)
	checkRange(t, r, div, 0, div, 2)
	// Should include s1 ("A") and s2 ("B")
	if r.String() != "AB" {
		t.Errorf("expected 'AB', got %q", r.String())
	}
}

func TestRange_String_AncestorStart(t *testing.T) {
	doc := NewDocument()
	div := doc.CreateElement("div")
	t1 := doc.CreateTextNode("Line 1")
	br := doc.CreateElement("br")
	t2 := doc.CreateTextNode("Line 2")
	div.AppendChild(t1)
	div.AppendChild(br)
	div.AppendChild(t2)
	doc.AppendChild(div)

	r := doc.CreateRange()
	// Start at div, offset 2 (which is t2)
	checkRange(t, r, div, 2, t2, 1)

	got := r.String()
	want := "L"
	if got != want {
		t.Errorf("expected %q, got %q", want, got)
	}
}

func TestSelectionRangePoints(t *testing.T) {
	d := NewDocument()
	div := d.Body()
	left := d.CreateTextNode("Hello")
	right := d.CreateTextNode("World")
	div.Append(left, right)
	r := d.CreateRange()
	checkRange(t, r, left, 1, left, 2)

	check := func(node dom.Node, offset, want int) {
		t.Helper()
		if got, err := r.ComparePoint(node, offset); err != nil || got != want {
			t.Errorf("ComparePoint(%v, %d) = %d, %v; want %d", node, offset, got, err, want)
		}
		if got, err := r.IsPointInRange(node, offset); err != nil || got != (want == 0) {
			t.Errorf("IsPointInRange(%v, %d) = %v, %v", node, offset, got, err)
		}
	}
	check(left, 0, -1)
	check(left, 1, 0)
	check(left, 2, 0)
	check(left, 3, 1)
	check(right, 0, 1)
	checkRange(t, r, right, 0, right, 0)
	check(left, 0, -1)
	check(div, 0, -1)
	check(div, 2, 1)
	d.InvalidateTextNodeCache()
	last := d.CreateTextNode("!")
	div.AppendChild(last)
	check(last, 0, 1)

	for _, node := range []dom.Node{nil, d.CreateTextNode("detached"), NewDocument()} {
		if _, err := r.ComparePoint(node, -1); err != dom.WrongDocumentError {
			t.Errorf("disconnected point: %v", err)
		}
		if inside, err := r.IsPointInRange(node, -1); inside || err != nil {
			t.Errorf("disconnected point: %v, %v", inside, err)
		}
	}
	for _, offset := range []int{-1, 6} {
		if _, err := r.ComparePoint(left, offset); err != dom.IndexSizeError {
			t.Errorf("invalid comparison offset: %v", err)
		}
		if inside, err := r.IsPointInRange(left, offset); inside || err != dom.IndexSizeError {
			t.Errorf("invalid containment offset: %v, %v", inside, err)
		}
	}
}

func TestFindNodeAtByteOffset_Overlays(t *testing.T) {
	doc := NewDocument()
	body := doc.CreateElement("div")
	t1 := doc.CreateTextNode("Hello") // 5 bytes: 0-5
	body.AppendChild(t1)
	doc.AppendChild(body)

	overlay := doc.CreateElement("div")
	t2 := doc.CreateTextNode("World") // 5 bytes: 5-10
	overlay.AppendChild(t2)
	AddTopLayer(doc, overlay, 1)

	// Invalidate to make sure caches are clean
	doc.InvalidateTextNodeCache()

	// Find node at offset 2 (should be in t1, "Hello")
	node, offset := FindNodeAtByteOffset(doc, 2)
	if node != t1 || offset != 2 {
		t.Errorf("expected t1 at offset 2, got %v with offset %d", node, offset)
	}

	// Find node at offset 7 (should be in t2, "World", since t1 is 5 bytes and t2 starts at 5)
	node, offset = FindNodeAtByteOffset(doc, 7)
	if node != t2 || offset != 2 {
		t.Errorf("expected t2 at offset 2 (total offset 7), got %v with offset %d", node, offset)
	}

	orders := doc.PreorderOrders()
	if orders[t1].First >= orders[t2].First {
		t.Error("overlay must follow body in render order")
	}
	r := doc.CreateRange()
	checkRange(t, r, t1, 0, t1, 5)
	if _, err := r.ComparePoint(t2, 0); err != dom.WrongDocumentError {
		t.Errorf("overlay has a separate logical root: %v", err)
	}
}

func TestTextNodeCacheInvalidation(t *testing.T) {
	doc := NewDocument()
	body := doc.CreateElement("div")
	doc.AppendChild(body)

	// Step 1: Initial state with one text node
	t1 := doc.CreateTextNode("Hello") // 5 bytes: 0-5
	body.AppendChild(t1)

	// Trigger cache build
	node, offset := FindNodeAtByteOffset(doc, 2)
	if node != t1 || offset != 2 {
		t.Errorf("expected t1 at offset 2, got %v with offset %d", node, offset)
	}

	// Step 2: Structural change - Insert a new text node BEFORE t1
	t0 := doc.CreateTextNode("AB") // 2 bytes: 0-2
	body.InsertBefore(t0, t1)

	// Cache should be automatically invalidated by InsertBefore.
	// Now t0 is bytes 0-2 ("AB"), t1 is bytes 2-7 ("Hello").
	node, offset = FindNodeAtByteOffset(doc, 1)
	if node != t0 || offset != 1 {
		t.Errorf("expected t0 at offset 1, got %v with offset %d", node, offset)
	}

	node, offset = FindNodeAtByteOffset(doc, 4) // 4 is index 2 in "Hello"
	if node != t1 || offset != 2 {
		t.Errorf("expected t1 at offset 4, got %v with offset %d", node, offset)
	}

	// Step 3: Structural change - Remove t0
	body.RemoveChild(t0)

	// Cache should be invalidated by RemoveChild.
	// t1 is back to being bytes 0-5.
	node, offset = FindNodeAtByteOffset(doc, 2)
	if node != t1 || offset != 2 {
		t.Errorf("expected t1 at offset 2 after removal, got %v with offset %d", node, offset)
	}

	// Step 4: Structural change - Overlay
	overlay := doc.CreateElement("div")
	to := doc.CreateTextNode("World") // 5 bytes
	overlay.AppendChild(to)
	AddTopLayer(doc, overlay, 1)

	// Cache should be invalidated by ShowOverlay.
	// t1 is bytes 0-5, to is bytes 5-10.
	node, offset = FindNodeAtByteOffset(doc, 6)
	if node != to || offset != 1 {
		t.Errorf("expected overlay node at offset 6, got %v with offset %d", node, offset)
	}
}

func BenchmarkRange_String_UAContent(b *testing.B) {
	doc := NewDocument()
	host := doc.CreateElement("div")
	uaRoot := doc.CreateElement("ua-root")

	// Create a large amount of content in the UA subtree.
	var sb strings.Builder
	for i := range 100 {
		text := fmt.Sprintf("Line %d: This is some sample text for benchmarking selection stringification.\n", i)
		uaRoot.AppendChild(doc.CreateTextNode(text))
		sb.WriteString(text)
	}
	AttachUARoot(host, uaRoot)
	doc.AppendChild(host)

	r := doc.CreateRange()
	checkRange(b, r, uaRoot.FirstChild(), 0, uaRoot.LastChild(), 10)

	for b.Loop() {
		_ = r.String()
	}
}

func TestSelection_String_HostSelectableCheck(t *testing.T) {
	doc := NewDocument()
	box := doc.CreateElement("box")
	locked := doc.CreateElement("locked")
	reopened := doc.CreateElement("reopened")
	before := doc.CreateTextNode("before ")
	secret := doc.CreateTextNode("secret ")
	inside := doc.CreateTextNode("inside ")
	after := doc.CreateTextNode("after")
	doc.AppendChild(box)
	box.AppendChild(before)
	box.AppendChild(locked)
	locked.AppendChild(secret)
	locked.AppendChild(reopened)
	reopened.AppendChild(inside)
	box.AppendChild(after)

	sel := doc.Selection()
	if err := sel.SelectAllChildren(box); err != nil {
		t.Fatal(err)
	}

	const everything = "before secret inside after"
	if got := sel.String(); got != everything {
		t.Fatalf("without a host check String() = %q, want %q", got, everything)
	}

	host := &testHost{
		doc:        doc,
		selectable: func(n dom.Node) bool { return n != secret },
	}
	BindHost(doc, host)

	if got := sel.String(); got != "before inside after" {
		t.Errorf("Selection.String() = %q, want unselectable text skipped", got)
	}
	if got := sel.GetRangeAt(0).String(); got != everything {
		t.Errorf("Range.String() = %q, must stay pure DOM", got)
	}

	if err := sel.SetBaseAndExtent(secret, 2, inside, 3); err != nil {
		t.Fatal(err)
	}
	if got := sel.String(); got != "ins" {
		t.Errorf("partial selection String() = %q, want %q", got, "ins")
	}
	if got := sel.GetRangeAt(0).String(); got != "cret ins" {
		t.Errorf("partial Range.String() = %q, want %q", got, "cret ins")
	}

	host.selectable = nil

	if got := sel.String(); got != "cret ins" {
		t.Errorf("clearing the check must restore DOM text, got %q", got)
	}
}

func BenchmarkSelection_String_HostSelectableCheck(b *testing.B) {
	doc := NewDocument()
	box := doc.CreateElement("box")
	doc.AppendChild(box)
	for range 64 {
		box.AppendChild(doc.CreateTextNode("segment "))
	}
	sel := doc.Selection()
	if err := sel.SelectAllChildren(box); err != nil {
		b.Fatal(err)
	}
	BindHost(doc, &testHost{
		doc:        doc,
		selectable: func(dom.Node) bool { return true },
	})

	b.ReportAllocs()
	for b.Loop() {
		_ = sel.String()
	}
}
