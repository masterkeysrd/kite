//go:build darwin

package mtl

import (
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
)

func NewLayer() Layer {
	if loadFrameworks() != nil {
		return Layer{}
	}
	return Layer{foundation.Send0(clsCAMetalLayer, selLayer)}
}

func (l Layer) SetSRGBColorSpace() {
	foundation.Send1(l.id, selSetColorspace, *srgbColorSpace)
}

func (l Layer) SetContentsGravityTopLeft() {
	if l.id == 0 {
		return
	}
	gravity := foundation.NewString("topLeft")
	foundation.Send1(l.id, selSetContentsGravity, uintptr(gravity.ID()))
}
