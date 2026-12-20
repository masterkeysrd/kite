package term

import (
	"github.com/masterkeysrd/kite/core/clipboard"
	"reflect"
	"testing"
	"time"

	internalclip "github.com/masterkeysrd/kite/internal/clipboard"
	"github.com/masterkeysrd/kite/term/backend/headless"
)

func TestAppHidesLoop(t *testing.T) {
	if _, ok := reflect.TypeFor[*App]().MethodByName("Loop"); ok {
		t.Error("App exposes Loop")
	}
}

func TestAppOptions(t *testing.T) {
	provider := New(headless.New(80, 24))
	t.Cleanup(provider.Stop)

	cb := new(clipboard.Memory)
	clk := RealClock()
	base := Options{MacroTaskBudget: 13, NumWorkers: 7}
	opts := []AppOption{
		WithOptions(base),
		WithClipboard(cb),
		WithStrictClipboard(true),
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
		ClipboardPolicy: internalclip.Policy{Strict: true},
		Inline:          true,
		Profiler:        true,
		Clock:           clk,
		ShutdownTimeout: time.Second,
		NumWorkers:      2,
	}
	if cfg.opts != want {
		t.Errorf("app options = %+v, want %+v", cfg.opts, want)
	}
}
