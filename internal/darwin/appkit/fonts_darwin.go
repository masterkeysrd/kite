package appkit

import (
	"os"
	"slices"
	"sync"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
)

var copyFontAttribute func(objc.ID, objc.ID) objc.ID
var fontAtSize func(objc.ID, objc.SEL, float64) objc.ID
var fontAtSizeWeight func(objc.ID, objc.SEL, float64, float64) objc.ID

var fontURLAttribute = sync.OnceValue(func() objc.ID {
	handle, err := purego.Dlopen("/System/Library/Frameworks/CoreText.framework/CoreText", purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return 0
	}
	var symbol func(uintptr, string) *objc.ID
	purego.RegisterLibFunc(&symbol, purego.RTLD_DEFAULT, "dlsym")
	attribute := symbol(handle, "kCTFontURLAttribute")
	if attribute == nil {
		return 0
	}
	purego.RegisterLibFunc(&copyFontAttribute, handle, "CTFontCopyAttribute")
	foundation.RegisterMsgSend(&fontAtSize)
	foundation.RegisterMsgSend(&fontAtSizeWeight)
	return *attribute
})

func SystemFontPaths() (sansPaths, monoPaths []string) {
	if EnsureInitialized() != nil {
		return nil, nil
	}
	defer foundation.LockThreadWithPool()()
	attribute := fontURLAttribute()
	if attribute == 0 {
		return nil, nil
	}
	appendPath := func(paths []string, face objc.ID) []string {
		if face == 0 {
			return paths
		}
		url := copyFontAttribute(face, attribute)
		if url == 0 {
			return paths
		}
		defer foundation.Release(url)
		path := foundation.URLFromID(url).Path()
		if path != "" && !slices.Contains(paths, path) {
			paths = append(paths, path)
		}
		return paths
	}
	fonts := class("NSFont")
	regular := fontAtSize(fonts, objc.RegisterName("systemFontOfSize:"), 0)
	sansPaths = appendPath(sansPaths, regular)
	sansPaths = appendPath(sansPaths, fontAtSize(fonts, objc.RegisterName("boldSystemFontOfSize:"), 0))
	responds := func(selector objc.SEL) bool {
		return foundation.Send1(fonts, objc.RegisterName("respondsToSelector:"), uintptr(selector)) != 0
	}
	italic := objc.RegisterName("italicSystemFontOfSize:")
	if responds(italic) {
		sansPaths = appendPath(sansPaths, fontAtSize(fonts, italic, 0))
	} else if regular != 0 {
		manager := foundation.Send0(class("NSFontManager"), objc.RegisterName("sharedFontManager"))
		sansPaths = appendPath(sansPaths, foundation.Send2(manager, objc.RegisterName("convertFont:toHaveTrait:"), uintptr(regular), 1))
	}
	monoPaths = appendPath(monoPaths, fontAtSize(fonts, objc.RegisterName("userFixedPitchFontOfSize:"), 0))
	monospaced := objc.RegisterName("monospacedSystemFontOfSize:weight:")
	if responds(monospaced) {
		monoPaths = appendPath(monoPaths, fontAtSizeWeight(fonts, monospaced, 0, 0))
	}
	return sansPaths, monoPaths
}

var fallbackFontCandidates = []string{
	"/System/Library/Fonts/Apple Color Emoji.ttc",
	"/System/Library/Fonts/PingFang.ttc",
	"/System/Library/Fonts/Hiragino Sans GB.ttc",
	"/System/Library/Fonts/AppleSDGothicNeo.ttc",
	"/System/Library/Fonts/SFArabic.ttf",
	"/System/Library/Fonts/GeezaPro.ttc",
	"/System/Library/Fonts/SFHebrew.ttf",
	"/System/Library/Fonts/Supplemental/Arial Hebrew.ttc",
	"/System/Library/Fonts/Supplemental/Arial Unicode.ttf",
	"/System/Library/Fonts/Apple Symbols.ttf",
}

const lastResortFontPath = "/System/Library/Fonts/LastResort.otf"

func existingFontPaths(candidates []string) []string {
	var paths []string
	for _, path := range candidates {
		if path == "" || slices.Contains(paths, path) {
			continue
		}
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			paths = append(paths, path)
		}
	}
	return paths
}

// FallbackFontPaths returns existing macOS fallback font paths in priority order
// without parsing font files.
func FallbackFontPaths() []string {
	paths := existingFontPaths(fallbackFontCandidates)
	if len(paths) == 0 {
		paths = existingFontPaths([]string{lastResortFontPath})
	}
	return paths
}
