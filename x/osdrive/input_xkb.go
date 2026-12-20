package osdrive

import (
	"strconv"
	"strings"
)

// xkbGroupCount is the number of layout groups an XKB keyboard can hold.
const xkbGroupCount = 4

// xkbIDPrefix starts the stable ID of an XKB layout group, such as "xkb:1".
const xkbIDPrefix = "xkb:"

// Pure XKB layout-group helpers. They carry no Xlib imports so every platform
// exercises them in tests.

// xkbSource describes one layout group by its stable index and display name.
func xkbSource(group int, name string) InputSource {
	return InputSource{
		ID:   xkbIDPrefix + strconv.Itoa(group),
		Kind: xkbKind(name),
	}
}

// xkbKind classifies a group name such as "English (US)" or "Japanese". Group
// names come from the XKB symbols description, so short layout codes are also
// recognized.
func xkbKind(name string) Kind {
	lower := strings.ToLower(strings.TrimSpace(name))
	switch {
	case lower == "":
		return Current
	case hasWord(lower, "japanese", "jp", "japan"):
		return Japanese
	case hasWord(lower, "korean", "kr", "korea"):
		return Korean
	case hasWord(lower, "chinese", "cn", "china", "pinyin"):
		return Pinyin
	case lower == "us" || strings.HasPrefix(lower, "english (us"):
		return Default
	}

	return Current
}

// hasWord reports whether the name starts with one of the words as a whole
// word, so "us" never matches "russian".
func hasWord(name string, words ...string) bool {
	for _, word := range words {
		rest, ok := strings.CutPrefix(name, word)
		if ok && (rest == "" || !isLetter(rest[0])) {
			return true
		}
	}

	return false
}

func isLetter(b byte) bool { return b >= 'a' && b <= 'z' }

// xkbRuntime exposes the non-empty layout groups as a layoutRuntime so group
// selection and restoration share the platform-neutral matching rules.
func xkbRuntime(
	names [xkbGroupCount]string,
	current func() (uintptr, error),
	activate func(uintptr) error,
) layoutRuntime {
	return layoutRuntime{
		list: func() []uintptr {
			var groups []uintptr
			for i, name := range names {
				if name != "" {
					groups = append(groups, uintptr(i))
				}
			}

			return groups
		},
		current:  current,
		activate: activate,
		describe: func(group uintptr) InputSource {
			return xkbSource(int(group), names[group%xkbGroupCount])
		},
	}
}
