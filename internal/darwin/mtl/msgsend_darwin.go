//go:build darwin

package mtl

import (
	"unsafe"

	"github.com/ebitengine/purego/objc"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
)

var (
	msgGetBytes      func(objc.ID, objc.SEL, unsafe.Pointer, uintptr, Region, uintptr)
	msgReplaceRegion func(objc.ID, objc.SEL, Region, uintptr, unsafe.Pointer, uintptr)
	msgSetClearColor func(objc.ID, objc.SEL, ClearColor)
	msgSetBounds     func(objc.ID, objc.SEL, foundation.Rect)
	msgSetScale      func(objc.ID, objc.SEL, float64)
	msgSetSize       func(objc.ID, objc.SEL, foundation.Size)
)

func init() {
	foundation.RegisterMsgSend(&msgGetBytes)
	foundation.RegisterMsgSend(&msgReplaceRegion)
	foundation.RegisterMsgSend(&msgSetClearColor)
	foundation.RegisterMsgSend(&msgSetBounds)
	foundation.RegisterMsgSend(&msgSetScale)
	foundation.RegisterMsgSend(&msgSetSize)
}
