package term

import (
	"testing"
	"time"

	"github.com/masterkeysrd/kite/term/backend"
	"github.com/masterkeysrd/kite/term/backend/mock"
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
		opts []EngineOption
		want backend.MouseSupport
	}{
		{name: "default", want: backend.MouseSupportDrag},
		{name: "off", opts: []EngineOption{WithMouseMode(MouseModeOff)}, want: backend.MouseSupportNone},
		{name: "click", opts: []EngineOption{WithMouseMode(MouseModeClick)}, want: backend.MouseSupportClick},
		{name: "track", opts: []EngineOption{WithMouseMode(MouseModeTrack), nil}, want: backend.MouseSupportTrack},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			b := &mouseBackend{Backend: mock.New(80, 24), mode: backend.MouseSupportNone}
			var app *Engine = New(b, tc.opts...)
			t.Cleanup(app.Stop)

			if b.mode != tc.want {
				t.Errorf("backend mouse mode = %v, want %v", b.mode, tc.want)
			}
		})
	}
}

func TestEngineOptions(t *testing.T) {
	provider := New(mock.New(80, 24))
	t.Cleanup(provider.Stop)

	cb := TerminalFrom(provider.Document()).Clipboard()
	clk := RealClock()
	base := Options{MacroTaskBudget: 13, NumWorkers: 7}
	opts := []EngineOption{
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

	if TerminalFrom(app.Document()).Clipboard() != cb {
		t.Error("engine did not use the configured clipboard")
	}
}
