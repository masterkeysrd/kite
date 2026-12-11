//go:build unix

package frames

import (
	"os"
	"os/signal"
	"syscall"
)

func (r *Recorder) serveHeap() (stop func(), ok bool) {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGUSR1)
	done := make(chan struct{})
	go func() {
		for {
			select {
			case <-signals:
				r.reportHeap()
			case <-done:
				return
			}
		}
	}()
	return func() {
		signal.Stop(signals)
		close(done)
	}, true
}
