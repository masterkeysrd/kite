package equal_test

import (
	"testing"

	"github.com/masterkeysrd/kite/internal/equal"
)

func TestFunc(t *testing.T) {
	makeFn := func(value int) func() int {
		return func() int { return value }
	}
	var callbacks []func() int
	for i := range 2 {
		callbacks = append(callbacks, makeFn(i))
	}
	for _, tt := range []struct {
		name string
		a, b func() int
		want bool
	}{
		{"typed nil", nil, nil, true},
		{"removed", callbacks[0], nil, false},
		{"retained", callbacks[0], callbacks[0], true},
		{"same code different captures", callbacks[0], callbacks[1], false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := equal.Func(tt.a, tt.b); got != tt.want {
				t.Errorf("Func = %v, want %v", got, tt.want)
			}
		})
	}
}
