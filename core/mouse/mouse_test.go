package mouse_test

import (
	"testing"

	"github.com/masterkeysrd/kite/core/mouse"
)

func TestButtonMaskAndButtonsHas(t *testing.T) {
	cases := []struct {
		name   string
		button mouse.Button
		want   mouse.Buttons
	}{
		{"none", mouse.ButtonNone, 0},
		{"left", mouse.ButtonLeft, mouse.ButtonsPrimary},
		{"right", mouse.ButtonRight, mouse.ButtonsSecondary},
		{"middle", mouse.ButtonMiddle, mouse.ButtonsAuxiliary},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.button.Mask(); got != tc.want {
				t.Fatalf("Mask() = %d, want %d", got, tc.want)
			}
		})
	}

	chord := mouse.ButtonsPrimary | mouse.ButtonsSecondary
	if !chord.Has(mouse.ButtonsPrimary) || !chord.Has(mouse.ButtonsSecondary) {
		t.Errorf("chord %d missing primary or secondary", chord)
	}
	if !chord.Has(mouse.ButtonsPrimary | mouse.ButtonsSecondary) {
		t.Errorf("chord %d should match combined mask", chord)
	}
	if chord.Has(mouse.ButtonsAuxiliary) {
		t.Errorf("chord %d unexpectedly matched auxiliary", chord)
	}
}
