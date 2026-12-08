package style

import (
	"encoding/json"
	"image/color"
	"math"
	"testing"
	"time"
	"unsafe"

	"github.com/masterkeysrd/kite/core/animation"
)

func TestTransformAffectsPaintOnly(t *testing.T) {
	base := DefaultStyle()
	moved := S().Transform(Translate(Cells(4), Pct(50))).Apply(base)
	if base.AffectsLayout(&moved) {
		t.Fatal("Transform must not trigger layout")
	}
	if !base.AffectsPaint(&moved) {
		t.Fatal("Transform change must trigger paint")
	}
	if !DefaultStyle().Transform.IsZero() {
		t.Fatal("default Transform should be zero")
	}
	if !TransformNone.IsZero() {
		t.Fatal("TransformNone should be zero")
	}
	if moved.Transform.IsZero() {
		t.Fatal("non-zero Transform reported IsZero() == true")
	}
	chained := S().TranslateX(Cells(4)).TranslateY(Pct(50)).Apply(base)
	if chained.Transform != moved.Transform {
		t.Fatalf("chained TranslateX/TranslateY = %+v, want %+v", chained.Transform, moved.Transform)
	}

	anim := &Animation{
		From:     S().Transform(TranslateX(Cells(0))),
		To:       S().Transform(TranslateX(Cells(8))),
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

func TestTransformResolveAndString(t *testing.T) {
	tests := []struct {
		name     string
		tr       Transform
		w, h     int
		wantDX   int
		wantDY   int
		wantZero bool
		wantStr  string
	}{
		{
			name:     "none",
			tr:       TransformNone,
			w:        10,
			h:        4,
			wantZero: true,
			wantStr:  "none",
		},
		{
			name:     "zero cells and zero percent",
			tr:       Translate(Cells(0), Pct(0)),
			w:        10,
			h:        4,
			wantZero: true,
			wantStr:  "none",
		},
		{
			name:    "cells positive and negative",
			tr:      Translate(Cells(5), Cells(-2)),
			w:       10,
			h:       4,
			wantDX:  5,
			wantDY:  -2,
			wantStr: "translate(5, -2)",
		},
		{
			name:    "percent rounding positive",
			tr:      Translate(Pct(50), Pct(25)),
			w:       11, // 5.5 -> rounds to 6
			h:       5,  // 1.25 -> rounds to 1
			wantDX:  6,
			wantDY:  1,
			wantStr: "translate(50%, 25%)",
		},
		{
			name:    "percent rounding negative",
			tr:      TranslateX(Pct(-50)),
			w:       9, // -4.5 -> rounds to -5
			h:       4,
			wantDX:  -5,
			wantDY:  0,
			wantStr: "translate(-50%, 0)",
		},
		{
			name:    "translateY only",
			tr:      TranslateY(Cells(3)),
			w:       10,
			h:       4,
			wantDX:  0,
			wantDY:  3,
			wantStr: "translate(0, 3)",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.tr.IsZero(); got != tc.wantZero {
				t.Errorf("IsZero() = %v, want %v", got, tc.wantZero)
			}
			dx, dy := tc.tr.Resolve(tc.w, tc.h)
			if dx != tc.wantDX || dy != tc.wantDY {
				t.Errorf("Resolve(%d, %d) = (%d, %d), want (%d, %d)", tc.w, tc.h, dx, dy, tc.wantDX, tc.wantDY)
			}
			if got := tc.tr.String(); got != tc.wantStr {
				t.Errorf("String() = %q, want %q", got, tc.wantStr)
			}
		})
	}
}

func TestTransformInterpolate(t *testing.T) {
	tests := []struct {
		name string
		from Transform
		to   Transform
		p    float64
		want Transform
	}{
		{
			name: "cells midpoint",
			from: Translate(Cells(0), Cells(-4)),
			to:   Translate(Cells(10), Cells(4)),
			p:    0.5,
			want: Translate(Cells(5), Cells(0)),
		},
		{
			name: "percent midpoint",
			from: TranslateX(Pct(0)),
			to:   TranslateX(Pct(150)),
			p:    0.5,
			want: TranslateX(Pct(75)),
		},
		{
			name: "none to cells",
			from: TransformNone,
			to:   Translate(Cells(10), Cells(-6)),
			p:    0.5,
			want: Translate(Cells(5), Cells(-3)),
		},
		{
			name: "percent to none",
			from: TranslateY(Pct(80)),
			to:   TransformNone,
			p:    0.25,
			want: TranslateY(Pct(60)),
		},
		{
			name: "zero cells to percent",
			from: TranslateX(Cells(0)),
			to:   TranslateX(Pct(100)),
			p:    0.5,
			want: TranslateX(Pct(50)),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := Interpolate(S().Transform(tc.from), S().Transform(tc.to), tc.p)
			if !got.TransformOpt().IsSet() {
				t.Fatal("expected interpolated Transform to be set")
			}
			if got.TransformOpt().Value() != tc.want {
				t.Errorf("Transform = %v, want %v", got.TransformOpt().Value(), tc.want)
			}
		})
	}
}

