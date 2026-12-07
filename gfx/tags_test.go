package gfx

import (
	"reflect"
	"testing"

	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/kitex"
)

func TestContainerTagStyle_NilGuardAndProps(t *testing.T) {
	s := style.S().Padding(8, 12).Color(style.White)

	var nilContainer ContainerTag[ViewProps]
	if n := nilContainer.Style(s, kitex.Text("x")); n == nil || n.TagName() != "#empty" {
		t.Fatalf("nil ContainerTag.Style() = %v, want Empty()", n)
	}

	node := View.Style(s, Text.Style(s, kitex.Text("hello")))
	if node == nil || node.TagName() != "view" {
		t.Fatalf("View.Style() tag = %v, want view", node)
	}
	props, ok := node.Props().(ViewProps)
	if !ok {
		t.Fatalf("View.Style() props type = %T, want ViewProps", node.Props())
	}
	if !reflect.DeepEqual(props.Style, s) {
		t.Fatalf("View.Style() did not attach Style")
	}
}
