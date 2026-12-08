//go:build !darwin && !windows && !linux

package tray

import coretray "github.com/masterkeysrd/kite/core/tray"

func newNative() (coretray.Tray, error) {
	return nil, ErrUnsupportedPlatform
}
