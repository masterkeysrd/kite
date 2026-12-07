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