func TestAnimationProgressAndApplyPaint(t *testing.T) {
	sweep := &Animation{
		From:      S().Transform(TranslateX(Pct(0))).Opacity(0.2),
		To:        S().Transform(TranslateX(Pct(150))).Opacity(1.0),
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
	if mid.Transform.TranslateX != Pct(75) {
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

func TestAnimationDelayIterationsFillModeAndKeyframes(t *testing.T) {
	base := S().Opacity(1).Foreground(RGB(10, 20, 30)).Border(SingleBorder().Color(RGB(0, 0, 0))).Apply(DefaultStyle())

	// Delay + FillBackwards: applies initial stop during delay, reverts to base after completion.
	delayed := &Animation{
		From:     S().Opacity(0.25),
		To:       S().Opacity(0.75),
		Duration: 200 * time.Millisecond,
		Delay:    100 * time.Millisecond,
		FillMode: AnimationFillBackwards,
	}
	c0, active0 := delayed.ApplyAt(base, 50*time.Millisecond)
	if !active0 || math.Abs(float64(c0.Opacity-0.25)) > 1e-4 {
		t.Fatalf("during delay FillBackwards = (%.2f, %v), want (0.25, true)", c0.Opacity, active0)
	}
	cDone, activeDone := delayed.ApplyAt(base, 400*time.Millisecond)
	if activeDone || math.Abs(float64(cDone.Opacity-1.0)) > 1e-4 {
		t.Fatalf("after completion FillBackwards = (%.2f, %v), want (1.0, false)", cDone.Opacity, activeDone)
	}

	// FillNone: does not apply during delay or after completion.
	fillNone := &Animation{
		From:     S().Opacity(0.2),
		To:       S().Opacity(0.8),
		Duration: 200 * time.Millisecond,
		Delay:    100 * time.Millisecond,
		FillMode: AnimationFillNone,
	}
	if c, active := fillNone.ApplyAt(base, 50*time.Millisecond); !active || c.Opacity != 1 {
		t.Fatalf("FillNone during delay = (%.2f, %v), want (1, true)", c.Opacity, active)
	}
	if c, active := fillNone.ApplyAt(base, 350*time.Millisecond); active || c.Opacity != 1 {
		t.Fatalf("FillNone after completion = (%.2f, %v), want (1, false)", c.Opacity, active)
	}

	// FillBoth + 2 alternating iterations finishes at 0.
	alt2 := &Animation{
		From:       S().Transform(TranslateX(Cells(0))),
		To:         S().Transform(TranslateX(Cells(10))),
		Duration:   100 * time.Millisecond,
		Delay:      50 * time.Millisecond,
		Iterations: 2,
		Direction:  AnimationAlternate,
		FillMode:   AnimationFillBoth,
	}
	if c, active := alt2.ApplyAt(base, 150*time.Millisecond); !active || c.Transform.TranslateX != Cells(10) {
		t.Fatalf("alt2 at cycle 1 peak = (%v, %v), want (10, true)", c.Transform.TranslateX, active)
	}
	if c, active := alt2.ApplyAt(base, 300*time.Millisecond); active || c.Transform.TranslateX != Cells(0) {
		t.Fatalf("alt2 finished = (%v, %v), want (0, false)", c.Transform.TranslateX, active)
	}

	// Multi-stop Keyframes + Border color paint-only invariant (must not mutate Edges or Styles).
	kfAnim := &Animation{
		Keyframes: []Keyframe{
			{Offset: 0.0, Style: S().Transform(TranslateX(Cells(0))).Border(DoubleBorder().Color(RGB(0, 0, 0)))},
			{Offset: 0.5, Style: S().Transform(TranslateX(Cells(10))).Border(DoubleBorder().Color(RGB(200, 100, 0)))},
			{Offset: 1.0, Style: S().Transform(TranslateX(Cells(20))).Border(DoubleBorder().Color(RGB(200, 100, 200)))},
		},
		Duration: 1000 * time.Millisecond,
	}
	if !kfAnim.AnimatesTransform() {
		t.Fatal("expected AnimatesTransform() == true")
	}
	cQ1, active := kfAnim.ApplyAt(base, 250*time.Millisecond)
	if !active {
		t.Fatal("expected keyframe animation active at 250ms")
	}
	if cQ1.Transform.TranslateX != Cells(5) {
		t.Fatalf("Q1 TranslateX = %v, want 5", cQ1.Transform.TranslateX)
	}
	if cQ1.Border.Styles.Top != BorderSingle {
		t.Fatalf("ApplyPaint mutated Border.Styles.Top to %v, want BorderSingle preserved", cQ1.Border.Styles.Top)
	}
	if r, g, b, _ := cQ1.Border.Colors.Top.RGBA(); r>>8 < 90 || r>>8 > 110 || g>>8 < 45 || g>>8 > 55 || b>>8 != 0 {
		t.Fatalf("Q1 Border.Colors.Top = %v, want ~RGB(100, 50, 0)", cQ1.Border.Colors.Top)
	}
}

func TestTransformAndAnimationStyleMergeEqualJSON(t *testing.T) {
	anim := &Animation{
		From:     S().Transform(TranslateX(Pct(0))).Foreground(RGB(10, 20, 30)),
		To:       S().Transform(TranslateX(Pct(100))).Foreground(RGB(200, 210, 220)),
		Duration: 500 * time.Millisecond,
		Ease:     animation.EaseInOutCubic,
		Infinite: true,
	}
	s := S().Transform(Translate(Cells(4), Cells(-1))).Animation(anim)
	if !s.TransformOpt().IsSet() || !s.AnimationOpt().IsSet() {
		t.Fatal("expected TransformOpt and AnimationOpt to be set")
	}
	if !s.Equal(S().Transform(Translate(Cells(4), Cells(-1))).Animation(anim)) {
		t.Fatal("equal styles reported Equal == false")
	}
	if s.Equal(S().Transform(TranslateX(Cells(2))).Animation(anim)) {
		t.Fatal("different Transforms reported Equal == true")
	}
	merged := S().Foreground(color.White).Merge(s)
	if merged.TransformOpt().Value() != Translate(Cells(4), Cells(-1)) || merged.AnimationOpt().Value() != anim {
		t.Fatal("Merge did not preserve Transform and Animation")
	}

	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatalf("Marshal(Style): %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("Unmarshal(Style): %v", err)
	}
	if _, ok := m["Transform"]; !ok {
		t.Fatalf("Style JSON missing Transform: %v", m)
	}
	if _, ok := m["Animation"]; !ok {
		t.Fatalf("Style JSON missing Animation: %v", m)
	}

	computed := s.Apply(DefaultStyle())
	if _, err := json.Marshal(&computed); err != nil {
		t.Fatalf("Marshal(Computed) with Ease animation failed: %v", err)
	}
	t.Logf("sizeof(style.Computed) = %d bytes (budget <= 888)", unsafe.Sizeof(Computed{}))
}

func BenchmarkTransformResolve(b *testing.B) {
	tr := Translate(Pct(50), Cells(-2))
	b.ReportAllocs()
	for b.Loop() {
		_, _ = tr.Resolve(80, 24)
	}
}

func BenchmarkAnimationApplyPaint(b *testing.B) {
	anim := &Animation{
		From:      S().Transform(TranslateX(Pct(0))),
		To:        S().Transform(TranslateX(Pct(150))),
		Duration:  900 * time.Millisecond,
		Ease:      animation.EaseInOutCubic,
		Direction: AnimationAlternate,
		Infinite:  true,
	}
	base := DefaultStyle()
	b.ReportAllocs()
	for i := range b.N {
		t, _ := anim.Progress(time.Duration(i%1800) * time.Millisecond)
		_ = anim.ApplyPaint(base, t)
	}
}

func BenchmarkAnimationApplyAt_Keyframes(b *testing.B) {
	anim := &Animation{
		Keyframes: []Keyframe{
			{Offset: 0.0, Style: S().Transform(TranslateX(Cells(0))).Opacity(0.2)},
			{Offset: 0.5, Style: S().Transform(TranslateX(Cells(10))).Opacity(1.0)},
			{Offset: 1.0, Style: S().Transform(TranslateX(Cells(0))).Opacity(0.2)},
		},
		Duration: 1000 * time.Millisecond,
		Infinite: true,
	}
	base := DefaultStyle()
	b.ReportAllocs()
	for i := range b.N {
		_, _ = anim.ApplyAt(base, time.Duration(i%1000)*time.Millisecond)
	}
}
