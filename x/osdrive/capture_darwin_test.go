package osdrive

import (
	"errors"
	"image"
	"testing"
	"testing/synctest"
	"time"

	"github.com/ebitengine/purego/objc"
)

// fakeService copies the submitted block just as an escaping Cocoa block does.
type fakeService struct {
	block    objc.Block
	starts   int
	retains  int
	releases int
}

func (s *fakeService) request() scRequest {
	return scRequest{
		start: func(block objc.Block) error {
			s.starts++
			s.block = block.Copy()

			return nil
		},
		retain: func(ref uintptr) uintptr {
			s.retains++

			return ref
		},
		release: func(uintptr) { s.releases++ },
	}
}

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

func TestCompletion(t *testing.T) {
	const token = 42 // Opaque stand-in for a borrowed native object.
	for _, tc := range []struct {
		name string
		ref  uintptr
		want error
	}{
		{name: "image", ref: token},
		{name: "missing", want: ErrNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkCompletion(t, tc.ref, tc.want)
		})
	}
}

func TestLateCompletion(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var service fakeService
		ref, err := service.request().wait("content", desktopDeadline)
		if ref != 0 || !errors.Is(err, ErrTimeout) || err == ErrTimeout {
			t.Fatalf("timeout: %d, %v", ref, err)
		}

		synctest.Wait()
		if service.block == 0 {
			t.Fatal("no copied block after timeout")
		}
		defer service.block.Release()
		service.block.Invoke(uintptr(1), objc.ID(0))
		if service.retains != 0 || service.releases != 0 || service.starts != 1 {
			t.Errorf("late callback touched object or retried: %+v", service)
		}
	})
}

func TestTimeoutDuringRetain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var service fakeService
		request := service.request()
		resume := make(chan struct{})
		request.retain = func(ref uintptr) uintptr {
			<-resume

			return ref
		}
		request.start = func(block objc.Block) error {
			block.Invoke(uintptr(1), objc.ID(0))

			return nil
		}

		_, err := request.wait("image", time.Second)
		close(resume)
		synctest.Wait()
		if !errors.Is(err, ErrTimeout) || service.releases != 1 {
			t.Errorf("%v, releases %d", err, service.releases)
		}
	})
}

func checkCompletion(t *testing.T, token uintptr, want error) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		var service fakeService
		request := service.request()
		result := make(chan scResult, 1)
		go func() {
			ref, err := request.wait("image", desktopDeadline)
			result <- scResult{ref: ref, err: err}
		}()

		synctest.Wait()
		if service.block == 0 {
			t.Fatal("no copied block")
		}
		defer service.block.Release()
		service.block.Invoke(token, objc.ID(0))

		got := <-result
		if got.ref != token || !errors.Is(got.err, want) {
			t.Fatalf("result %d, %v", got.ref, got.err)
		}
		if got.err == nil {
			request.release(got.ref)
		}
		if service.retains != service.releases || service.starts != 1 {
			t.Errorf("unbalanced request: %+v", service)
		}
	})
}
