package backend

import "testing"

func TestDragEffectValues(t *testing.T) {
	tests := []struct {
		name string
		got  DragEffect
		want uint8
	}{
		{"none", DragEffectNone, 0},
		{"copy", DragEffectCopy, 1},
		{"move", DragEffectMove, 2},
		{"link", DragEffectLink, 4},
		{"all", DragEffectAll, 7},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if uint8(tc.got) != tc.want {
				t.Fatalf("%s = %d, want %d", tc.name, tc.got, tc.want)
			}
		})
	}
}

func TestDragEffectHas(t *testing.T) {
	tests := []struct {
		name string
		set  DragEffect
		want DragEffect
		has  bool
	}{
		{"copy in all", DragEffectAll, DragEffectCopy, true},
		{"move in copy", DragEffectCopy, DragEffectMove, false},
		{"both in all", DragEffectAll, DragEffectCopy | DragEffectLink, true},
		{"partial", DragEffectCopy, DragEffectCopy | DragEffectMove, false},
		{"none always", DragEffectNone, DragEffectNone, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.set.Has(tc.want); got != tc.has {
				t.Fatalf("%d.Has(%d) = %v, want %v", tc.set, tc.want, got, tc.has)
			}
		})
	}
}
