//go:build darwin

package appkit

import (
	"github.com/ebitengine/purego/objc"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
)

var (
	msgAddCursorRect       func(objc.ID, objc.SEL, foundation.Rect, objc.ID)
	msgBounds              func(objc.ID, objc.SEL) foundation.Rect
	msgConvertPoint        func(objc.ID, objc.SEL, foundation.Point, objc.ID) foundation.Point
	msgConvertRect         func(objc.ID, objc.SEL, foundation.Rect, objc.ID) foundation.Rect
	msgConvertRectToScreen func(objc.ID, objc.SEL, foundation.Rect) foundation.Rect
	msgCreateEvent         func(objc.ID, objc.SEL, EventType, foundation.Point, ModifierFlags, float64, int, objc.ID, int16, int, int) objc.ID
	msgDouble              func(objc.ID, objc.SEL) float64
	msgEventPoint          func(objc.ID, objc.SEL) foundation.Point
	msgInitTrackingArea    func(objc.ID, objc.SEL, foundation.Rect, TrackingOptions, objc.ID, objc.ID) objc.ID
	msgInitView            func(objc.ID, objc.SEL, foundation.Rect) objc.ID
	msgInitWindow          func(objc.ID, objc.SEL, foundation.Rect, WindowStyleMask, BackingStoreType, bool) objc.ID
	msgSetSize             func(objc.ID, objc.SEL, foundation.Size)
)

func init() {
	foundation.RegisterMsgSend(&msgAddCursorRect)
	foundation.RegisterMsgSendStret(&msgBounds)
	foundation.RegisterMsgSend(&msgConvertPoint)
	foundation.RegisterMsgSendStret(&msgConvertRect)
	foundation.RegisterMsgSendStret(&msgConvertRectToScreen)
	foundation.RegisterMsgSend(&msgCreateEvent)
	foundation.RegisterMsgSend(&msgDouble)
	foundation.RegisterMsgSend(&msgEventPoint)
	foundation.RegisterMsgSend(&msgInitTrackingArea)
	foundation.RegisterMsgSend(&msgInitView)
	foundation.RegisterMsgSend(&msgInitWindow)
	foundation.RegisterMsgSend(&msgSetSize)
}
