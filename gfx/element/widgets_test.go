package element_test

import (
	"image"
	"testing"

	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
)

func TestTextInputFocusStyleIsPerInstance(t *testing.T) {
	first := element.TextInput("").DefaultStyle().FocusOpt().Value()
	second := element.TextInput("").DefaultStyle().FocusOpt().Value()
	if first == nil || second == nil {
		t.Fatal("expected both inputs to have a focus style")
	}
	if first == second {
		t.Fatal("inputs share a mutable focus style")
	}
}

func TestSelectFocusStyleIsPerInstance(t *testing.T) {
	first := element.Select().DefaultStyle().FocusVisibleOpt().Value()
	second := element.Select().DefaultStyle().FocusVisibleOpt().Value()
	if first == nil || second == nil {
		t.Fatal("expected both selects to have a focus-visible style")
	}
	if first == second {
		t.Fatal("selects share a mutable focus-visible style")
	}
}

func TestImageNaturalSize(t *testing.T) {
	el := element.Image(nil)
	cases := []struct {
		name          string
		width, height int
	}{
		{"portrait", 9, 20},
		{"landscape", 30, 6},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			previousID := el.ImageID()
			bounds := image.Rect(2, 2, tc.width+2, tc.height+2)
			el.SetImage(image.NewRGBA(bounds))

			computed := el.DefaultStyle().Apply(style.DefaultStyle())
			if got := computed.Width.PxValue(); got != float32(tc.width) {
				t.Errorf("width = %g, want %d", got, tc.width)
			}
			if got := computed.Height.PxValue(); got != float32(tc.height) {
				t.Errorf("height = %g, want %d", got, tc.height)
			}
			if got := el.ImageID(); got <= previousID {
				t.Errorf("image ID = %d, want greater than %d", got, previousID)
			}
		})
	}
}
