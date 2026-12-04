//go:build !darwin && !windows

package text

import "github.com/masterkeysrd/kite/internal/xdg"

func systemFontPaths() ([]string, []string) {
	return xdg.SystemFontPaths()
}
