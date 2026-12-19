package terminal

import (
	"testing"

	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/domtest"
)

func TestFromDocument(t *testing.T) {
	if FromDocument(nil) != nil {
		t.Fatal("nil document reported a terminal")
	}
	doc := internaldom.NewDocument()
	internaldom.BindHost(doc, domtest.NewStandaloneHost(doc, nil, nil))
	if FromDocument(doc) != nil {
		t.Fatal("lookup accepted an incompatible host")
	}
}
