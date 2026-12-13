package web

import "github.com/masterkeysrd/kite/internal/gfx/platform"

type browserTicks struct {
	platform.Demand
	window *Window
}

var _ platform.Clock = (*browserTicks)(nil)

// DisplayTicks shares the canvas's one-shot animation frame request.
func (w *Window) DisplayTicks(target platform.TickTarget) platform.TickSource {
	w.ticks.window = w
	w.ticks.Bind(target)
	w.ticks.Start(&w.ticks)
	return &w.ticks
}

func (t *browserTicks) UpdateTicks() {
	if t.Active() && t.window.Visible() {
		t.window.Wake()
	}
}
