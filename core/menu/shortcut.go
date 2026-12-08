package menu

import (
	"runtime"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/masterkeysrd/kite/core/key"
)

// ShortcutSpec describes a parsed, OS-resolved keyboard shortcut.
type ShortcutSpec struct {
	Key           key.Key
	Mod           key.Mod
	KeyEquivalent string
}

const lockModMask = key.ModCapsLock | key.ModNumLock | key.ModScrollLock

var namedKeys = map[string]rune{
	"enter":     key.KeyEnter,
	"return":    key.KeyEnter,
	"esc":       key.KeyEscape,
	"escape":    key.KeyEscape,
	"tab":       key.KeyTab,
	"space":     key.KeySpace,
	"backspace": key.KeyBackspace,
	"delete":    key.KeyDelete,
	"del":       key.KeyDelete,
	"insert":    key.KeyInsert,
	"ins":       key.KeyInsert,
	"up":        key.KeyUp,
	"down":      key.KeyDown,
	"left":      key.KeyLeft,
	"right":     key.KeyRight,
	"home":      key.KeyHome,
	"end":       key.KeyEnd,
	"pageup":    key.KeyPgUp,
	"pgup":      key.KeyPgUp,
	"pagedown":  key.KeyPgDown,
	"pgdown":    key.KeyPgDown,
	"plus":      '+',
	"minus":     '-',
	"comma":     ',',
	"period":    '.',
	"slash":     '/',
	"backslash": '\\',
	"equal":     '=',
	"equals":    '=',
}

var functionKeys = []rune{
	key.KeyF1, key.KeyF2, key.KeyF3, key.KeyF4,
	key.KeyF5, key.KeyF6, key.KeyF7, key.KeyF8,
	key.KeyF9, key.KeyF10, key.KeyF11, key.KeyF12,
	key.KeyF13, key.KeyF14, key.KeyF15, key.KeyF16,
	key.KeyF17, key.KeyF18, key.KeyF19, key.KeyF20,
	key.KeyF21, key.KeyF22, key.KeyF23, key.KeyF24,
}

const asciiPrintable = " !\"#$%&'()*+,-./0123456789:;<=>?@ABCDEFGHIJKLMNOPQRSTUVWXYZ[\\]^_`abcdefghijklmnopqrstuvwxyz{|}~"

func lowerASCII(b byte) byte {
	if b >= 'A' && b <= 'Z' {
		return b + ('a' - 'A')
	}
	return b
}

func equalFoldASCII(s, lower string) bool {
	if len(s) != len(lower) {
		return false
	}
	for i := range len(s) {
		if lowerASCII(s[i]) != lower[i] {
			return false
		}
	}
	return true
}

func resolveTargetOS(targetOS string) string {
	if targetOS == "" {
		return runtime.GOOS
	}
	if equalFoldASCII(targetOS, "darwin") {
		return "darwin"
	}
	return targetOS
}

// ParseShortcut parses a portable shortcut string (such as "primary+s" or
// "primary+shift+z") for targetOS. If targetOS is empty, runtime.GOOS is used.
// "primary" resolves to [key.ModSuper] on "darwin" and [key.ModCtrl] elsewhere.
func ParseShortcut(s string, targetOS string) (ShortcutSpec, bool) {
	code, mod, ok := parseShortcutCore(s, targetOS)
	if !ok {
		return ShortcutSpec{}, false
	}
	return ShortcutSpec{
		Key:           key.Key{Code: code, Mod: mod},
		Mod:           mod,
		KeyEquivalent: keyEquivalentForRune(code),
	}, true
}

func parseShortcutCore(s string, targetOS string) (rune, key.Mod, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, 0, false
	}

	isDarwin := resolveTargetOS(targetOS) == "darwin"

	// Handle trailing literal "+" ("+" or "mod++").
	trailingPlus := false
	rem := s
	if rem == "+" {
		rem = "plus"
	} else if strings.HasSuffix(rem, "++") {
		rem = rem[:len(rem)-2]
		if rem == "" {
			return 0, 0, false
		}
		trailingPlus = true
	}

	var mod key.Mod
	var code rune
	var hasKey bool

	for {
		idx := strings.IndexByte(rem, '+')
		var raw string
		var isLast bool
		if idx < 0 {
			raw = rem
			isLast = !trailingPlus
		} else {
			raw = rem[:idx]
			rem = rem[idx+1:]
		}

		part := strings.TrimSpace(raw)
		if part == "" {
			return 0, 0, false
		}

		if !isLast {
			m, isMod := parseModifier(part, isDarwin)
			if !isMod {
				return 0, 0, false
			}
			mod |= m
			if idx < 0 {
				// Process the deferred trailing literal "+".
				code = '+'
				hasKey = true
				break
			}
			continue
		}

		if _, isMod := parseModifier(part, isDarwin); isMod {
			return 0, 0, false
		}

		r, parsed := parseKeyToken(part)
		if !parsed {
			return 0, 0, false
		}
		code = r
		hasKey = true
		break
	}

	if !hasKey {
		return 0, 0, false
	}
	return code, mod, true
}

