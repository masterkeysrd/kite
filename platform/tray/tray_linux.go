//go:build linux

package tray

import (
	coretray "github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/internal/linux/sni"
)

func newNative() (coretray.Tray, error) {
	item, err := sni.New()
	if err != nil {
		return nil, err
	}
	return item, nil
}
