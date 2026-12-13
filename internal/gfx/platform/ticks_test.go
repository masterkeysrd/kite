package platform

import "testing"

type tickCount int

func (n *tickCount) Tick() { *n++ }

var _ TickTarget = (*tickCount)(nil)

func TestDemand(t *testing.T) {
	for _, tc := range []struct {
		name string
		want int
	}{
		{"inactive", 0},
		{"resumed", 1},
		{"paused", 0},
		{"stopped", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var count tickCount
			var d Demand
			d.Bind(&count)
			if tc.name != "inactive" {
				d.Resume()
			}
			switch tc.name {
			case "paused":
				d.Pause()
			case "stopped":
				d.Stop()
			}
			d.Fire()
			if int(count) != tc.want {
				t.Fatalf("ticks = %d, want %d", count, tc.want)
			}
		})
	}
}

func BenchmarkTickDemand(b *testing.B) {
	var count tickCount
	var d Demand
	d.Bind(&count)
	b.ReportAllocs()
	for b.Loop() {
		d.Resume()
		d.Fire()
		d.Pause()
	}
}
