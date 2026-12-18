package osdrive

import (
	"errors"
	"image"
	"testing"
	"time"

	"github.com/ebitengine/purego/objc"
)

func TestCaptureSelection(t *testing.T) {
	choose := captureRuntime.selectCapture
	quartz := captureRuntime.coreGraphics
	kit := captureRuntime.screenCaptureKit
	for _, tc := range []struct {
		name    string
		run     func(captureRuntime, capturePlan) (Capture, error)
		missing bool
		empty   bool
		old     bool
		failure error
		calls   string
		want    error
	}{
		{name: "present", run: choose, calls: "Q"},
		{name: "missing", run: choose, missing: true, calls: "K"},
		{name: "empty", run: choose, empty: true, calls: "QK"},
		{name: "old", run: choose, old: true, calls: "Q"},
		{name: "neither", run: choose, missing: true, old: true, want: ErrUnsupported},
		{name: "empty old", run: choose, empty: true, old: true, calls: "Q", want: ErrUnsupported},
		{name: "forced quartz", run: quartz, calls: "Q"},
		{name: "forced empty", run: quartz, empty: true, calls: "Q", want: ErrNotFound},
		{name: "forced absent", run: quartz, missing: true, want: ErrUnsupported},
		{name: "forced kit", run: kit, calls: "K"},
		{name: "forced old", run: kit, old: true, want: ErrUnsupported},
		{name: "forced timeout", run: kit, failure: ErrTimeout, calls: "K", want: ErrTimeout},
		{name: "failure", run: choose, failure: ErrNotFound, calls: "Q", want: ErrNotFound},
		{
			name:    "timeout",
			run:     choose,
			empty:   true,
			failure: ErrTimeout,
			calls:   "QK",
			want:    ErrTimeout,
		},
	} {
		var calls string
		r := captureRuntime{
			allowed: func() bool { return true },
			quartz: func(capturePlan, Rect) (Capture, error) {
				calls += "Q"
				if tc.empty {
					return Capture{}, nil
				}

				return Capture{Image: image.Black}, tc.failure
			},
			kit: func(capturePlan, Rect) (Capture, error) {
				calls += "K"

				return Capture{Image: image.White}, tc.failure
			},
		}
		if tc.missing {
			r.quartz = nil
		}
		if tc.old {
			r.kit = nil
		}

		got, err := tc.run(r, capturePlan{})
		if !errors.Is(err, tc.want) || calls != tc.calls || (err == nil && got.Image == nil) {
			t.Errorf("%s: %q, %v; want %q, %v", tc.name, calls, err, tc.calls, tc.want)
		}
	}
}

func TestCapturePermission(t *testing.T) {
	r := captureRuntime{
		allowed: func() bool { return false },
		quartz:  capturePlan.windowListImage,
		kit:     capturePlan.snapshotImage,
	}
	for _, take := range []func(capturePlan) (Capture, error){
		r.selectCapture,
		r.coreGraphics,
		r.screenCaptureKit,
	} {
		if _, err := take(capturePlan{}); !errors.Is(err, ErrPermission) {
			t.Errorf("permission: %v", err)
		}
	}

	for _, tc := range []struct {
		code int
		want error
	}{
		{code: -3801, want: ErrPermission},
		{code: -3813, want: ErrNotFound},
		{code: -3814, want: ErrNotFound},
		{code: -3815, want: ErrNotFound},
	} {
		if got := captureFailure(tc.code); !errors.Is(got, tc.want) {
			t.Errorf("code %d: %v, want %v", tc.code, got, tc.want)
		}
	}
}

func TestForeignBlock(t *testing.T) {
	const deadline = 5 * time.Second // Allow dispatch to start a worker on busy hosts.
	var queue dispatch
	if err := queue.load(); err != nil {
		t.Fatal(err)
	}

	done := make(chan struct{}, 1)
	block := objc.NewBlock(func(objc.Block) {
		done <- struct{}{}
	})
	queue.async(queue.global(0, 0), block)
	block.Release()

	select {
	case <-done:
	case <-time.After(deadline):
		t.Fatal("dispatch worker did not invoke the copied block")
	}
}