func parseModifier(part string, isDarwin bool) (key.Mod, bool) {
	switch len(part) {
	case 3:
		switch {
		case equalFoldASCII(part, "cmd"):
			return key.ModSuper, true
		case equalFoldASCII(part, "alt"), equalFoldASCII(part, "opt"):
			return key.ModAlt, true
		}
	case 4:
		switch {
		case equalFoldASCII(part, "ctrl"):
			return key.ModCtrl, true
		case equalFoldASCII(part, "meta"):
			return key.ModSuper, true
		}
	case 5:
		switch {
		case equalFoldASCII(part, "super"):
			return key.ModSuper, true
		case equalFoldASCII(part, "shift"):
			return key.ModShift, true
		}
	case 6:
		if equalFoldASCII(part, "option") {
			return key.ModAlt, true
		}
	case 7:
		switch {
		case equalFoldASCII(part, "primary"):
			if isDarwin {
				return key.ModSuper, true
			}
			return key.ModCtrl, true
		case equalFoldASCII(part, "command"):
			return key.ModSuper, true
		case equalFoldASCII(part, "control"):
			return key.ModCtrl, true
		}
	}
	return 0, false
}

func parseKeyToken(raw string) (rune, bool) {
	if len(raw) == 1 {
		b := raw[0]
		if b < utf8.RuneSelf {
			return rune(lowerASCII(b)), true
		}
	}
	if len(raw) >= 2 && len(raw) <= 3 && lowerASCII(raw[0]) == 'f' {
		if n, ok := parseSmallUint(raw[1:]); ok && n >= 1 && n <= len(functionKeys) {
			return functionKeys[n-1], true
		}
	}
	if r, ok := lookupNamedKey(raw); ok {
		return r, true
	}
	if utf8.RuneCountInString(raw) == 1 {
		r, _ := utf8.DecodeRuneInString(raw)
		if unicode.IsLetter(r) {
			return unicode.ToLower(r), true
		}
		return r, true
	}
	return 0, false
}

func parseSmallUint(s string) (int, bool) {
	if len(s) == 0 {
		return 0, false
	}
	n := 0
	for i := range len(s) {
		b := s[i]
		if b < '0' || b > '9' {
			return 0, false
		}
		n = n*10 + int(b-'0')
	}
	return n, true
}

func lookupNamedKey(raw string) (rune, bool) {
	if len(raw) < 2 || len(raw) > 9 {
		return 0, false
	}
	// Stack-allocated lowercase buffer avoids heap allocation for named keys.
	var buf [9]byte
	for i := range len(raw) {
		b := raw[i]
		if b >= utf8.RuneSelf {
			return 0, false
		}
		buf[i] = lowerASCII(b)
	}
	r, ok := namedKeys[string(buf[:len(raw)])]
	return r, ok
}

func keyEquivalentForRune(r rune) string {
	switch r {
	case key.KeyEnter:
		return "\r"
	case key.KeyTab:
		return "\t"
	case key.KeyBackspace:
		return "\x7f"
	case key.KeyEscape:
		return "\x1b"
	case key.KeyDelete:
		return "\uf728"
	case key.KeyUp:
		return "\uf700"
	case key.KeyDown:
		return "\uf701"
	case key.KeyLeft:
		return "\uf702"
	case key.KeyRight:
		return "\uf703"
	case key.KeyHome:
		return "\uf729"
	case key.KeyEnd:
		return "\uf72b"
	case key.KeyPgUp:
		return "\uf72c"
	case key.KeyPgDown:
		return "\uf72d"
	}
	for i, fk := range functionKeys {
		if r == fk {
			return string(rune(0xf704 + i))
		}
	}
	if r >= ' ' && r <= '~' {
		idx := int(r - ' ')
		return asciiPrintable[idx : idx+1]
	}
	return string(r)
}

