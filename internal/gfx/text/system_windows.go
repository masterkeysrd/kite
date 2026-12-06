package text

import "github.com/masterkeysrd/kite/internal/win32"

func systemFontPaths() ([]string, []string) {
	return win32.SystemFontPaths()
}

func systemFallbackFontPaths() []string {
	return win32.FallbackFontPaths()
}
