package osdrive

import (
	"errors"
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

func checkCompletion(t *testing.T, token uintptr, want error) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		var service fakeService
		request := service.request()
		result := make(chan scResult, 1)
		go func() {
			ref, err := request.wait("image", imageTimeout)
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

func TestLateCompletion(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var service fakeService
		ref, err := service.request().wait("content", contentTimeout)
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
