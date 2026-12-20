package clipboard_test

import (
	"errors"
	"testing"
	"time"

	coreclip "github.com/masterkeysrd/kite/core/clipboard"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/internal/clipboard"
)

// fakeClock is a manually advanced clock.
type fakeClock struct{ now time.Time }

func newFakeClock() *fakeClock {
	return &fakeClock{now: time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)}
}

func (c *fakeClock) Now() time.Time { return c.now }

func (c *fakeClock) advance(d time.Duration) { c.now = c.now.Add(d) }

func TestActivation(t *testing.T) {
	clock := newFakeClock()
	activation := &clipboard.Activation{Now: clock.Now}

	if activation.HasSticky() || activation.HasTransient() {
		t.Fatal("fresh activation is active")
	}

	activation.Notify()

	if !activation.HasSticky() || !activation.HasTransient() {
		t.Fatal("activation after Notify is inactive")
	}

	clock.advance(clipboard.TransientDuration - time.Nanosecond)

	if !activation.HasTransient() {
		t.Error("transient activation expired early")
	}

	clock.advance(time.Nanosecond)

	if activation.HasTransient() {
		t.Error("transient activation outlived its window")
	}

	if !activation.HasSticky() {
		t.Error("sticky activation expired")
	}
}

func TestActivationConsumeTransient(t *testing.T) {
	clock := newFakeClock()
	activation := &clipboard.Activation{Now: clock.Now}

	if activation.ConsumeTransient() {
		t.Error("ConsumeTransient() without a gesture = true")
	}

	activation.Notify()

	if !activation.ConsumeTransient() {
		t.Error("first ConsumeTransient() = false, want true")
	}

	if activation.ConsumeTransient() || activation.HasTransient() {
		t.Error("transient activation survived consumption")
	}

	if !activation.HasSticky() {
		t.Error("consumption cleared sticky activation")
	}
}

func TestActivationDefaultClock(t *testing.T) {
	var activation clipboard.Activation

	activation.Notify()

	if !activation.HasTransient() {
		t.Error("zero Activation ignores the wall clock")
	}
}

// strictHost builds a focused-or-not strict host on a fake clock.
func strictHost(
	policy clipboard.Policy,
	focused bool,
) (*clipboard.Host, *coreclip.Memory, *fakeClock) {
	clock := newFakeClock()
	memory := coreclip.NewMemory(coreclip.AllFormats)
	memory.SeedText("x")

	policy.Strict = true

	host := clipboard.NewHost(clipboard.HostConfig{
		Provider: memory,
		Loop:     new(fakeLoop),
		Policy:   policy,
		Now:      clock.Now,
	})
	host.SyncFocus(focused)

	return host, memory, clock
}

func TestStrictPolicyGatesOperations(t *testing.T) {
	noGestureNeeded := clipboard.Policy{
		AllowReadWithoutGesture:  true,
		AllowWriteWithoutGesture: true,
	}

	tests := []struct {
		name    string
		policy  clipboard.Policy
		focused bool
		notify  bool
		wait    time.Duration
		wantErr bool
	}{
		{name: "unfocused with gesture", focused: false, notify: true, wantErr: true},
		{name: "focused without gesture", focused: true, wantErr: true},
		{name: "focused with gesture", focused: true, notify: true},
		{
			name:    "gesture expired",
			focused: true,
			notify:  true,
			wait:    clipboard.TransientDuration,
			wantErr: true,
		},
		{
			name:    "allowed without gesture",
			policy:  noGestureNeeded,
			focused: true,
		},
		{
			name:    "allowed but unfocused",
			policy:  noGestureNeeded,
			wantErr: true,
		},
	}

	operations := map[string]func(*testing.T, *clipboard.Host) error{
		"Read": func(t *testing.T, h *clipboard.Host) error {
			_, err := await(t, h.Read())

			return err
		},
		"ReadWith": func(t *testing.T, h *clipboard.Host) error {
			_, err := await(t, h.ReadWith(coreclip.ReadOptions{}))

			return err
		},
		"ReadText": func(t *testing.T, h *clipboard.Host) error {
			_, err := await(t, h.ReadText())

			return err
		},
		"Write": func(t *testing.T, h *clipboard.Host) error {
			_, err := await(t, h.Write())

			return err
		},
		"WriteText": func(t *testing.T, h *clipboard.Host) error {
			_, err := await(t, h.WriteText("y"))

			return err
		},
	}

	for _, tc := range tests {
		for name, run := range operations {
			t.Run(tc.name+"/"+name, func(t *testing.T) {
				host, _, clock := strictHost(tc.policy, tc.focused)
				if tc.notify {
					host.NotifyActivation()
				}

				clock.advance(tc.wait)

				err := run(t, host)
				if tc.wantErr != errors.Is(err, dom.NotAllowedError) {
					t.Errorf("%s() error = %v, want NotAllowedError = %v", name, err, tc.wantErr)
				}

				if !tc.wantErr && err != nil {
					t.Errorf("%s() error = %v", name, err)
				}
			})
		}
	}
}

func TestStrictPolicySplitsReadAndWrite(t *testing.T) {
	host, _, _ := strictHost(clipboard.Policy{AllowReadWithoutGesture: true}, true)

	if _, err := await(t, host.ReadText()); err != nil {
		t.Errorf("ReadText() error = %v, want nil", err)
	}

	if _, err := await(t, host.WriteText("y")); !errors.Is(err, dom.NotAllowedError) {
		t.Errorf("WriteText() error = %v, want NotAllowedError", err)
	}
}

func TestStrictPolicyRejectsBeforeTouchingProvider(t *testing.T) {
	host, memory, _ := strictHost(clipboard.Policy{}, true)

	_, _ = await(t, host.Read())
	_, _ = await(t, host.WriteText("y"))

	if calls := memory.Calls(); len(calls) != 0 {
		t.Errorf("denied operations touched the provider: %v", calls)
	}
}

func TestDefaultPolicyTrustsTheApplication(t *testing.T) {
	memory := coreclip.NewMemory(coreclip.AllFormats)
	host := newHost(memory)

	if _, err := await(t, host.WriteText("y")); err != nil {
		t.Errorf("WriteText() error = %v", err)
	}

	if got, err := await(t, host.ReadText()); err != nil || got != "y" {
		t.Errorf("ReadText() = %q, %v, want y", got, err)
	}
}

func TestStrictPolicyGatesClipboardChange(t *testing.T) {
	tests := []struct {
		name   string
		policy clipboard.Policy
		notify bool
		want   int
	}{
		{name: "no activation", want: 0},
		{name: "sticky activation", notify: true, want: 1},
		{name: "read allowed without gesture", policy: clipboard.Policy{
			AllowReadWithoutGesture: true,
		}, want: 1},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tc.policy.Strict = true

			clock := newFakeClock()
			memory := coreclip.NewMemory(coreclip.AllFormats)
			loop := new(deferredLoop)
			recorder := new(changeRecorder)
			host := clipboard.NewHost(clipboard.HostConfig{
				Provider: memory,
				Loop:     loop,
				Dispatch: recorder.dispatch,
				Policy:   tc.policy,
				Now:      clock.Now,
			})
			host.SyncFocus(true)

			if tc.notify {
				host.NotifyActivation()
				clock.advance(clipboard.TransientDuration * 2)
			}

			memory.SeedText("changed")
			host.NotifyChange()
			loop.run()

			if got := len(recorder.events); got != tc.want {
				t.Errorf("clipboardchange events = %d, want %d", got, tc.want)
			}
		})
	}
}
