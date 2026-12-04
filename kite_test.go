package kite

import (
	"testing"
	"time"

	"github.com/masterkeysrd/kite/backend"
	"github.com/masterkeysrd/kite/backend/mock"
	"github.com/masterkeysrd/kite/engine"
	"github.com/masterkeysrd/kite/terminal"
)

type mouseBackend struct {
	*mock.Backend
	mode backend.MouseSupport
}

var _ backend.MouseModeSetter = (*mouseBackend)(nil)

func (b *mouseBackend) SetMouseMode(mode backend.MouseSupport) {
	b.mode = mode
}

func TestNewMouseMode(t *testing.T) {
	tests := []struct {
		name string
		opts []Option
		want backend.MouseSupport
	}{
		{name: "default", want: backend.MouseSupportDrag},
		{name: "off", opts: []Option{WithMouseMode(MouseModeOff)}, want: backend.MouseSupportNone},
		{name: "click", opts: []Option{WithMouseMode(MouseModeClick)}, want: backend.MouseSupportClick},
		{name: "track", opts: []Option{WithMouseMode(MouseModeTrack), nil}, want: backend.MouseSupportTrack},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			b := &mouseBackend{Backend: mock.New(80, 24), mode: backend.MouseSupportNone}
			var app *engine.Engine = New(b, tc.opts...)
			t.Cleanup(app.Stop)

			if b.mode != tc.want {
				t.Errorf("backend mouse mode = %v, want %v", b.mode, tc.want)
			}
		})
	}
}

func TestEngineOptions(t *testing.T) {
	provider := engine.New(mock.New(80, 24), engine.Options{})
	t.Cleanup(provider.Stop)

	cb := terminal.FromDocument(provider.Document()).Clipboard()
	clk := RealClock()
	base := Options{MacroTaskBudget: 13, NumWorkers: 7}
	opts := []Option{
		WithOptions(base),
		WithClipboard(cb),
		WithInline(true),
		WithProfiler(true),
		WithClock(clk),
		WithShutdownTimeout(time.Second),
		WithWorkers(2),
	}

	var cfg config
	for _, opt := range opts {
		opt(&cfg)
	}

	want := Options{
		MacroTaskBudget: 13,
		Clipboard:       cb,
		Inline:          true,
		Profiler:        true,
		Clock:           clk,
		ShutdownTimeout: time.Second,
		NumWorkers:      2,
	}
	if cfg.opts != want {
		t.Errorf("engine options = %+v, want %+v", cfg.opts, want)
	}

	app := New(mock.New(80, 24), opts...)
	t.Cleanup(app.Stop)

	if !app.IsInline() {
		t.Error("engine did not enable inline mode")
	}

	if app.Tracer() == nil {
		t.Error("engine did not enable profiling")
	}

	if terminal.FromDocument(app.Document()).Clipboard() != cb {
		t.Error("engine did not use the configured clipboard")
	}
}
