//go:build darwin

package tray

import (
	coretray "github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/internal/darwin/appkit"
)

func newNative() (coretray.Tray, error) {
	if err := appkit.EnsureInitialized(); err != nil {
		return nil, err
	}
	item, err := appkit.NewStatusItem()
	if err != nil {
		return nil, err
	}
	return item, nil
}
