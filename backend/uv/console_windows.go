package uv

import (
	"os"
	"runtime"
	"sync"
	"time"

	"github.com/muesli/cancelreader"
	"golang.org/x/sys/windows"
)

var cancelSynchronousIO = windows.NewLazySystemDLL("kernel32.dll").NewProc("CancelSynchronousIo")

type sessionReader struct {
	file    *os.File
	mu      sync.Mutex
	thread  windows.Handle
	stopped bool
}

var _ cancelreader.CancelReader = (*sessionReader)(nil)

func (c *customConsole) prepareInput(f *os.File) error {
	c.fileReader = &sessionReader{file: f}
	return nil
}

func (r *sessionReader) Read(p []byte) (int, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	r.mu.Lock()
	if r.stopped {
		r.mu.Unlock()
		return 0, cancelreader.ErrCanceled
	}
	process := windows.CurrentProcess()
	err := windows.DuplicateHandle(process, windows.CurrentThread(), process, &r.thread, 0, false, windows.DUPLICATE_SAME_ACCESS)
	r.mu.Unlock()
	if err != nil {
		return 0, err
	}
	defer func() { r.mu.Lock(); _ = windows.CloseHandle(r.thread); r.thread = 0; r.mu.Unlock() }()
	return r.file.Read(p)
}

func (r *sessionReader) Cancel() bool {
	r.mu.Lock()
	r.stopped = true
	for r.thread != 0 {
		cancelSynchronousIO.Call(uintptr(r.thread))
		r.mu.Unlock()
		time.Sleep(time.Millisecond)
		r.mu.Lock()
	}
	r.mu.Unlock()
	return true
}

func (r *sessionReader) Close() error { r.Cancel(); return nil }
