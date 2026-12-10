//go:build darwin

package cocoa

import (
	"os"
	"runtime"
	"testing"
)

var mainTestQueue = make(chan func())

func TestMain(m *testing.M) {
	runtime.LockOSThread()
	done := make(chan int, 1)
	go func() {
		done <- m.Run()
	}()
	for {
		select {
		case fn := <-mainTestQueue:
			fn()
		case code := <-done:
			os.Exit(code)
		}
	}
}

func onMainThread(t *testing.T, fn func()) {
	t.Helper()
	done := make(chan struct{})
	mainTestQueue <- func() {
		defer close(done)
		fn()
	}
	<-done
}
