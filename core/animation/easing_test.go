package animation_test

import (
	"math"
	"testing"

	"github.com/masterkeysrd/kite/core/animation"
)

const easingTolerance = 1e-4

func TestCubicBezierEndpoints(t *testing.T) {
	t.Parallel()

	for name, fn := range map[string]animation.EasingFunction{
		"ease":        animation.Ease,
		"ease-in":     animation.EaseIn,
		"ease-out":    animation.EaseOut,
		"ease-in-out": animation.EaseInOut,
		"custom":      animation.CubicBezier(0.1, -0.5, 0.9, 1.5),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if got := fn(0); got != 0 {
				t.Errorf("f(0) = %v, want 0", got)
			}
			if got := fn(1); got != 1 {
				t.Errorf("f(1) = %v, want 1", got)
			}
			if got := fn(-1); got != 0 {
				t.Errorf("f(-1) = %v, want 0", got)
			}
			if got := fn(2); got != 1 {
				t.Errorf("f(2) = %v, want 1", got)
			}
		})
	}
}

func TestCubicBezierKnownValues(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name string
		fn   animation.EasingFunction
		in   float64
		want float64
	}{
		{"ease 0.5", animation.Ease, 0.5, 0.8024},
		{"ease-in 0.5", animation.EaseIn, 0.5, 0.3153},
		{"ease-out 0.5", animation.EaseOut, 0.5, 0.6847},
		{"ease-in-out 0.5", animation.EaseInOut, 0.5, 0.5},
		{"ease-in-out 0.25", animation.EaseInOut, 0.25, 0.1291},
		{"ease-in-out 0.75", animation.EaseInOut, 0.75, 0.8709},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := tc.fn(tc.in); math.Abs(got-tc.want) > easingTolerance {
				t.Errorf("f(%v) = %v, want %v", tc.in, got, tc.want)
			}
		})
	}
}

func TestCubicBezierSolvesXAccurately(t *testing.T) {
	t.Parallel()

	for _, curve := range [][4]float64{
		{0.25, 0.1, 0.25, 1},
		{0.42, 0, 1, 1},
		{0, 0, 0.58, 1},
		{1, 0, 0, 1},
		{0.9, 0.9, 0.1, 0.1},
		{0, 1, 1, 0},
	} {
		fn := animation.CubicBezier(curve[0], curve[1], curve[2], curve[3])
		prev := -math.MaxFloat64

		for i := 1; i < 1000; i++ {
			got := fn(float64(i) / 1000)
			if math.IsNaN(got) || got < -0.5 || got > 1.5 {
				t.Fatalf("curve %v: f(%d/1000) = %v", curve, i, got)
			}
			if curve[1] >= 0 && curve[1] <= 1 && curve[3] >= 0 && curve[3] <= 1 && got < prev-1e-6 {
				t.Fatalf("curve %v: not monotonic at %d/1000", curve, i)
			}
			prev = got
		}
	}
}

func TestCubicBezierClampsX(t *testing.T) {
	t.Parallel()

	clamped := animation.CubicBezier(-2, 0.3, 3, 0.8)
	reference := animation.CubicBezier(0, 0.3, 1, 0.8)

	for _, in := range []float64{0.1, 0.4, 0.5, 0.9} {
		if got, want := clamped(in), reference(in); got != want {
			t.Errorf("f(%v) = %v, want %v", in, got, want)
		}
	}
}

func TestCubicBezierLinearIdentity(t *testing.T) {
	t.Parallel()

	fn := animation.CubicBezier(0.3, 0.3, 0.7, 0.7)
	for _, in := range []float64{0, 0.2, 0.5, 0.99, 1} {
		if got := fn(in); math.Abs(got-in) > 1e-9 {
			t.Errorf("f(%v) = %v, want identity", in, got)
		}
	}
}

func TestCubicBezierOvershoot(t *testing.T) {
	t.Parallel()

	fn := animation.CubicBezier(0.3, -0.5, 0.7, 1.5)
	if got := fn(0.1); got >= 0 {
		t.Errorf("f(0.1) = %v, want undershoot below 0", got)
	}
	if got := fn(0.9); got <= 1 {
		t.Errorf("f(0.9) = %v, want overshoot above 1", got)
	}
}

func TestSteps(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name  string
		count int
		pos   animation.StepPosition
		in    []float64
		want  []float64
	}{
		{
			name:  "jump-end 4",
			count: 4,
			pos:   animation.StepJumpEnd,
			in:    []float64{0, 0.2, 0.25, 0.49, 0.5, 0.99, 1},
			want:  []float64{0, 0, 0.25, 0.25, 0.5, 0.75, 1},
		},
		{
			name:  "jump-start 4",
			count: 4,
			pos:   animation.StepJumpStart,
			in:    []float64{0, 0.2, 0.25, 0.99, 1},
			want:  []float64{0.25, 0.25, 0.5, 1, 1},
		},
		{
			name:  "jump-none 3",
			count: 3,
			pos:   animation.StepJumpNone,
			in:    []float64{0, 0.33, 0.34, 0.67, 0.99, 1},
			want:  []float64{0, 0, 0.5, 1, 1, 1},
		},
		{
			name:  "jump-both 2",
			count: 2,
			pos:   animation.StepJumpBoth,
			in:    []float64{0, 0.49, 0.5, 0.99, 1},
			want:  []float64{1.0 / 3, 1.0 / 3, 2.0 / 3, 2.0 / 3, 1},
		},
		{
			name:  "count clamped to 1",
			count: 0,
			pos:   animation.StepJumpEnd,
			in:    []float64{0, 0.5, 1},
			want:  []float64{0, 0, 1},
		},
		{
			name:  "jump-none clamped to 2",
			count: 1,
			pos:   animation.StepJumpNone,
			in:    []float64{0, 0.49, 0.5, 1},
			want:  []float64{0, 0, 1, 1},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			fn := animation.Steps(tc.count, tc.pos)
			for i, in := range tc.in {
				if got := fn(in); math.Abs(got-tc.want[i]) > 1e-9 {
					t.Errorf("f(%v) = %v, want %v", in, got, tc.want[i])
				}
			}
		})
	}
}

func TestStepPositionString(t *testing.T) {
	t.Parallel()

	for pos, want := range map[animation.StepPosition]string{
		animation.StepJumpEnd:      "jump-end",
		animation.StepJumpStart:    "jump-start",
		animation.StepJumpNone:     "jump-none",
		animation.StepJumpBoth:     "jump-both",
		animation.StepPosition(99): "unknown",
	} {
		if got := pos.String(); got != want {
			t.Errorf("String() = %q, want %q", got, want)
		}
	}
}
