package win32

import (
	"runtime"
	"testing"

	"github.com/masterkeysrd/kite/internal/gfx/platform/platformtest"
	"golang.org/x/sys/windows"
)

func TestCommandDispatchAndPresent(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	a := new(App)
	id := windows.GetCurrentThreadId()
	owner := func() bool { return id == windows.GetCurrentThreadId() }
	poll := func() { a.handleMessage(0, wmKiteWake, 0, 0) }
	platformtest.Dispatch(t, &a.commands, owner, poll)
	platformtest.Immediate(t, &a.commands, new(Window), poll)
}
