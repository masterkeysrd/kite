//go:build linux

package wake

import (
	"encoding/binary"
	"errors"
	"sync/atomic"
	"time"

	"golang.org/x/sys/unix"
)

// Waker wakes a ppoll-based Linux event loop from any goroutine using eventfd.
type Waker struct {
	fd     int
	batch  Batch
	closed atomic.Bool
}

// NewWaker creates a non-blocking eventfd waker.
func NewWaker() (*Waker, error) {
	fd, err := unix.Eventfd(0, unix.EFD_NONBLOCK|unix.EFD_CLOEXEC)
	if err != nil {
		return nil, err
	}
	return &Waker{fd: fd}, nil
}

// FD returns the underlying eventfd file descriptor for polling.
func (w *Waker) FD() int {
	return w.fd
}

// Wake schedules a wakeup if one is not already pending. Safe from any goroutine.
func (w *Waker) Wake() {
	if w.closed.Load() || !w.batch.Request() {
		return
	}
	var buf [8]byte
	binary.LittleEndian.PutUint64(buf[:], 1)
	for {
		_, err := unix.Write(w.fd, buf[:])
		if err == unix.EINTR {
			continue
		}
		return
	}
}

// Drain clears the pending batch flag and drains any queued counts from the eventfd.
func (w *Waker) Drain() {
	w.batch.Consume()
	var buf [8]byte
	for {
		_, err := unix.Read(w.fd, buf[:])
		if err == unix.EINTR {
			continue
		}
		return
	}
}

// Pending reports whether a wake was requested and not yet consumed.
func (w *Waker) Pending() bool {
	return w.batch.Pending()
}

// Close closes the underlying eventfd.
func (w *Waker) Close() error {
	if w.closed.Swap(true) {
		return nil
	}
	return unix.Close(w.fd)
}

// Poll waits on fds using ppoll (available on both amd64 and arm64 Linux). A negative
// timeout blocks indefinitely; EINTR is retried transparently.
func Poll(fds []unix.PollFd, timeout time.Duration) (int, error) {
	var ts *unix.Timespec
	if timeout >= 0 {
		t := unix.NsecToTimespec(timeout.Nanoseconds())
		ts = &t
	}
	for {
		n, err := unix.Ppoll(fds, ts, nil)
		if errors.Is(err, unix.EINTR) {
			continue
		}
		return n, err
	}
}
