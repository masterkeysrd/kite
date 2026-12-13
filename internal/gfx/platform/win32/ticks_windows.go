package win32

import (
	"sync/atomic"

	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"golang.org/x/sys/windows"
)

type latencyFrame interface {
	TakeFrameLatency() (uintptr, bool)
}

type windowsTicks struct {
	platform.Demand
	fallback platform.Refresh
	wait     *latencyWait
}

type latencyWait struct {
	clock   *windowsTicks
	handles [3]windows.Handle
	failed  atomic.Bool
	closed  atomic.Bool
}

var (
	getTickDC     = user32.NewProc("GetDC")
	releaseTickDC = user32.NewProc("ReleaseDC")
	tickCaps      = windows.NewLazySystemDLL("gdi32.dll").NewProc("GetDeviceCaps")

	_ platform.TickSource = (*windowsTicks)(nil)
	_ platform.TickTarget = (*windowsTicks)(nil)
)

// DisplayTicks obtains the fallback display frequency on the HWND thread.
func (w *Window) DisplayTicks(target platform.TickTarget) platform.TickSource {
	const verticalRefresh = 116
	dc, _, _ := getTickDC.Call(w.hwnd)
	hz, _, _ := tickCaps.Call(dc, verticalRefresh)
	releaseTickDC.Call(w.hwnd, dc)
	w.refreshHz = int(hz)
	w.ticks.Bind(target)
	w.ticks.fallback.Init(&w.ticks, int(hz))
	return &w.ticks
}

func (t *windowsTicks) Tick() { t.Fire() }

func (t *windowsTicks) Pause() {
	t.Demand.Pause()
	t.fallback.Pause()
}

func (t *windowsTicks) present(frame platform.Frame) {
	if f, ok := frame.(latencyFrame); ok {
		if handle, changed := f.TakeFrameLatency(); changed {
			t.wait.stop()
			t.wait = t.newWait(windows.Handle(handle))
		}
	}
	if !t.Active() {
		return
	}
	if t.wait == nil || t.wait.failed.Load() || windows.SetEvent(t.wait.handles[1]) != nil {
		t.fallback.Resume()
	}
}

func (t *windowsTicks) newWait(handle windows.Handle) *latencyWait {
	if handle == 0 {
		return nil
	}
	l := &latencyWait{clock: t}
	l.handles[2] = handle
	for i := range 2 {
		event, err := windows.CreateEvent(nil, 0, 0, nil)
		if err != nil {
			l.release()
			return nil
		}
		l.handles[i] = event
	}
	go l.run()
	return l
}

func (l *latencyWait) run() {
	defer l.release()
	count := 2
	for {
		index, err := windows.WaitForMultipleObjects(l.handles[:count], false, windows.INFINITE)
		if err != nil {
			l.failed.Store(true)
			if !l.closed.Load() && l.clock.Active() {
				l.clock.fallback.Resume()
			}
			return
		}
		if index == 0 || l.closed.Load() {
			return
		}
		if index == 1 {
			count = 3
			continue
		}
		count = 2
		l.clock.Fire()
	}
}

func (l *latencyWait) stop() {
	if l != nil && !l.closed.Swap(true) && !l.failed.Load() {
		_ = windows.SetEvent(l.handles[0])
	}
}

func (l *latencyWait) release() {
	for _, h := range l.handles {
		if h != 0 {
			_ = windows.CloseHandle(h)
		}
	}
}

func (t *windowsTicks) close() {
	t.Stop()
	t.wait.stop()
	t.fallback.Stop()
}
