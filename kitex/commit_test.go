package kitex_test

import (
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitextest"
)

func TestCommitEffects(t *testing.T) {
	for _, phase := range []string{"layout", "passive"} {
		t.Run(phase, func(t *testing.T) {
			r := newTestRoot(t)
			loop := new(kitextest.Scheduler)
			r.host.Loop = loop
			var log []string
			use := kitex.UseLayoutEffectEveryRenderCleanup
			if phase == "passive" {
				use = kitex.UseEffectEveryRenderCleanup
			}

			item := kitex.FCC("Item", func(name string, children ...kitex.Node) kitex.Node {
				use(func() func() {
					log = append(log, "+"+name)
					return func() { log = append(log, "-"+name) }
				})
				return kitex.Fragment(children...)
			})
			check := func(want string) {
				t.Helper()
				if got := strings.Join(log, " "); got != want {
					t.Errorf("effects %q, want %q", got, want)
				}
			}
			for _, want := range []string{"+a +b +p", "-a -b -p +a +b +p"} {
				log = nil
				r.Render(item.Props("p", item.Props("a"), item.Props("b")))
				if phase == "passive" {
					check("")
					loop.Flush()
				}
				check(want)
			}
			log = nil
			r.Unmount()
			check("-p -a -b")
		})
	}
}

func BenchmarkFlushBeforeRender(b *testing.B) {
	r := new(kitex.Root)
	for b.Loop() {
		for range 100 {
			r.QueuePendingEffect()
		}
		r.FlushEffects()
	}
}
