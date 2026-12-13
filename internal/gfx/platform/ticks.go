package platform

import (
	"sync/atomic"
	"time"
)

// TickTarget receives a refresh on the display callback's thread.
type TickTarget interface {
	Tick()
}

// TickSource changes demand without entering a native window or waiting.
type TickSource interface {
	Pause()
	Resume()
}

// Clock applies coalesced demand changes outside the surface lock.
type Clock interface {
	UpdateTicks()
}

// Demand gates display callbacks and optionally schedules native updates.
type Demand struct {
	target TickTarget
	active atomic.Bool
	wake   chan struct{}
	stop   chan struct{}
}

var _ TickSource = (*Demand)(nil)

// Bind sets the destination before the first frame.
func (d *Demand) Bind(target TickTarget) { d.target = target }

// Start dispatches updates on a private goroutine.
func (d *Demand) Start(clock Clock) {
	d.wake = make(chan struct{}, 1)
	d.stop = make(chan struct{})
	go func() {
		for {
			select {
			case <-d.stop:
				return
			case <-d.wake:
				clock.UpdateTicks()
			}
		}
	}()
}

// Stop ends dispatch without joining the worker.
func (d *Demand) Stop() {
	d.active.Store(false)
	if d.stop != nil {
		close(d.stop)
	}
}

func (d *Demand) notify() {
	select {
	case d.wake <- struct{}{}:
	default:
	}
}

// Pause suppresses delivery immediately.
func (d *Demand) Pause() {
	if d.active.Swap(false) {
		d.notify()
	}
}

// Resume requests the next refresh.
func (d *Demand) Resume() {
	if !d.active.Swap(true) {
		d.notify()
	}
}

// Active reports whether the window wants refreshes.
func (d *Demand) Active() bool { return d.active.Load() }

// Fire forwards a refresh while the surface accepts ticks.
func (d *Demand) Fire() {
	if d.Active() {
		d.target.Tick()
	}
}

// Refresh supplies one timer tick per request on displays without native pacing.
type Refresh struct {
	Demand
	period time.Duration
}

// Init configures a fallback at the reported display rate.
func (r *Refresh) Init(target TickTarget, hz int) {
	if hz <= 1 {
		hz = 60
	}
	r.period = time.Second / time.Duration(hz)
	r.Bind(target)
	r.wake = make(chan struct{}, 1)
	r.stop = make(chan struct{})
	go r.run()
}

func (r *Refresh) run() {
	var timer *time.Timer
	var due <-chan time.Time
	for {
		select {
		case <-r.stop:
			if timer != nil {
				timer.Stop()
			}
			return
		case <-r.wake:
			if !r.Active() {
				if timer != nil {
					timer.Stop()
				}
				due = nil
				continue
			}
			if timer == nil {
				timer = time.NewTimer(r.period)
			} else {
				timer.Reset(r.period)
			}
			due = timer.C
		case <-due:
			due = nil
			r.Fire()
		}
	}
}
