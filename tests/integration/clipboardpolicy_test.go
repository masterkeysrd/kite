package integration_test

import (
	"errors"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/blob"
	"github.com/masterkeysrd/kite/core/clipboard"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/promise"
	gfxbackend "github.com/masterkeysrd/kite/gfx/backend"
	gfxelement "github.com/masterkeysrd/kite/gfx/element"
	internalclip "github.com/masterkeysrd/kite/internal/clipboard"
	gfxruntime "github.com/masterkeysrd/kite/internal/gfx/runtime"
	"github.com/masterkeysrd/kite/internal/gpu/gputest"
)

// policyClock is a manually advanced host clock.
type policyClock struct{ now time.Time }

func (c *policyClock) Now() time.Time { return c.now }

// policyWindow is a focused GFX window whose clipboard follows a policy.
type policyWindow struct {
	win   *gfxruntime.Window
	board *clipboard.Memory
	clock *policyClock
}

func newPolicyWindow(t *testing.T, policy internalclip.Policy) *policyWindow {
	t.Helper()

	board := clipboard.NewMemory(clipboard.AllFormats)
	services := gfxruntime.NewPlatformServices(board, gfxbackend.Traits{}, nil)
	services.SetClipboardPolicy(policy)

	win := gfxruntime.New(gfxruntime.Options{
		Width: 360, Height: 160, ScaleFactor: 1,
		Platform: services,
	})

	clock := &policyClock{now: time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)}
	gfxruntime.SetFrameClock(win, clock)

	win.Bind(new(gputest.Recorder))
	t.Cleanup(win.Close)
	win.Mount(gfxelement.Box(gfxelement.TextInput("")))
	gfxruntime.SetWindowFocused(win, true)

	return &policyWindow{win: win, board: board, clock: clock}
}

// settle steps the window until the promise settles and returns its error.
func (w *policyWindow) settle(t *testing.T, p *promise.Void) error {
	t.Helper()

	var (
		done bool
		err  error
	)

	p.Then(func(promise.None) { done = true }, func(failure error) {
		done = true
		err = failure
	})

	domtest.Eventually(t, func() bool {
		settleFrames(func() { w.win.StepFrame() })

		return done
	}, clipboardWait)

	return err
}

func (w *policyWindow) press() {
	w.win.HandleBackendInput(&gfxbackend.RawKeyEvent{Key: key.Key{Code: 'a'}})
}

func TestStrictGFXClipboardNeedsActivation(t *testing.T) {
	w := newPolicyWindow(t, internalclip.Policy{Strict: true})
	board := w.win.Platform().Clipboard()

	if err := w.settle(t, board.WriteText("early")); !errors.Is(err, dom.NotAllowedError) {
		t.Fatalf("WriteText() before a gesture error = %v, want NotAllowedError", err)
	}

	w.press()

	if err := w.settle(t, board.WriteText("later")); err != nil {
		t.Fatalf("WriteText() after a gesture error = %v", err)
	}

	if got := firstItem(w.board)["text/plain"]; string(got) != "later" {
		t.Errorf("clipboard text = %q, want later", got)
	}

	w.clock.now = w.clock.now.Add(internalclip.TransientDuration)

	if err := w.settle(t, board.WriteText("stale")); !errors.Is(err, dom.NotAllowedError) {
		t.Errorf("WriteText() after the window error = %v, want NotAllowedError", err)
	}

	gfxruntime.SetWindowFocused(w.win, false)
	w.press()

	if err := w.settle(t, board.WriteText("blurred")); !errors.Is(err, dom.NotAllowedError) {
		t.Errorf("WriteText() while unfocused error = %v, want NotAllowedError", err)
	}
}

func TestGFXClipboardHTMLIsSanitized(t *testing.T) {
	const dirty = `<b onclick="x()">a</b><script>evil()</script>`

	w := newPolicyWindow(t, internalclip.Policy{})
	board := w.win.Platform().Clipboard()

	item, err := clipboard.NewItem(map[string]clipboard.ItemData{
		"text/html": clipboard.StringData(dirty),
	})
	if err != nil {
		t.Fatalf("NewItem() error = %v", err)
	}

	if err := w.settle(t, board.Write(item)); err != nil {
		t.Fatalf("Write() error = %v", err)
	}

	if got := string(firstItem(w.board)["text/html"]); got != "<b>a</b>" {
		t.Errorf("stored text/html = %q, want sanitized", got)
	}

	w.board.Seed(map[string][]byte{"text/html": []byte(dirty)})

	tests := []struct {
		name string
		opts clipboard.ReadOptions
		want string
	}{
		{name: "sanitized", want: "<b>a</b>"},
		{
			name: "unsanitized",
			opts: clipboard.ReadOptions{Unsanitized: []string{"text/html"}},
			want: dirty,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var got string

			board.ReadWith(tc.opts).Then(func(items []clipboard.Item) {
				items[0].GetType("text/html").Then(func(payload *blob.Blob) {
					data, _ := payload.Bytes()
					got = string(data)
				}, func(err error) {
					t.Errorf("GetType() error = %v", err)
				})
			}, func(err error) {
				t.Errorf("ReadWith() error = %v", err)
			})

			domtest.Eventually(t, func() bool {
				settleFrames(func() { w.win.StepFrame() })

				return got != ""
			}, clipboardWait)

			if got != tc.want {
				t.Errorf("text/html = %q, want %q", got, tc.want)
			}
		})
	}
}
