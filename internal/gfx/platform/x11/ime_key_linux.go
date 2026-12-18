//go:build linux && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

package x11

import (
	"unicode"
	"unicode/utf8"
	"unsafe"

	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/gfx/backend"
)

const (
	xBufferOverflow = -1
	xLookupChars    = 2
	xLookupBoth     = 4
)

func (w *Window) filterInput(ev *xEvent) bool {
	if w.ime.ic == 0 {
		return false
	}
	// XFilterEvent may rewrite the event and invoke preedit callbacks.
	original := *ev
	composing := w.ime.composing
	if xim.filterEvent(ev, 0) == 0 {
		return false
	}
	if (composing || w.ime.composing) &&
		(original.typ() == evKeyPress || original.typ() == evKeyRelease) {
		ke := (*xKeyEvent)(unsafe.Pointer(&original))
		if ke.Keycode != 0 {
			k := w.translateKeyEvent(ke)
			k.Text = ""
			w.emit(&backend.RawKeyEvent{Key: k, Up: ke.Type == evKeyRelease, IsComposing: true})
		}
	}

	return true
}

func (w *Window) handleKey(ke *xKeyEvent) {
	raw := &backend.RawKeyEvent{Up: ke.Type == evKeyRelease}
	if ke.Keycode != 0 {
		raw.Key = w.translateKeyEvent(ke)
	}
	if w.ime.ic != 0 && !raw.Up {
		text, status := w.lookupText(ke)
		raw.Text = ""
		if w.ime.composing && text != "" {
			if ke.Keycode != 0 {
				raw.IsComposing = true
				w.emit(raw)
			}
			w.endPreedit(text)

			return
		}
		if status == xLookupChars && text != "" {
			raw.Key = key.Key{Code: key.KeyExtended, Text: text}
		} else if status == xLookupBoth && raw.Mod&(key.ModCtrl|key.ModSuper|key.ModAlt) == 0 {
			raw.Text = text
		}
	}
	raw.IsComposing = w.ime.composing
	if ke.Keycode != 0 || raw.Text != "" {
		w.emit(raw)
	}
}

func (w *Window) lookupText(ke *xKeyEvent) (string, int32) {
	buf := make([]byte, 64)
	var status int32
	var sym uint64
	n := xim.lookup(w.ime.ic, ke, &buf[0], int32(len(buf)), &sym, &status)
	if status == xBufferOverflow && int(n) > len(buf) && w.ime.ic != 0 {
		buf = make([]byte, n)
		n = xim.lookup(w.ime.ic, ke, &buf[0], n, &sym, &status)
	}
	if (status != xLookupChars && status != xLookupBoth) || n <= 0 || int(n) > len(buf) {
		return "", status
	}
	// XLookupBoth includes control bytes for editing keys such as Return.
	r, _ := utf8.DecodeRune(buf[:n])
	if unicode.IsControl(r) || !utf8.Valid(buf[:n]) {
		return "", status
	}

	return string(buf[:n]), status
}
