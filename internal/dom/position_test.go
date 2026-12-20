package dom

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
)

func TestPublicDocumentPosition(t *testing.T) {
	doc := NewDocument()
	left, right := doc.CreateElement("left"), doc.CreateElement("right")
	a, b := doc.CreateTextNode("a"), doc.CreateTextNode("b")
	left.Append(a)
	right.Append(b)
	doc.Body().Append(left, right)
	if a.GetRootNode() != doc || !a.IsSameNode(a) || a.IsSameNode(b) {
		t.Fatal("incorrect root or identity")
	}
	for _, tc := range []struct {
		from, to dom.Node
		want     dom.DocumentPosition
	}{
		{from: a, to: a},
		{from: a, to: b, want: dom.PositionFollowing},
		{from: b, to: left, want: dom.PositionPreceding},
		{from: a, to: doc, want: dom.PositionContains | dom.PositionPreceding},
		{from: doc, to: a, want: dom.PositionContainedBy | dom.PositionFollowing},
	} {
		if got := tc.from.CompareDocumentPosition(tc.to); got != tc.want {
			t.Errorf("position = %x, want %x", got, tc.want)
		}
	}

	right.Remove()
	ab := a.CompareDocumentPosition(b)
	ba := b.CompareDocumentPosition(a)
	flags := dom.PositionDisconnected | dom.PositionImplementationSpecific
	directions := dom.PositionPreceding | dom.PositionFollowing
	if ab&flags != flags || ba&flags != flags || ab^ba != directions {
		t.Fatalf("disconnected order = %x / %x", ab, ba)
	}
}
