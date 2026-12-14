package platformtest

import (
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
)

type probe struct {
	Native
	presenter          platform.Presenter
	owner              func() bool
	titles             []string
	wrong              bool
	calls, completions int
}

var _ platform.Native = (*probe)(nil)
var _ platform.Waker = (*probe)(nil)

type frame struct{ p *probe }

var _ platform.Frame = frame{}

func (frame) TakeFrameLatency() (uintptr, bool)               { return 0, false }
func (f frame) Present() error                                { f.p.calls++; return nil }
func (f frame) TryPresent(platform.PresentWake) (bool, error) { return true, f.Present() }
func (*probe) Wake()                                          {}
func (*probe) ID() backend.WindowID                           { return 1 }
func (p *probe) Present(f platform.Frame, done func(error))   { p.presenter.Present(f, done) }
func (p *probe) SetTitle(title string) {
	p.wrong = p.wrong || !p.owner()
	p.titles = append(p.titles, title)
}

// Dispatch checks two off-thread commands against a blocked event loop.
func Dispatch(t *testing.T, q *platform.Queue, owner func() bool, poll func()) {
	t.Helper()
	p := &probe{owner: owner}
	p.check(t, q, poll)
}

// Immediate also checks that the real presenter bypasses the command queue.
func Immediate(t *testing.T, q *platform.Queue, presenter platform.Presenter, poll func()) {
	t.Helper()
	active := false
	p := &probe{presenter: presenter, owner: func() bool { return active }}
	p.check(t, q, func() {
		active = true
		poll()
		active = false
	})
}

func (p *probe) check(t *testing.T, q *platform.Queue, poll func()) {
	t.Helper()
	w := platform.Bind(p, q, p, nil)
	returned := make(chan struct{})
	go func() {
		defer close(returned)
		w.SetTitle("one")
		w.SetTitle("two")
		if p.presenter != nil {
			w.Present(frame{p}, func(err error) {
				if err != nil {
					t.Error(err)
				}
				p.completions++
			})
		}
	}()
	<-returned
	if len(p.titles) != 0 {
		t.Error("setter ran before poll")
	}
	if p.presenter != nil && (p.calls != 1 || p.completions != 1) {
		t.Error("queued setters delayed presentation")
	}
	poll()
	if p.wrong || !slices.Equal(p.titles, []string{"one", "two"}) {
		t.Errorf("wrong thread=%v, titles=%v", p.wrong, p.titles)
	}
}
