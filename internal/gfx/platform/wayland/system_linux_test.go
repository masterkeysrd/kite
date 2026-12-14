//go:build linux && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

package wayland

import (
	"runtime"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/internal/gfx/platform/platformtest"
	"golang.org/x/sys/unix"
)

func TestCommandDispatchAndPresent(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	s := System{App: new(App)}
	s.quit.Store(true)
	id := unix.Gettid()
	owner := func() bool { return id == unix.Gettid() }
	poll := func() { s.PollEvents(time.Time{}, nil) }
	platformtest.Dispatch(t, &s.commands, owner, poll)
	platformtest.Immediate(t, &s.commands, new(Window), poll)
}
