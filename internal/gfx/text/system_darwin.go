package text

import "github.com/masterkeysrd/kite/internal/darwin/appkit"

func systemFontPaths() ([]string, []string) {
	return appkit.SystemFontPaths()
}

func systemFallbackFontPaths() []string {
	return appkit.FallbackFontPaths()
}
