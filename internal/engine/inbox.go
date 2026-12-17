package engine

import (
	"sync"

	"github.com/masterkeysrd/kite/core/event"
)

// InputKind identifies when a backend event is delivered.
type InputKind uint8

const (
	// Discrete events are individual tasks.
	Discrete InputKind = iota
	// Motion samples share a pointer stream.
	Motion
	// Wheel samples contribute deltas to one event.
	Wheel
	// Resize includes viewport and scale changes.
	Resize
	// FrameToken permits a frame when the document has work.
	FrameToken
	// RepaintToken also requests a frame on a clean document.
	RepaintToken
)

// InputKey separates streams with different buttons or modifiers.
type InputKey struct {
	Kind   InputKind
	Button event.MouseButton
	Mod    event.Modifiers
}

type samples[R any] struct {
	key InputKey
	raw []R
}

// Inbox keeps ordered tasks separate from frame-aligned samples.
type Inbox[R any] struct {
	Classify   func(R) InputKey
	mu         sync.Mutex
	token      InputKind
	discrete   []R
	head       int
	continuous []samples[R]
	batch      []samples[R]
	signal     chan struct{}
	activity   activitySlot
}

// NewInbox allocates a single wake slot for concurrent producers.
func NewInbox[R any](classify func(R) InputKey) *Inbox[R] {
	return &Inbox[R]{Classify: classify, signal: make(chan struct{}, 1)}
}

// Wake notifies a sleeping loop without waiting for it.
func (in *Inbox[R]) Wake() {
	in.activity.Load().Busy()
	select {
	case in.signal <- struct{}{}:
	default:
	}
}

// Post queues input from any goroutine without waiting for dispatch.
func (in *Inbox[R]) Post(raw R) {
	key := in.Classify(raw)
	in.mu.Lock()
	var wake bool
	switch key.Kind {
	case FrameToken, RepaintToken:
		wake = in.token == Discrete
		in.token = max(in.token, key.Kind)
	case Motion, Wheel, Resize:
		wake = len(in.continuous) == 0
		in.appendSample(key, raw)
	default:
		wake = len(in.discrete) == 0
		in.discrete = append(in.discrete, raw)
	}
	in.mu.Unlock()
	if wake {
		in.Wake()
	}
}

func (in *Inbox[R]) PostBatch(batch []R) {
	if len(batch) == 0 {
		return
	}
	in.mu.Lock()
	for len(batch) != 0 {
		key := in.Classify(batch[0])
		if key.Kind == FrameToken || key.Kind == RepaintToken {
			in.token = max(in.token, key.Kind)
			batch = batch[1:]
			continue
		}
		if key.Kind != Motion && key.Kind != Wheel && key.Kind != Resize {
			in.discrete = append(in.discrete, batch[0])
			batch = batch[1:]
			continue
		}
		n := 1
		for n < len(batch) && in.Classify(batch[n]) == key {
			n++
		}
		s := in.stream(key)
		s.raw = append(s.raw, batch[:n]...)
		batch = batch[n:]
	}
	in.mu.Unlock()
	in.Wake()
}

func (in *Inbox[R]) appendSample(key InputKey, raw R) {
	s := in.stream(key)
	s.raw = append(s.raw, raw)
}

func (in *Inbox[R]) stream(key InputKey) *samples[R] {
	for i := range in.continuous {
		s := &in.continuous[i]
		if s.key == key {
			return s
		}
	}
	n := len(in.continuous)
	if n < cap(in.continuous) {
		in.continuous = in.continuous[:n+1]
	} else {
		in.continuous = append(in.continuous, samples[R]{})
	}
	s := &in.continuous[n]
	s.key = key
	return s
}

func (in *Inbox[R]) next() (R, bool) {
	in.mu.Lock()
	defer in.mu.Unlock()
	var zero R
	if len(in.discrete) == 0 {
		return zero, false
	}
	raw := in.discrete[in.head]
	in.discrete[in.head] = zero
	in.head++
	if in.head == len(in.discrete) {
		in.head = 0
		in.discrete = in.discrete[:0]
	}
	return raw, true
}

// PendingResize returns the latest viewport for hit testing before resize delivery.
func (in *Inbox[R]) PendingResize() (R, bool) {
	in.mu.Lock()
	defer in.mu.Unlock()
	for _, groups := range [][]samples[R]{in.continuous, in.batch} {
		for i := range groups {
			s := &groups[i]
			if s.key.Kind == Resize && len(s.raw) != 0 {
				return s.raw[len(s.raw)-1], true
			}
		}
	}
	var zero R
	return zero, false
}

func (in *Inbox[R]) pending() (tasks, continuous bool) {
	in.mu.Lock()
	defer in.mu.Unlock()
	return len(in.discrete) != 0, len(in.continuous) != 0
}

func (in *Inbox[R]) dispatchContinuous(dispatch func(InputKey, []R)) bool {
	in.mu.Lock()
	if len(in.continuous) == 0 {
		in.mu.Unlock()
		return false
	}
	in.batch, in.continuous = in.continuous, in.batch[:0]
	in.mu.Unlock()
	for _, kind := range []InputKind{Motion, Wheel, Resize} {
		for i := range in.batch {
			s := &in.batch[i]
			if s.key.Kind != kind {
				continue
			}
			dispatch(s.key, s.raw)
			if kind == Resize {
				in.mu.Lock()
			}
			clear(s.raw)
			s.raw = s.raw[:0]
			if kind == Resize {
				in.mu.Unlock()
			}
		}
	}
	return true
}
