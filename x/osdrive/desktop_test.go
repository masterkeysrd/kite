package osdrive

import (
	"errors"
	"image"
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

func TestDesktopScale(t *testing.T) {
	for _, tc := range []struct {
		gdk, qt, resources string
		want               float64
	}{
		{want: 1},
		{resources: "Xft.dpi:\t144\n", want: 1.5},
		{resources: "Xft.dpi: -1", want: 1},
		{gdk: "bad", qt: "1.25", resources: "Xft.dpi: 192", want: 1.25},
		{gdk: "2", qt: "1.25", want: 2},
	} {
		if got := desktopScale(tc.gdk, tc.qt, tc.resources); got != tc.want {
			t.Errorf("%+v: got %v", tc, got)
		}
	}
}

func fakeDesktop(t *testing.T) desktop {
	t.Helper()
	d, err := newDesktop([]monitor{
		{id: 2, pixels: image.Rect(0, 0, 1200, 900), scale: 1.5},
		{id: 1, pixels: image.Rect(1200, 0, 2800, 900), scale: 1, main: true},
	})
	if err != nil {
		t.Fatal(err)
	}

	return d
}

func TestMonitorCoordinates(t *testing.T) {
	d := fakeDesktop(t)
	list := d.displays()
	if len(list) != 2 || !list[0].Main || list[1].Bounds.Origin.X != -800 {
		t.Fatalf("monitors: %+v", list)
	}
	for _, m := range list {
		p, err := d.pointer(m.Bounds.Origin, m.ID)
		if err != nil || p != d.rectangle(m.Bounds, m.Scale).Min {
			t.Errorf("pointer on %+v: %v, %v", m, p, err)
		}
	}
	for _, x := range []int{0, 150, 2799} {
		if int(absoluteAxis(x, 2800))*2800>>16 != x {
			t.Errorf("wrong absolute coordinate: %d", x)
		}
	}

	r := Rect{Origin: Point{X: 4, Y: 8}, Size: Size{Width: 80, Height: 40}}
	shot, pixels, err := d.region(list[1].plan(r), d.monitors[1].pixels)
	if err != nil || pixels != image.Rect(6, 12, 126, 72) || shot.Scale != 1.5 {
		t.Errorf("crop %+v: %v, %v", shot, pixels, err)
	}
}

func TestNativeWindows(t *testing.T) {
	d := fakeDesktop(t)
	r := image.Rect(1000, 20, 1250, 150)
	items := map[uintptr]nativeWindow{
		1: {id: 1, pixels: r, owner: App{PID: 10}},
		2: {id: 2, pixels: r, hidden: true},
		3: {id: 3, pixels: r, title: "front"},
		4: {id: 4, pixels: image.Rect(-50, 0, -10, 10)},
	}
	lookup := func(id uintptr) nativeWindow { return items[id] }
	ids := frontToBack([]uintptr{1, 2, 3, 4})
	for _, tc := range []struct {
		opts WindowOptions
		want []WindowID
	}{
		{want: []WindowID{3, 1}},
		{opts: WindowOptions{PID: 10}, want: []WindowID{1}},
		{opts: WindowOptions{IncludeAll: true}, want: []WindowID{4, 3, 2, 1}},
	} {
		var got []WindowID
		for _, w := range d.list(ids, tc.opts, lookup) {
			got = append(got, w.ID)
			if w.OnScreen && w.Display != 2 {
				t.Errorf("wrong monitor: %+v", w)
			}
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%v: %v want %v", tc.opts, got, tc.want)
		}
	}
	for target, want := range map[WindowID]error{1: ErrUnsupported, 3: nil} {
		if err := uncovered(ids, target, r, lookup); !errors.Is(err, want) {
			t.Errorf("window %v: %v", target, err)
		}
	}
	frame := r.Inset(-5)
	for flags, want := range map[uint32]image.Rectangle{ignoreFrame: r, 0: frame} {
		if got := (capturePlan{flags: flags}).windowArea(r, frame); got != want {
			t.Errorf("frame %v: %v", flags, got)
		}
	}
}

func TestVerifiedOwner(t *testing.T) {
	for _, tc := range []struct {
		first, last   uintptr
		pid           int
		failure, want error
	}{
		{first: 1, last: 1, pid: 7},
		{first: 1, last: 2, pid: 7, want: ErrNotFound},
		{first: 1, last: 1, want: ErrNotFound},
		{first: 1, last: 1, pid: 7, failure: ErrPermission, want: ErrPermission},
		{want: ErrNotFound},
	} {
		current := tc.first
		app, err := verifiedOwner(func() uintptr { return current }, func(uintptr) (App, error) {
			current = tc.last

			return App{PID: tc.pid}, tc.failure
		})
		wrongOwner := err == nil && app.PID != tc.pid || err != nil && app.PID != 0
		if !errors.Is(err, tc.want) || wrongOwner {
			t.Errorf("%+v: %+v, %v", tc, app, err)
		}
	}
}

func TestNativeErrors(t *testing.T) {
	cases := map[uint32]error{0: nil, 3: ErrNotFound, 8: ErrUnsupported, 10: ErrPermission}
	for code, want := range cases {
		if !errors.Is(xFailure(code), want) {
			t.Errorf("X error %d: %v", code, xFailure(code))
		}
	}
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		release := make(chan struct{})
		defer close(release)
		_, err := boundedCapture(capturePlan{}, func(capturePlan) (Capture, error) {
			<-release

			return Capture{}, nil
		})
		if !errors.Is(err, ErrTimeout) || time.Since(start) != desktopDeadline {
			t.Fatal(err)
		}
	})
}
