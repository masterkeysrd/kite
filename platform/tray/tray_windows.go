//go:build windows

package tray

import (
	coretray "github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/internal/win32"
)

func newNative() (coretray.Tray, error) {
	t, err := win32.NewTray()
	if err != nil {
		return nil, err
	}
	return t, nil
}
