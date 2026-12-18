package osdrive

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

type recorder struct {
	calls  int
	denied map[int]error
	sent   []event
}

var _ Guard = (*recorder)(nil)

func (r *recorder) Frontmost() (bool, error) {
	r.calls++
	err := r.denied[r.calls]

	return err == nil, err
}

func (r *recorder) session() *Session {
	return &Session{
		guard: r,
		send: func(e event) error {
			r.sent = append(r.sent, e)

			return nil
		},
	}
}

func TestMouseCount(t *testing.T) {
	for _, tc := range []struct {
		action MouseAction
		count  int
		want   []int
	}{
		{action: Click, want: []int{1, 1}},
		{action: Click, count: 3, want: []int{1, 1, 2, 2, 3, 3}},
		{action: MouseDown, count: 2, want: []int{2}},
		{action: MouseUp, count: 3, want: []int{3}},
	} {
		var r recorder
		input := MouseEvent{Action: tc.action, Count: tc.count, Button: Right, Mod: Option}
		err := r.session().Mouse(input)
		if err != nil || len(r.sent) != len(tc.want) || r.calls != len(tc.want) {
			t.Fatalf("%+v: %+v %v", tc, r, err)
		}

		for i, count := range tc.want {
			want := input
			want.Count = count
			if tc.action == Click {
				want.Action = []MouseAction{MouseDown, MouseUp}[i%2]
			}
			if !reflect.DeepEqual(r.sent[i], event{mouse: &want, mod: Option}) {
				t.Errorf("event %d: %+v, want %+v", i, r.sent[i].mouse, want)
			}
		}
	}
}

func TestScroll(t *testing.T) {
	for _, unit := range []ScrollUnit{Lines, Pixels} {
		var r recorder
		e := ScrollEvent{
			Position: Point{X: -5, Y: 10},
			DeltaX:   4,
			DeltaY:   -3,
			Unit:     unit,
			Mod:      Shift,
		}
		err := r.session().Scroll(e)
		move := MouseEvent{Position: e.Position, Action: Move, Mod: Shift}
		want := []event{{mouse: &move, mod: Shift}, {scroll: &e, mod: Shift}}
		if err != nil || r.calls != len(want) || !reflect.DeepEqual(r.sent, want) {
			t.Errorf("%+v: %+v %v", e, r, err)
		}
	}
}

func TestDragRejectsNegativeTiming(t *testing.T) {
	for name, opts := range map[string]DragOptions{
		"steps":  {Steps: -1},
		"pause":  {Pause: -time.Millisecond},
		"settle": {Settle: -time.Millisecond},
	} {
		var r recorder
		if err := r.session().Drag(opts); err == nil || len(r.sent) != 0 {
			t.Errorf("%s: err %v, sent %d events", name, err, len(r.sent))
		}
	}
}

func TestDrag(t *testing.T) {
	step := errors.New("step denied")
	release := errors.New("release denied")
	opts := DragOptions{
		From:   Point{X: -3, Y: 2},
		To:     Point{X: 0.1, Y: 8},
		Button: Middle,
		Steps:  2,
		Pause:  time.Nanosecond,
		Settle: time.Nanosecond,
		Mod:    Control,
	}
	mid := Point{X: -1.45, Y: 5}
	for _, tc := range []struct {
		denied  map[int]error
		actions []MouseAction
		points  []Point
	}{
		{
			actions: []MouseAction{Move, MouseDown, Drag, Drag, MouseUp},
			points:  []Point{opts.From, opts.From, mid, opts.To, opts.To},
		},
		{
			denied:  map[int]error{4: step},
			actions: []MouseAction{Move, MouseDown, Drag, MouseUp},
			points:  []Point{opts.From, opts.From, mid, mid},
		},
		{
			denied:  map[int]error{4: step, 5: release},
			actions: []MouseAction{Move, MouseDown, Drag},
			points:  []Point{opts.From, opts.From, mid},
		},
		{
			denied:  map[int]error{5: release},
			actions: []MouseAction{Move, MouseDown, Drag, Drag},
			points:  []Point{opts.From, opts.From, mid, opts.To},
		},
	} {
		r := recorder{denied: tc.denied}
		err := r.session().Drag(opts)
		if r.calls != len(tc.actions)+len(tc.denied) || len(r.sent) != len(tc.actions) {
			t.Fatalf("guard or send count: %+v", r)
		}
		if (err == nil) != (tc.denied == nil) {
			t.Fatalf("%v: %v", tc.denied, err)
		}
		for _, cause := range tc.denied {
			if !errors.Is(err, cause) {
				t.Errorf("missing %v in %v", cause, err)
			}
		}
		if tc.denied[5] != nil && !strings.Contains(err.Error(), "stays down") {
			t.Errorf("missing release warning: %v", err)
		}

		for i, e := range r.sent {
			m := e.mouse
			wrong := m == nil || m.Action != tc.actions[i] || m.Position != tc.points[i]
			if wrong || m.Button != Middle || e.mod != Control {
				t.Errorf("%v event %d: %+v", tc.denied, i, m)
			}
		}
	}
}
