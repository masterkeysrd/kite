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
	// ButtonChange is a mouse press or release. It is a discrete task and
	// ends the run of pointer motion posted before it.
	ButtonChange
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

type inputTask[R any] struct {
	raw    R
	button bool
	before []samples[R]
}

// Inbox keeps ordered tasks separate from frame-aligned samples.
//
// A ButtonChange task ends the run of Motion samples posted before it: those
// samples are delivered ahead of the button task, and Motion posted later
// cannot overtake it, so a handler never sees a move that was sent before a
// press after the press. Wheel and Resize samples stay frame-aligned. The
// sample buffers handed out with a button task are reused once the loop has
// dispatched and released them.
type Inbox[R any] struct {
	classify       func(R) InputKey
	mu             sync.Mutex
	token          InputKind
	discrete       []inputTask[R]
	head           int
	pendingButtons int
	motion         []samples[R]
	motionBatch    []samples[R]
	freeMotion     [][]samples[R]
	returnedMotion []samples[R]
	continuous     []samples[R]
	batch          []samples[R]
	signal         chan struct{}
	activity       activitySlot
}

// NewInbox allocates a single wake slot for concurrent producers.
func NewInbox[R any](classify func(R) InputKey) *Inbox[R] {
	return &Inbox[R]{classify: classify, signal: make(chan struct{}, 1)}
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
	key := in.classify(raw)
	in.mu.Lock()
	var wake bool
	switch key.Kind {
	case FrameToken, RepaintToken:
		wake = in.token == Discrete
		in.token = max(in.token, key.Kind)
	case Motion:
		wake = len(in.motion) == 0 && len(in.continuous) == 0 && in.pendingButtons == 0
		in.appendSample(key, raw)
	case Wheel, Resize:
		wake = !in.frameInput()
		in.appendSample(key, raw)
	default:
		wake = len(in.discrete) == 0
		in.appendTask(key, raw)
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
		key := in.classify(batch[0])
		if key.Kind == FrameToken || key.Kind == RepaintToken {
			in.token = max(in.token, key.Kind)
			batch = batch[1:]
			continue
		}
		if key.Kind != Motion && key.Kind != Wheel && key.Kind != Resize {
			in.appendTask(key, batch[0])
			batch = batch[1:]
			continue
		}
		n := 1
		for n < len(batch) && in.classify(batch[n]) == key {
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

// The loop stages one cleared batch until next can publish it under the queue
// lock. Keep enough spares for a double click without retaining burst-sized buffers.
const (
	maxMotionBatches = 4
	maxMotionStreams = 8
	maxMotionSamples = 128
)

func (in *Inbox[R]) recycleMotion(groups []samples[R]) {
	if len(groups) == 0 || cap(groups) > maxMotionStreams {
		return
	}

	groups = groups[:cap(groups)]
	for i := range groups {
		s := &groups[i]
		if cap(s.raw) > maxMotionSamples {
			return
		}
		clear(s.raw)
		s.raw = s.raw[:0]
	}

	in.returnedMotion = groups[:0]
}

func (in *Inbox[R]) takeMotion() (groups []samples[R]) {
	if last := len(in.freeMotion) - 1; last >= 0 {
		groups, in.freeMotion[last] = in.freeMotion[last], nil
		in.freeMotion = in.freeMotion[:last]
	}

	return groups
}

func (in *Inbox[R]) stream(key InputKey) *samples[R] {
	groups := &in.continuous
	if key.Kind == Motion {
		groups = &in.motion
	}

	for i := range *groups {
		if (*groups)[i].key == key {
			return &(*groups)[i]
		}
	}

	n := len(*groups)
	if n < cap(*groups) {
		*groups = (*groups)[:n+1]
	} else {
		*groups = append(*groups, samples[R]{})
	}
	s := &(*groups)[n]
	s.key = key

	return s
}

func (in *Inbox[R]) appendTask(key InputKey, raw R) {
	task := inputTask[R]{raw: raw, button: key.Kind == ButtonChange}
	if task.button {
		in.pendingButtons++
		if len(in.motion) != 0 {
			task.before, in.motion = in.motion, in.takeMotion()
		}
	}

	in.discrete = append(in.discrete, task)
}

func (in *Inbox[R]) next() (inputTask[R], bool) {
	in.mu.Lock()
	if groups := in.returnedMotion; groups != nil {
		if in.motion == nil {
			in.motion = groups
		} else if len(in.freeMotion) < maxMotionBatches {
			in.freeMotion = append(in.freeMotion, groups)
		}
		in.returnedMotion = nil
	}

	if len(in.discrete) == 0 {
		in.mu.Unlock()

		return inputTask[R]{}, false
	}

	task := in.discrete[in.head]
	in.discrete[in.head] = inputTask[R]{}
	if task.button {
		in.pendingButtons--
	}
	in.head++
	if in.head == len(in.discrete) {
		in.head = 0
		in.discrete = in.discrete[:0]
	}
	in.mu.Unlock()

	return task, true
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

	return len(in.discrete) != 0, in.frameInput()
}

func (in *Inbox[R]) frameInput() bool {
	return len(in.continuous) != 0 || in.pendingButtons == 0 && len(in.motion) != 0
}

func (in *Inbox[R]) dispatchContinuous(dispatch func(InputKey, []R)) bool {
	in.mu.Lock()
	if !in.frameInput() {
		in.mu.Unlock()

		return false
	}
	if in.pendingButtons == 0 {
		in.motionBatch, in.motion = in.motion, in.motionBatch[:0]
	}
	in.batch, in.continuous = in.continuous, in.batch[:0]
	in.mu.Unlock()

	for i := range in.motionBatch {
		s := &in.motionBatch[i]
		dispatch(s.key, s.raw)
		clear(s.raw)
		s.raw = s.raw[:0]
	}
	in.motionBatch = in.motionBatch[:0]

	for _, kind := range []InputKind{Wheel, Resize} {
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
