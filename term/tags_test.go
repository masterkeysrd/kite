package term

import (
	"testing"

	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term/style"
)

func TestTagStyle_NilTagGuards(t *testing.T) {
	s := style.S().Padding(1, 2).Bold(true)

	var nilContainer ContainerTag[BoxProps]
	if n := nilContainer.Style(s, kitex.Text("x")); n == nil || n.TagName() != "#empty" {
		t.Fatalf("nil ContainerTag.Style() = %v, want Empty()", n)
	}

	var nilLeaf LeafTag[InputProps]
	if n := nilLeaf.Style(s); n == nil || n.TagName() != "#empty" {
		t.Fatalf("nil LeafTag.Style() = %v, want Empty()", n)
	}
}
