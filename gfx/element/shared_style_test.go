package element_test

import (
	"image"
	"reflect"
	"testing"

	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
)

type styled interface {
	DefaultStyle() style.Style
	IntrinsicStyle() style.Style
	SetStyle(style.Style)
	SetHidden(bool)
}

func TestSharedDefaultAndIntrinsicStylesAreIndependent(t *testing.T) {
	tests := []struct {
		name string
		make func() styled
	}{
		{"view", func() styled { return element.View() }},
		{"text", func() styled { return element.Text() }},
		{"span", func() styled { return element.Span() }},
		{"button", func() styled { return element.Button() }},
		{"ul", func() styled { return element.UL() }},
		{"table", func() styled { return element.Table() }},
		{"td", func() styled { return element.TD() }},
		{"checkbox", func() styled { return element.Checkbox(false) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, b := tt.make(), tt.make()
			wantDefault := b.DefaultStyle()
			wantIntrinsic := b.IntrinsicStyle()

			a.SetStyle(style.S().Width(style.Px(7)))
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

func TestImageDefaultStyleIsPerElement(t *testing.T) {
	small := element.Image(image.NewRGBA(image.Rect(0, 0, 4, 4)))
	large := element.Image(image.NewRGBA(image.Rect(0, 0, 40, 40)))
	wantSmall := small.DefaultStyle()

	large.SetImage(image.NewRGBA(image.Rect(0, 0, 80, 80)))
	if got := small.DefaultStyle(); !reflect.DeepEqual(got, wantSmall) {
		t.Errorf("SetImage on one image changed another's default style")
	}
	if reflect.DeepEqual(small.DefaultStyle(), large.DefaultStyle()) {
		t.Errorf("images of different sizes share a default style")
	}
	small.SetImage(nil)
	if got := small.DefaultStyle(); !reflect.DeepEqual(got, style.Style{}) {
		t.Errorf("nil image default style = %v, want empty", got)
	}
}
