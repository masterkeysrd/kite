package key

import (
	"strconv"
	"unicode"
	"unicode/utf8"
)

// KeyLocation identifies a key's physical section under UI Events.
type KeyLocation uint8

const (
	// LocationStandard identifies keys outside the other sections.
	LocationStandard KeyLocation = iota
	// LocationLeft identifies left-hand modifier keys.
	LocationLeft
	// LocationRight identifies right-hand modifier keys.
	LocationRight
	// LocationNumpad identifies keys on the numeric keypad.
	LocationNumpad
)

// Location returns the physical section indicated by the key code.
func (k Key) Location() KeyLocation {
	switch {
	case k.Code >= KeyLeftShift && k.Code <= KeyLeftMeta:
		return LocationLeft
	case k.Code >= KeyRightShift && k.Code <= KeyRightMeta:
		return LocationRight
	case k.Code >= KeyKpEnter && k.Code <= KeyKpBegin:
		return LocationNumpad
	default:
		return LocationStandard
	}
}

// KeyValue returns the UI Events key value, preferring text produced by
// the keyboard layout over the unmodified printable rune.
func (k Key) KeyValue() string {
	if name := logicalNames[k.Code]; name != "" {
		return name
	}
	if name := namedKey(k.Code); name != "" {
		return name
	}
	if k.Text != "" {
		return k.Text
	}
	if k.Code >= KeyKp0 && k.Code <= KeyKp9 {
		return string('0' + k.Code - KeyKp0)
	}
	if !unicode.IsPrint(k.Code) {
		return "Unidentified"
	}
	if (k.Mod&ModShift != 0) != (k.Mod&ModCapsLock != 0) {
		return string(unicode.ToUpper(k.Code))
	}

	return string(k.Code)
}

// CodeValue approximates the UI Events physical code using the PC-101
// base key when available, otherwise assuming a US keyboard layout.
func (k Key) CodeValue() string {
	code := k.BaseCode
	if code == 0 {
		code = k.Code
	}
	if code == 0 && utf8.RuneCountInString(k.Text) == 1 {
		code, _ = utf8.DecodeRuneInString(k.Text)
	}
	if name := physicalNames[code]; name != "" {
		return name
	}
	if name := namedKey(code); name != "" {
		return name
	}

	switch {
	case code >= 'A' && code <= 'Z', code >= 'a' && code <= 'z':
		return "Key" + string(unicode.ToUpper(code))
	case code >= '0' && code <= '9':
		return "Digit" + string(code)
	case code >= KeyKp0 && code <= KeyKp9:
		return "Numpad" + string('0'+code-KeyKp0)
	}

	return "Unidentified"
}

func namedKey(code rune) string {
	if code >= KeyF1 && code <= KeyF63 {
		return "F" + strconv.Itoa(int(code-KeyF1+1))
	}

	return commonNames[code]
}

var commonNames = map[rune]string{
	KeyEnter: "Enter", KeyTab: "Tab", KeyBackspace: "Backspace", KeyEscape: "Escape",
	KeyUp: "ArrowUp", KeyDown: "ArrowDown", KeyLeft: "ArrowLeft", KeyRight: "ArrowRight",
	KeyInsert: "Insert", KeyDelete: "Delete", KeyHome: "Home", KeyEnd: "End",
	KeyPgUp: "PageUp", KeyPgDown: "PageDown", KeyMenu: "ContextMenu",
	KeyCapsLock: "CapsLock", KeyNumLock: "NumLock", KeyScrollLock: "ScrollLock",
	KeyPrintScreen: "PrintScreen", KeyPause: "Pause", KeyFind: "Find", KeySelect: "Select",
	KeyMediaPlayPause: "MediaPlayPause", KeyMediaStop: "MediaStop",
	KeyMediaNext: "MediaTrackNext", KeyMediaPrev: "MediaTrackPrevious",
	KeyLowerVol: "AudioVolumeDown", KeyRaiseVol: "AudioVolumeUp", KeyMute: "AudioVolumeMute",
}

var logicalNames = map[rune]string{
	KeyLeftCtrl: "Control", KeyRightCtrl: "Control", KeyLeftShift: "Shift", KeyRightShift: "Shift",
	KeyLeftAlt: "Alt", KeyRightAlt: "Alt", KeyLeftMeta: "Meta", KeyRightMeta: "Meta",
	KeyLeftSuper: "Meta", KeyRightSuper: "Meta", KeyIsoLevel3Shift: "AltGraph",
	KeyKpEnter: "Enter", KeyKpEqual: "=", KeyKpMultiply: "*", KeyKpPlus: "+",
	KeyKpMinus: "-", KeyKpDecimal: ".", KeyKpDivide: "/", KeyKpComma: ",",
	KeyKpUp: "ArrowUp", KeyKpDown: "ArrowDown", KeyKpLeft: "ArrowLeft", KeyKpRight: "ArrowRight",
	KeyKpInsert: "Insert", KeyKpDelete: "Delete", KeyKpHome: "Home", KeyKpEnd: "End",
	KeyKpPgUp: "PageUp", KeyKpPgDown: "PageDown",
}

var physicalNames = map[rune]string{
	KeySpace: "Space", KeyLeftCtrl: "ControlLeft", KeyRightCtrl: "ControlRight",
	KeyLeftShift: "ShiftLeft", KeyRightShift: "ShiftRight",
	KeyLeftAlt: "AltLeft", KeyRightAlt: "AltRight",
	KeyLeftMeta: "MetaLeft", KeyRightMeta: "MetaRight",
	KeyLeftSuper: "MetaLeft", KeyRightSuper: "MetaRight",
	KeyKpEnter: "NumpadEnter", KeyKpEqual: "NumpadEqual", KeyKpMultiply: "NumpadMultiply",
	KeyKpPlus: "NumpadAdd", KeyKpMinus: "NumpadSubtract", KeyKpDecimal: "NumpadDecimal",
	KeyKpDivide: "NumpadDivide", KeyKpComma: "NumpadComma",
	KeyKpUp: "Numpad8", KeyKpDown: "Numpad2", KeyKpLeft: "Numpad4", KeyKpRight: "Numpad6",
	KeyKpInsert: "Numpad0", KeyKpDelete: "NumpadDecimal", KeyKpHome: "Numpad7",
	KeyKpEnd: "Numpad1", KeyKpPgUp: "Numpad9", KeyKpPgDown: "Numpad3",
	'!': "Digit1", '@': "Digit2", '#': "Digit3", '$': "Digit4", '%': "Digit5",
	'^': "Digit6", '&': "Digit7", '*': "Digit8", '(': "Digit9", ')': "Digit0",
	'-': "Minus", '_': "Minus", '=': "Equal", '+': "Equal", '`': "Backquote", '~': "Backquote",
	'[': "BracketLeft", '{': "BracketLeft", ']': "BracketRight", '}': "BracketRight",
	'\\': "Backslash", '|': "Backslash", ';': "Semicolon", ':': "Semicolon",
	'\'': "Quote", '"': "Quote", ',': "Comma", '<': "Comma", '.': "Period", '>': "Period",
	'/': "Slash", '?': "Slash",
}
