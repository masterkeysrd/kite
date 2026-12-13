package present

import (
	"testing"

	"github.com/masterkeysrd/kite/internal/gpu/gputest"
)

type nativeProbe struct {
	shows int
	hides int
}

var _ Native = (*nativeProbe)(nil)

func (p *nativeProbe) Show()  { p.shows++ }
func (p *nativeProbe) Hide()  { p.hides++ }
func (p *nativeProbe) Close() {}
func (p *nativeProbe) Wake()  {}

func TestNativeConfigure(t *testing.T) {
	for _, tc := range []struct {
		name      string
		queueHide bool
	}{
		{"ack and reuse", false},
		{"hide before ack", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := new(gputest.Recorder)
			r := newTestRenderer(rec)
			defer r.Close()
			w := newHidden(r, &sizedWindow{})
			p := new(nativeProbe)
			w.RequireConfigure()
			w.NativeChange(Show, p)
			r.Dispatch()
			if p.shows != 0 {
				t.Fatal("mapped before recording")
			}
			w.end(t)
			r.Dispatch()
			w.unavailable(t)
			if p.shows != 1 || w.state != stateChanging || rec.FrameCount() != 0 {
				t.Fatal("incorrect state before configure")
			}
			if tc.queueHide {
				w.NativeChange(Hide, p)
			}
			w.Configured()
			r.Dispatch()
			w.settle(t)
			if tc.queueHide {
				if p.hides != 1 || w.state != stateHidden || rec.FrameCount() != 0 {
					t.Fatal("queued hide must precede drawing")
				}
				return
			}
			if rec.FrameCount() != 1 || w.state != stateReady {
				t.Fatal("first draw")
			}
			w.NativeChange(Show, p)
			r.Dispatch()
			w.Tick()
			if w.state != stateTokenOut || p.shows != 2 {
				t.Fatal("configured reuse")
			}
		})
	}
}
