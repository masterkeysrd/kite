package osdrive

import (
	"bytes"
	"errors"
	"image"
	"testing"
	"time"
)

func TestCapturePlan(t *testing.T) {
	w := Window{
		ID:       7,
		Bounds:   Rect{Origin: Point{X: -40, Y: 30}, Size: Size{Width: 100, Height: 60}},
		OnScreen: true,
		Display:  1,
	}
	for _, tc := range []struct {
		mode           CaptureMode
		flags, options uint32
		id             WindowID
	}{
		{mode: WindowOnly, flags: 9, options: 8, id: 7},
		{mode: WithFrame, flags: 8, options: 8, id: 7},
		{mode: OnScreen, flags: 8, options: 1},
	} {
		opts := CaptureOptions{Mode: tc.mode}
		p, err := w.plan(opts)
		if err != nil || p.flags != tc.flags || p.options != tc.options || p.window != tc.id {
			t.Errorf("%+v: %+v %v", tc, p, err)
		}
		hidden := w
		hidden.OnScreen = false
		if _, err := hidden.plan(opts); !errors.Is(err, ErrNotFound) {
			t.Errorf("hidden: %v", err)
		}
		if tc.mode == WindowOnly {
			continue
		}
		if _, err := (Display{}).Capture(opts); err == nil || errors.Is(err, ErrUnsupported) {
			t.Errorf("display mode %d: %v", tc.mode, err)
		}
	}
}

func TestCapturePlanDeadline(t *testing.T) {
	w := Window{ID: 7, OnScreen: true, Display: 1}
	for _, tc := range []struct {
		timeout, want time.Duration
	}{
		{want: desktopDeadline},
		{timeout: -time.Second, want: desktopDeadline},
		{timeout: time.Second, want: time.Second},
	} {
		p, err := w.plan(CaptureOptions{Timeout: tc.timeout})
		if err != nil || p.deadline() != tc.want {
			t.Errorf("timeout %v: deadline %v, %v", tc.timeout, p.deadline(), err)
		}
		if got := (Display{}).plan(Rect{}); got.deadline() != desktopDeadline {
			t.Errorf("display default deadline %v", got.deadline())
		}
	}
}

func TestRegion(t *testing.T) {
	bounds := Rect{Origin: Point{X: -100, Y: 10}, Size: Size{Width: 100, Height: 30}}
	frame := Rect{Origin: Point{X: -110}, Size: Size{Width: 120, Height: 50}}
	region := Rect{Origin: Point{X: -8, Y: -5}, Size: Size{Width: 15, Height: 10}}
	for _, tc := range []struct {
		area, region, want Rect
	}{
		{area: bounds, want: bounds},
		{area: frame, want: frame},
		{
			area:   frame,
			region: region,
			want:   Rect{Origin: Point{X: -108, Y: 5}, Size: region.Size},
		},
		{
			area:   bounds,
			region: region,
			want:   Rect{Origin: bounds.Origin, Size: Size{Width: 7, Height: 5}},
		},
	} {
		plan := capturePlan{bounds: bounds, region: tc.region}
		got, err := plan.area(tc.area)
		if err != nil || got != tc.want {
			t.Errorf("%+v: %+v %v", tc, got, err)
		}
	}
}

func TestMeasured(t *testing.T) {
	bounds := Rect{Size: Size{Width: 10, Height: 6}}
	for _, scale := range []float64{1, 1.5, 2} {
		size := image.Pt(int(10*scale), int(6*scale))
		shot, err := measured(image.NewRGBA(image.Rectangle{Max: size}), bounds)
		if err != nil || shot.Image == nil || shot.Scale != scale {
			t.Fatalf("scale %v: %+v %v", scale, shot, err)
		}
		pixels := shot.Image.Bounds().Size()
		s := shot.Bounds.Size
		if float64(pixels.X) != s.Width*shot.Scale || float64(pixels.Y) != s.Height*shot.Scale {
			t.Errorf("%v: %+v", pixels, shot)
		}
	}
	if _, err := measured(image.NewRGBA(image.Rect(0, 0, 20, 6)), bounds); err == nil {
		t.Error("accepted inconsistent image height")
	}
}

func TestBGRA(t *testing.T) {
	for _, tc := range []struct {
		opaque bool
		want   []byte
	}{
		{want: []byte{3, 2, 1, 4, 7, 6, 5, 8}},
		{opaque: true, want: []byte{3, 2, 1, 255, 7, 6, 5, 255}},
	} {
		b := bitmap{
			size:   image.Pt(1, 2),
			stride: 6,
			pixels: []byte{1, 2, 3, 4, 0, 0, 5, 6, 7, 8, 0, 0},
			opaque: tc.opaque,
		}
		img, err := b.rgba()
		if err != nil || img == nil || !bytes.Equal(img.Pix, tc.want) {
			t.Errorf("%v: %v %v", tc, img, err)
		}
		b.pixels = b.pixels[:1]
		if _, err := b.rgba(); err == nil {
			t.Error("accepted truncated data")
		}
	}
}
