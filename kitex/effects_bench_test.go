package kitex

import "testing"

func BenchmarkFlushBeforeRender(b *testing.B) {
	r := new(Root)
	for b.Loop() {
		for range 100 {
			r.queueEffect(&effectHookState{pending: true, simpleFn: func() {}}, false)
		}
		r.flushEffects()
	}
}
