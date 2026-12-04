package animation

import (
	"sync"
	"time"
)

// FrameScheduler is the minimal host frame-clock contract (satisfied by
// terminal.Window).
type FrameScheduler interface {
	RequestAnimationFrame(fn func(now time.Time)) (cancel func())
}

// Options configures an element or style animation.
type Options struct {
	Duration   time.Duration
	Easing     EasingFunction
	OnComplete func()
}

// Playback controls an active animation scheduled on a FrameScheduler.
type Playback struct {
	mu     sync.Mutex
	done   bool
	cancel func()
}

// Cancel stops the animation and prevents any pending completion callback from firing.
func (p *Playback) Cancel() {
	if p == nil {
		return
	}

	p.mu.Lock()
	cancel := p.cancel
	p.cancel = nil
	p.done = true
	p.mu.Unlock()

	if cancel != nil {
		cancel()
	}
}

// IsDone reports whether the animation has finished or been cancelled.
func (p *Playback) IsDone() bool {
	if p == nil {
		return true
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	return p.done
}

// Play schedules anim to tick once per frame on win until it finishes or is cancelled.
func Play(win FrameScheduler, anim Animator) *Playback {
	p := &Playback{done: win == nil || anim == nil}
	if p.done {
		return p
	}

	if tween, ok := anim.(interface{ bindPlayback(*Playback) }); ok {
		tween.bindPlayback(p)
	}

	var last time.Time
	first := true

	var step func(time.Time)
	step = func(now time.Time) {
		p.mu.Lock()
		if p.done {
			p.mu.Unlock()
			return
		}
		p.cancel = nil
		p.mu.Unlock()

		var dt time.Duration
		if !first {
			dt = max(0, now.Sub(last))
		}
		first, last = false, now

		finished := anim.Tick(dt)

		p.mu.Lock()
		defer p.mu.Unlock()
		if finished {
			p.done = true
		}
		if !p.done {
			p.cancel = win.RequestAnimationFrame(step)
		}
	}

	p.mu.Lock()
	p.cancel = win.RequestAnimationFrame(step)
	p.mu.Unlock()
	return p
}
