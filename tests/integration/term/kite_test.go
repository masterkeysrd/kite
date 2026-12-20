package term_test

import (
	"github.com/masterkeysrd/kite/core/clipboard"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/backend"
	"github.com/masterkeysrd/kite/term/backend/headless"
)

type mouseBackend struct {
	*headless.Backend
	mode backend.MouseSupport
}

var _ backend.MouseModeSetter = (*mouseBackend)(nil)

func (b *mouseBackend) SetMouseMode(mode backend.MouseSupport) {
	b.mode = mode
}

func TestNewMouseMode(t *testing.T) {
	tests := []struct {
		name string
		opts []term.AppOption
		want backend.MouseSupport
	}{
		{name: "default", want: backend.MouseSupportDrag},
		{
			name: "off",
			opts: []term.AppOption{term.WithMouseMode(term.MouseModeOff)},
			want: backend.MouseSupportNone,
		},
		{
			name: "click",
			opts: []term.AppOption{term.WithMouseMode(term.MouseModeClick)},
			want: backend.MouseSupportClick,
		},
		{
			name: "track",
			opts: []term.AppOption{term.WithMouseMode(term.MouseModeTrack), nil},
			want: backend.MouseSupportTrack,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			b := &mouseBackend{Backend: headless.New(80, 24), mode: backend.MouseSupportNone}
			var app = term.New(b, tc.opts...)
			t.Cleanup(app.Stop)

			if b.mode != tc.want {
				t.Errorf("backend mouse mode = %v, want %v", b.mode, tc.want)
			}
		})
	}
}

func TestAppOptionsReachApp(t *testing.T) {
	provider := term.New(headless.New(80, 24))
	t.Cleanup(provider.Stop)

	cb := new(clipboard.Memory)
	clk := term.RealClock()
	base := term.Options{MacroTaskBudget: 13, NumWorkers: 7}
	opts := []term.AppOption{
		term.WithOptions(base),
		term.WithClipboard(cb),
		term.WithInline(true),
		term.WithProfiler(true),
		term.WithClock(clk),
		term.WithShutdownTimeout(time.Second),
		term.WithWorkers(2),
	}

	app := term.New(headless.New(80, 24), opts...)
	t.Cleanup(app.Stop)

	if !app.IsInline() {
		t.Error("app did not enable inline mode")
	}

	if app.Tracer() == nil {
		t.Error("app did not enable profiling")
	}

	term.TerminalFrom(app.Document()).Clipboard().WriteText("hi")

	for range 200 {
		app.Frame()

		if len(cb.RawItems()) == 1 {
			break
		}

		time.Sleep(time.Millisecond)
	}

	if got := cb.RawItems(); len(got) != 1 || string(got[0]["text/plain"]) != "hi" {
		t.Errorf("configured clipboard holds %v, want the written text", got)
	}
}
