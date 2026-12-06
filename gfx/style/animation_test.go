package style

import (
	"math"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/animation"
)

func TestTransformAffectsPaintOnly(t *testing.T) {
	base := DefaultStyle()
	moved := S().Transform(Translate(Px(12), Percent(50))).Apply(base)
	if base.AffectsLayout(&moved) {
		t.Fatal("Transform must not trigger layout")
	}
	if !base.AffectsPaint(&moved) {
		t.Fatal("Transform change must trigger paint")
	}
	if !DefaultStyle().Transform.IsZero() {
		t.Fatal("default Transform should be zero")
	}
	if moved.Transform.IsZero() {
		t.Fatal("non-zero Transform reported IsZero() == true")
	}

	anim := &Animation{
		From:     S().Transform(TranslateX(Px(0))),
		To:       S().Transform(TranslateX(Px(20))),
		Duration: time.Second,
	}
	animated := S().Animation(anim).Apply(base)
	if base.AffectsLayout(&animated) {
		t.Fatal("Animation must not trigger layout")
	}
	if !base.AffectsPaint(&animated) {
		t.Fatal("Animation change must trigger paint")
	}
}

func TestAnimationProgressAndApplyPaint(t *testing.T) {
	sweep := &Animation{
		From:      S().Transform(TranslateX(Percent(0))).Opacity(0.2),
		To:        S().Transform(TranslateX(Percent(150))).Opacity(1.0),
		Duration:  900 * time.Millisecond,
		Ease:      animation.EaseInOutCubic,
		Direction: AnimationAlternate,
		Infinite:  true,
	}
	check := func(d time.Duration, wantT float64, wantActive bool) {
		t.Helper()
		gotT, active := sweep.Progress(d)
		if active != wantActive {
			t.Fatalf("Progress(%v) active=%v, want %v", d, active, wantActive)
		}
		if math.Abs(gotT-wantT) > 1e-4 {
			t.Fatalf("Progress(%v) t=%v, want %v", d, gotT, wantT)
		}
	}
	check(0, 0, true)
	check(450*time.Millisecond, 0.5, true)
	check(900*time.Millisecond, 1, true)
	check(1350*time.Millisecond, 0.5, true)
	check(1800*time.Millisecond, 0, true)

	mid := sweep.ApplyPaint(DefaultStyle(), 0.5)
	if mid.Transform.TranslateX != Percent(75) {
		t.Fatalf("mid TranslateX = %v, want 75%%", mid.Transform.TranslateX)
	}
	if math.Abs(float64(mid.Opacity-0.6)) > 1e-4 {
		t.Fatalf("mid Opacity = %v, want 0.6", mid.Opacity)
	}

	finite := &Animation{
		From:     S().Opacity(0),
		To:       S().Opacity(1),
		Duration: 200 * time.Millisecond,
	}
	if gotT, active := finite.Progress(250 * time.Millisecond); gotT != 1 || active {
		t.Fatalf("finished finite animation returned (%v, %v), want (1, false)", gotT, active)
	}
}

func BenchmarkAnimationApplyPaint(b *testing.B) {
	anim := &Animation{
		From:      S().Transform(TranslateX(Percent(0))),
		To:        S().Transform(TranslateX(Percent(150))),
		Duration:  900 * time.Millisecond,
		Ease:      animation.EaseInOutCubic,
		Direction: AnimationAlternate,
		Infinite:  true,
	}
	base := DefaultStyle()
	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		t, _ := anim.Progress(time.Duration(i%1800) * time.Millisecond)
		_ = anim.ApplyPaint(base, t)
	}
}
