package osdrive

import (
	"fmt"
	"time"

	"github.com/ebitengine/purego/objc"
)

// scRequest owns the submission block. The framework copies it for async use.
type scRequest struct {
	start   func(objc.Block) error
	retain  func(uintptr) uintptr
	release func(uintptr)
}

type scResult struct {
	ref uintptr
	err error
}

// An unbuffered send transfers ownership only if the caller actually receives.
// The deadline covers submission too, in case the system service stalls there.
func (r scRequest) wait(operation string, timeout time.Duration) (uintptr, error) {
	result := make(chan scResult)
	finished := make(chan struct{})
	defer close(finished)

	timer := time.NewTimer(timeout)
	defer timer.Stop()
	go r.submit(result, finished)

	select {
	case value := <-result:
		if value.err != nil {
			return 0, fmt.Errorf("%s: %w", operation, value.err)
		}

		return value.ref, nil
	case <-timer.C:
		return 0, fmt.Errorf("%s after %s: %w", operation, timeout, ErrTimeout)
	}
}

func (r scRequest) submit(result chan<- scResult, finished <-chan struct{}) {
	block := objc.NewBlock(func(_ objc.Block, ref uintptr, failure objc.ID) {
		select {
		case <-finished:
			return
		default:
		}

		value := r.borrow(ref, failure)
		select {
		case result <- value:
		case <-finished:
			if value.ref != 0 {
				r.release(value.ref)
			}
		}
	})
	defer block.Release()

	if err := r.start(block); err != nil {
		select {
		case result <- scResult{err: err}:
		case <-finished:
		}
	}
}

// Only retained references and copied error codes can outlive the callback.
func (r scRequest) borrow(ref uintptr, failure objc.ID) scResult {
	if failure != 0 {
		return scResult{err: captureFailure(scObject{id: failure}.code())}
	}
	if ref == 0 {
		return scResult{err: ErrNotFound}
	}

	return scResult{ref: r.retain(ref)}
}

func captureFailure(code int) error {
	const (
		declined  = -3801 // SCStreamErrorUserDeclined
		noWindows = -3813 // SCStreamErrorNoWindowList
		noScreens = -3814 // SCStreamErrorNoDisplayList
		missing   = -3815 // SCStreamErrorNoCaptureSource
	)
	switch code {
	case declined:
		return ErrPermission
	case noWindows, noScreens, missing:
		return ErrNotFound
	default:
		return fmt.Errorf("ScreenCaptureKit error %d", code)
	}
}
