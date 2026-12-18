//go:build linux && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

package x11

import (
	"unicode/utf8"
	"unsafe"

	"github.com/masterkeysrd/kite/gfx/backend"
)

type ximText struct {
	length   uint16
	feedback *uint64
	wide     int32
	data     unsafe.Pointer
}

type ximDraw struct {
	caret, first, length int32
	text                 *ximText
}

type ximCaret struct {
	position, direction, _ int32
}

func preeditStart(_ uintptr, w *Window, _ uintptr) uintptr {
	if w.ime.done {
		w.endPreedit("")
	}
	if !w.ime.composing {
		w.ime.composing = true
		w.emit(&backend.RawCompositionEvent{Phase: backend.CompositionStart})
	}

	return ^uintptr(0)
}

func preeditDone(_ uintptr, w *Window, _ uintptr) {
	// XFilterEvent may queue a synthetic KeyPress carrying the commit after Done.
	w.ime.done = w.ime.composing
}

func (w *Window) endPreedit(commit string) {
	if !w.ime.composing {
		return
	}
	w.ime.preedit = preedit{}
	w.ime.composing, w.ime.done = false, false
	w.emit(&backend.RawCompositionEvent{Phase: backend.CompositionEnd, Commit: commit})
}

func drawPreedit(ic uintptr, w *Window, draw *ximDraw) {
	if draw == nil {
		return
	}
	preeditStart(ic, w, 0)
	d := preeditDraw{first: int(draw.first), length: int(draw.length), caret: int(draw.caret)}
	if t := draw.text; t != nil {
		if t.feedback != nil {
			d.feedback = unsafe.Slice(t.feedback, t.length)
		}
		d.text = t.runes()
	}
	w.ime.preedit = w.ime.preedit.draw(d)
	w.emit(w.ime.preedit.update())
}

func (t *ximText) runes() []rune {
	if t.data == nil {
		return nil
	}
	if t.wide != 0 {
		return []rune(string(unsafe.Slice((*rune)(t.data), t.length)))
	}
	// XIMText.length counts characters, not bytes, even in the multibyte union member.
	out := make([]rune, 0, t.length)
	offset := 0
	for range t.length {
		p := (*byte)(unsafe.Add(t.data, offset))
		if *p == 0 {
			break
		}
		n := 1
		for !utf8.FullRune(unsafe.Slice(p, n)) {
			n++
		}
		r, size := utf8.DecodeRune(unsafe.Slice(p, n))
		out = append(out, r)
		offset += size
	}

	return out
}

func movePreeditCaret(_ uintptr, w *Window, caret *ximCaret) {
	if caret == nil || !w.ime.composing {
		return
	}
	const (
		forwardChar      = 0
		backwardChar     = 1
		lineStart        = 8
		lineEnd          = 9
		absolutePosition = 10
	)
	p := &w.ime.preedit
	switch caret.direction {
	case forwardChar:
		p.caret++
	case backwardChar:
		p.caret--
	case lineStart:
		p.caret = 0
	case lineEnd:
		p.caret = len(p.text)
	case absolutePosition:
		p.caret = int(caret.position)
	}
	p.caret = min(max(p.caret, 0), len(p.text))
	caret.position = int32(p.caret)
	w.emit(p.update())
}
