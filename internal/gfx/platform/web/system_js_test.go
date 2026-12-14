package web

import (
	"testing"
	"time"

	"github.com/masterkeysrd/kite/internal/gfx/platform/platformtest"
)

func TestCommandDispatchAndPresent(t *testing.T) {
	s := System{App: newTestApp(t)}
	defer s.Close()
	platformtest.Immediate(t, &s.commands, new(Window), func() { s.PollEvents(time.Time{}, nil) })
}
