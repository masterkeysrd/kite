package element_test

import (
	"reflect"
	"testing"

	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
)

func TestSharedDefaultAndIntrinsicStylesAreIndependent(t *testing.T) {
	tests := []struct {
		name string
		make func() element.Element
	}{
		{"box", func() element.Element { return element.Box() }},
		{"span", func() element.Element { return element.Span() }},
		{"button", func() element.Element { return element.Button() }},
		{"input", func() element.Element { return element.Input("") }},
		{"select", func() element.Element { return element.Select() }},
		{"ul", func() element.Element { return element.UL() }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, b := tt.make(), tt.make()
			wantDefault := b.DefaultStyle()
			wantIntrinsic := b.IntrinsicStyle()

			a.SetStyle(style.S().Width(style.Cells(7)).Bold(true))
			a.SetHidden(true)

			if got := b.DefaultStyle(); !reflect.DeepEqual(got, wantDefault) {
				t.Errorf("DefaultStyle of sibling changed: got %v, want %v", got, wantDefault)
			}
			if got := b.IntrinsicStyle(); !reflect.DeepEqual(got, wantIntrinsic) {
				t.Errorf("IntrinsicStyle of sibling changed: got %v, want %v", got, wantIntrinsic)
			}
			if got := tt.make().DefaultStyle(); !reflect.DeepEqual(got, wantDefault) {
				t.Errorf("DefaultStyle of new element changed: got %v, want %v", got, wantDefault)
			}
		})
	}
}

func TestDefaultStyleReturnsCopy(t *testing.T) {
	a, b := element.Button(), element.Button()
	want := b.DefaultStyle()

	s := a.DefaultStyle()
	_ = s.Width(style.Cells(99)).Bold(true)

	if got := b.DefaultStyle(); !reflect.DeepEqual(got, want) {
		t.Errorf("mutating a returned DefaultStyle leaked into another element")
	}
	if got := a.DefaultStyle(); !reflect.DeepEqual(got, want) {
		t.Errorf("mutating a returned DefaultStyle leaked into its own element")
	}
}