// FormatShortcut renders a portable shortcut string for display on targetOS
// (for example, "⌘S" or "⇧⌘Z" on "darwin", and "Ctrl+S" or "Ctrl+Shift+Z"
// elsewhere). If targetOS is empty, runtime.GOOS is used. Returns "" if s is
// empty or invalid.
func FormatShortcut(s string, targetOS string) string {
	osName := resolveTargetOS(targetOS)
	spec, ok := ParseShortcut(s, osName)
	if !ok {
		return ""
	}

	if osName == "darwin" {
		var b strings.Builder
		if spec.Mod&key.ModCtrl != 0 {
			b.WriteString("⌃")
		}
		if spec.Mod&key.ModAlt != 0 {
			b.WriteString("⌥")
		}
		if spec.Mod&key.ModShift != 0 {
			b.WriteString("⇧")
		}
		if spec.Mod&(key.ModSuper|key.ModMeta) != 0 {
			b.WriteString("⌘")
		}
		b.WriteString(formatKeyDisplay(spec.Key.Code, true))
		return b.String()
	}

	var parts []string
	if spec.Mod&key.ModCtrl != 0 {
		parts = append(parts, "Ctrl")
	}
	if spec.Mod&key.ModAlt != 0 {
		parts = append(parts, "Alt")
	}
	if spec.Mod&key.ModShift != 0 {
		parts = append(parts, "Shift")
	}
	if spec.Mod&(key.ModSuper|key.ModMeta) != 0 {
		if osName == "windows" {
			parts = append(parts, "Win")
		} else {
			parts = append(parts, "Super")
		}
	}
	parts = append(parts, formatKeyDisplay(spec.Key.Code, false))
	return strings.Join(parts, "+")
}

func formatKeyDisplay(r rune, darwin bool) string {
	switch r {
	case key.KeyEnter:
		if darwin {
			return "↩"
		}
		return "Enter"
	case key.KeyEscape:
		if darwin {
			return "⎋"
		}
		return "Esc"
	case key.KeyTab:
		if darwin {
			return "⇥"
		}
		return "Tab"
	case key.KeySpace:
		return "Space"
	case key.KeyBackspace:
		if darwin {
			return "⌫"
		}
		return "Backspace"
	case key.KeyDelete:
		if darwin {
			return "⌦"
		}
		return "Delete"
	case key.KeyInsert:
		return "Insert"
	case key.KeyUp:
		if darwin {
			return "↑"
		}
		return "Up"
	case key.KeyDown:
		if darwin {
			return "↓"
		}
		return "Down"
	case key.KeyLeft:
		if darwin {
			return "←"
		}
		return "Left"
	case key.KeyRight:
		if darwin {
			return "→"
		}
		return "Right"
	case key.KeyHome:
		if darwin {
			return "↖"
		}
		return "Home"
	case key.KeyEnd:
		if darwin {
			return "↘"
		}
		return "End"
	case key.KeyPgUp:
		if darwin {
			return "⇞"
		}
		return "PageUp"
	case key.KeyPgDown:
		if darwin {
			return "⇟"
		}
		return "PageDown"
	}

	for i, fk := range functionKeys {
		if r == fk {
			return "F" + strconv.Itoa(i+1)
		}
	}

	if unicode.IsLetter(r) {
		return string(unicode.ToUpper(r))
	}
	return string(r)
}

// Matches reports whether key event k matches this parsed shortcut.
func (spec ShortcutSpec) Matches(k key.Key) bool {
	return matchShortcutCode(spec.Key.Code, spec.Mod, k)
}

// MatchShortcut reports whether key event k matches shortcut string s on
// targetOS (defaulting to runtime.GOOS when targetOS is empty).
func MatchShortcut(s string, k key.Key, targetOS string) bool {
	code, mod, ok := parseShortcutCore(s, targetOS)
	if !ok {
		return false
	}
	return matchShortcutCode(code, mod, k)
}

func matchShortcutCode(code rune, mod key.Mod, k key.Key) bool {
	kMod := k.Mod &^ lockModMask
	kCode := effectiveKeyCode(k)

	if kMod == mod {
		if kCode == code {
			return true
		}
		if kMod != 0 && unicode.IsLetter(kCode) && unicode.ToLower(kCode) == code {
			return true
		}
		return false
	}

	// Legacy terminal input may deliver shifted uppercase runes without ModShift.
	if mod == key.ModShift && kMod == 0 && unicode.IsUpper(kCode) && unicode.ToLower(kCode) == code {
		return true
	}

	return false
}

func effectiveKeyCode(k key.Key) rune {
	if k.BaseCode != 0 && (k.Code > unicode.MaxASCII || !unicode.IsPrint(k.Code)) {
		return k.BaseCode
	}
	return k.Code
}
