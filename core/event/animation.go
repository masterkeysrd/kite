package event

import "time"

const (
	// EventFinish fires on an animation when it reaches the end of its
	// active interval, or the start when it plays backwards. It does not
	// bubble and is not cancelable.
	EventFinish EventType = "finish"
	// EventCancel fires on an animation when it is canceled, including when
	// its target disconnects. It does not bubble and is not cancelable.
	EventCancel EventType = "cancel"
	// EventRemove fires on an animation that the engine removed because a
	// later animation replaced it. It does not bubble and is not cancelable.
	EventRemove EventType = "remove"
)

// AnimationPlaybackEventInit configures [NewAnimationPlaybackEvent]. The
// zero value does not bubble, is not cancelable and carries no times, like
// the Web Animations dictionary defaults.
type AnimationPlaybackEventInit struct {
	Init
	// CurrentTime is the animation's current time when HasCurrentTime is set.
	CurrentTime time.Duration
	// HasCurrentTime reports whether CurrentTime is resolved. A canceled
	// animation has no current time.
	HasCurrentTime bool
	// TimelineTime is the timeline's time when HasTimelineTime is set.
	TimelineTime time.Duration
	// HasTimelineTime reports whether TimelineTime is resolved.
	HasTimelineTime bool
}

// AnimationPlaybackEvent is the Web Animations AnimationPlaybackEvent. It
// reports a finish, cancel or remove transition of one animation.
type AnimationPlaybackEvent struct {
	BaseEvent
	// CurrentTime is the animation's current time when HasCurrentTime is set.
	CurrentTime time.Duration
	// HasCurrentTime reports whether CurrentTime is resolved.
	HasCurrentTime bool
	// TimelineTime is the timeline's time when HasTimelineTime is set.
	TimelineTime time.Duration
	// HasTimelineTime reports whether TimelineTime is resolved.
	HasTimelineTime bool
}

var _ Event = (*AnimationPlaybackEvent)(nil)

// NewAnimationPlaybackEvent creates an untrusted event of type typ. Unless
// init says otherwise it does not bubble and is not cancelable.
func NewAnimationPlaybackEvent(
	typ EventType,
	init AnimationPlaybackEventInit,
) *AnimationPlaybackEvent {
	return &AnimationPlaybackEvent{
		BaseEvent:       newBase(typ, init.Init),
		CurrentTime:     init.CurrentTime,
		HasCurrentTime:  init.HasCurrentTime,
		TimelineTime:    init.TimelineTime,
		HasTimelineTime: init.HasTimelineTime,
	}
}
