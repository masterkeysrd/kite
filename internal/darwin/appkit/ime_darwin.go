//go:build darwin

package appkit

import (
	"math"
	"structs"

	"github.com/ebitengine/purego/objc"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
)

// NotFound matches 64-bit Foundation's NSNotFound (NSIntegerMax).
const NotFound uint64 = math.MaxInt64

// Range mirrors Foundation's NSRange on 64-bit Darwin.
type Range struct {
	_        structs.HostLayout
	Location uint64
	Length   uint64
}

// InputContext wraps NSTextInputContext.
type InputContext struct{ id objc.ID }

func (c InputContext) IsNil() bool {
	return c.id == 0
}

func (c InputContext) DiscardMarkedText() {
	if c.id != 0 {
		foundation.Send0(c.id, selDiscardMarkedText)
	}
}

func (c InputContext) InvalidateCharacterCoordinates() {
	if c.id != 0 {
		foundation.Send0(c.id, selInvalidateCharacterCoordinates)
	}
}

// EmptyArray returns a cached empty NSArray suitable for
// NSTextInputClient's validAttributesForMarkedText.
func EmptyArray() objc.ID {
	return emptyArray
}

// ExtractText reads a Go string and its UTF-16 code-unit length from either an
// NSString or an NSAttributedString passed to NSTextInputClient callbacks.
func ExtractText(id objc.ID) (string, uint64) {
	if id == 0 {
		return "", 0
	}
	strID := id
	if uint8(foundation.Send1(id, selRespondsToSelector, uintptr(selString))) != 0 {
		strID = foundation.Send0(id, selString)
		if strID == 0 {
			return "", 0
		}
	}
	utf16Len := uint64(foundation.Send0(strID, selLength))
	return foundation.StringFromID(strID).GoString(), utf16Len
}
