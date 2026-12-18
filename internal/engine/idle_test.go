package engine

import "testing"

func TestActivity(t *testing.T) {
	for _, tc := range []struct {
		name string
		a    *Activity
	}{
		{"absent", nil},
		{"zero", &Activity{}},
		{"busy only", NewActivity(func() {}, nil)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.a.Busy()
			tc.a.Rest(func() bool {
				t.Error("idle check without an idle observer")
				return true
			})
		})
	}
	t.Run("shutdown during idle check", func(t *testing.T) {
		var busy, idle int
		a := NewActivity(func() { busy++ }, func() { idle++ })
		var in Inbox[int]
		in.ObserveActivity(a)
		a.Rest(func() bool {
			in.BeginShutdown()

			return true
		})
		a.Rest(func() bool { return true })
		if busy != 1 || idle != 0 {
			t.Errorf("busy=%d idle=%d, want 1 and 0 until session cleanup", busy, idle)
		}
	})
	t.Run("overlapping wake", func(t *testing.T) {
		var busy, idle int
		a := NewActivity(func() { busy++ }, func() { idle++ })
		a.Rest(func() bool {
			a.Busy()
			return true
		})
		a.Rest(func() bool { return false })
		if busy != 1 || idle != 0 {
			t.Errorf("busy=%d idle=%d, want 1 and 0", busy, idle)
		}
		a.Rest(func() bool { return true })
		if idle != 1 {
			t.Errorf("idle=%d, want 1", idle)
		}
	})
}
