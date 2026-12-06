//go:build !darwin && !windows && !linux

package text

import "github.com/masterkeysrd/kite/gfx/style"

func openNativeFace(fontOrigin, style.FontWeight, bool, bool) nativeFace {
	return nil
}
