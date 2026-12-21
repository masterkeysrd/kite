package event_test

import (
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/event"
)

func TestAnimationPlaybackEventTypes(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		typ  event.EventType
		want string
	}{
		{event.EventFinish, "finish"},
		{event.EventCancel, "cancel"},
		{event.EventRemove, "remove"},
	} {
		if string(tc.typ) != tc.want {
			t.Errorf("event type = %q, want %q", tc.typ, tc.want)
		}
	}
}

func TestNewAnimationPlaybackEvent(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name       string
		init       event.AnimationPlaybackEventInit
		bubbles    bool
		cancelable bool
	}{
		{name: "zero init"},
		{
			name: "flags honored",
			init: event.AnimationPlaybackEventInit{
				Init: event.Init{Bubbles: true, Cancelable: true},
			},
			bubbles:    true,
			cancelable: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			ev := event.NewAnimationPlaybackEvent(event.EventFinish, tc.init)
			if ev.Type() != event.EventFinish {
				t.Errorf("Type() = %q, want %q", ev.Type(), event.EventFinish)
			}
			if ev.Bubbles() != tc.bubbles || ev.Cancelable() != tc.cancelable {
				t.Errorf(
					"flags = %v/%v, want %v/%v",
					ev.Bubbles(), ev.Cancelable(), tc.bubbles, tc.cancelable,
				)
			}
			if ev.IsTrusted() {
				t.Error("author-constructed event is trusted")
			}
		})
	}
}

func TestNewAnimationPlaybackEventCopiesTimes(t *testing.T) {
	t.Parallel()

	ev := event.NewAnimationPlaybackEvent(event.EventCancel, event.AnimationPlaybackEventInit{
		CurrentTime:     150 * time.Millisecond,
		HasCurrentTime:  true,
		TimelineTime:    2 * time.Second,
		HasTimelineTime: true,
	})

	if !ev.HasCurrentTime || ev.CurrentTime != 150*time.Millisecond {
		t.Errorf("current time = %v/%v", ev.CurrentTime, ev.HasCurrentTime)
	}
	if !ev.HasTimelineTime || ev.TimelineTime != 2*time.Second {
		t.Errorf("timeline time = %v/%v", ev.TimelineTime, ev.HasTimelineTime)
	}

	empty := event.NewAnimationPlaybackEvent(event.EventCancel, event.AnimationPlaybackEventInit{})
	if empty.HasCurrentTime || empty.HasTimelineTime {
		t.Error("zero init reports resolved times")
	}
}
