package equal_test

import (
	"reflect"
	"testing"

	"github.com/masterkeysrd/kite/internal/equal"
)

type equaler interface{ Equal(any) bool }

type custom struct{ N int }

func (custom) Equal(any) bool { return true }

type plain struct {
	Name  string
	Count [2]int
	Next  *plain
}

type withInterface struct{ Value any }

type withCustom struct{ Inner custom }

func TestComparable(t *testing.T) {
	customs := []reflect.Type{reflect.TypeFor[equaler]()}
	for _, tt := range []struct {
		name   string
		typ    reflect.Type
		custom []reflect.Type
		want   bool
	}{
		{"nil type", nil, nil, false},
		{"int", reflect.TypeFor[int](), nil, true},
		{"plain struct", reflect.TypeFor[plain](), nil, true},
		{"slice", reflect.TypeFor[[]int](), nil, false},
		{"interface", reflect.TypeFor[any](), nil, false},
		{"interface field", reflect.TypeFor[withInterface](), nil, false},
		{"interface array", reflect.TypeFor[[1]any](), nil, false},
		{"custom without list", reflect.TypeFor[custom](), nil, true},
		{"custom with list", reflect.TypeFor[custom](), customs, false},
		{"nested custom with list", reflect.TypeFor[withCustom](), customs, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := equal.Comparable(tt.typ, tt.custom); got != tt.want {
				t.Errorf("Comparable = %v, want %v", got, tt.want)
			}
		})
	}
}
