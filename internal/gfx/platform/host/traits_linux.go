//go:build linux

package host

import (
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/xdg"
)

// DefaultTraits returns the platform behavioural conventions for the running
// Linux desktop session.
func DefaultTraits() platform.Traits {
	return traitsForLinuxDesktop(xdg.CurrentDesktop())
}
