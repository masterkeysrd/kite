package animation

import (
	"image/color"
	"reflect"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/style"
)

func TestInterpolateStyle(t *testing.T) {
	s := style.S()
	gray := ColorInterpolator(color.Black, color.White, 0.5)

	tests := []struct {
		name       string
		a, b, want style.Style
		p          float64
	}{
		{
			name: "dimensions",
			a:    s.Width(style.Cells(2)).Height(style.Percent(20)),
			b:    s.Width(style.Cells(8)).Height(style.Percent(60)),
			want: s.Width(style.Cells(5)).Height(style.Percent(40)),
			p:    0.5,
		},
		{
			name: "different units",
			a:    s.Width(style.Auto),
			b:    s.Width(style.Fr(2)),
			want: s.Width(style.Fr(2)),
			p:    0.5,
		},
		{
			name: "color and border",
			a:    s.Background(color.Black).Border(style.SingleBorder().Color(color.Black)),
			b:    s.Background(color.White).Border(style.DoubleBorder().Color(color.White)),
			want: s.Background(gray).Border(style.DoubleBorder().Color(gray)),
			p:    0.5,
		},
		{
			name: "spacing",
			a:    s.Padding(0).Margin(4),
			b:    s.Padding(2, 4, 6, 8).Margin(0),
			want: s.Padding(1, 2, 3, 4).Margin(2),
			p:    0.5,
		},
		{
			name: "flex and gaps",
			a:    s.Flex(0, 2, style.Cells(4)).Gap(0).GridRowGap(4),
			b:    s.Flex(4, 0, style.Cells(0)).Gap(2, 4).GridRowGap(0),
			want: s.Flex(2, 1, style.Cells(2)).Gap(1, 2).GridRowGap(2),
			p:    0.5,
		},
		{
			name: "grid",
			a:    s.GridTemplateColumns(style.Fr(2)),
			b:    s.GridTemplateColumns(style.Fr(4)),
			want: s.GridTemplateColumns(style.Fr(3)),
			p:    0.5,
		},
		{
			name: "sparse before",
			a:    s.Bold(true),
			b:    s.Italic(true),
			want: s.Bold(true),
			p:    0.49,
		},
		{
			name: "sparse after",
			a:    s.Bold(true),
			b:    s.Italic(true),
			want: s.Italic(true),
			p:    0.5,
		},
		{
			name: "discrete",
			a:    s.Display(style.DisplayFlex),
			b:    s.Display(style.DisplayGrid),
			want: s.Display(style.DisplayGrid),
			p:    0.5,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := InterpolateStyle(tc.a, tc.b, tc.p); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("frame = %v; want %v", got, tc.want)
			}
		})
	}
}

type manualFrames struct {
	next func(time.Time)
}

var _ FrameScheduler = (*manualFrames)(nil)

func (w *manualFrames) RequestAnimationFrame(fn func(time.Time)) func() {
	w.next = fn
	return func() { w.next = nil }
}

func TestCancelDuringFinalUpdate(t *testing.T) {
	w := &manualFrames{}
	var p *Playback

	tween := Int(0, 1, 0, func(int) {
		p.Cancel()
	}).OnComplete(func() {
		t.Fatal("cancelled tween completed")
	})

	p = Play(w, tween)
	w.next(time.Time{})

	if !p.IsDone() {
		t.Fatal("cancelled tween still active")
	}
}

func TestPlayCancel(t *testing.T) {
	w := &manualFrames{}
	tween := Int(0, 10, time.Second, func(int) {}).
		OnComplete(func() {
			t.Fatal("cancelled tween completed")
		})

	if !Play(nil, tween).IsDone() || !Play(w, nil).IsDone() {
		t.Fatal("nil playback not done")
	}

	p := Play(w, tween)
	if p.IsDone() {
		t.Fatal("new playback done")
	}

	w.next(time.Time{})
	pending := w.next
	p.Cancel()
	p.Cancel()
	pending(time.Now())

	if !p.IsDone() || w.next != nil {
		t.Fatal("cancel did not stop scheduling")
	}
}
