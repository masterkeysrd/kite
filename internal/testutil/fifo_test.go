package testutil

import (
	"slices"
	"testing"
)

func TestFIFO(t *testing.T) {
	for _, tc := range []struct {
		name       string
		pushes     int
		nested     bool
		wantFirst  []int
		wantSecond []int
	}{
		{"empty", 0, false, nil, nil},
		{"in order", 3, false, []int{0, 1, 2}, nil},
		{"pushed while draining waits", 2, true, []int{0, 1}, []int{100, 101}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var q FIFO
			var ran []int
			wakes := 0
			wake := func() { wakes++ }
			for i := range tc.pushes {
				q.Push(func() {
					ran = append(ran, i)
					if tc.nested {
						q.Push(func() { ran = append(ran, 100+i) }, wake)
					}
				}, wake)
			}
			if wakes != tc.pushes || q.Empty() != (tc.pushes == 0) {
				t.Fatalf("wakes=%d empty=%v after %d pushes", wakes, q.Empty(), tc.pushes)
			}
			q.Drain()
			if !slices.Equal(ran, tc.wantFirst) {
				t.Fatalf("first drain ran %v, want %v", ran, tc.wantFirst)
			}
			ran = nil
			q.Drain()
			if !slices.Equal(ran, tc.wantSecond) || !q.Empty() {
				t.Errorf("second drain ran %v, want %v", ran, tc.wantSecond)
			}
		})
	}
}
