package term

import (
	"reflect"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/term/backend/headless"
)

func TestEngineHidesLoop(t *testing.T) {
	if _, ok := reflect.TypeFor[*Engine]().MethodByName("Loop"); ok {
		t.Error("Engine exposes Loop")
	}
}

func TestEngineOptions(t *testing.T) {
	provider := New(headless.New(80, 24))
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
}
