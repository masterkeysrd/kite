//go:build darwin

package mtl

import (
	"github.com/ebitengine/purego/objc"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
)

func NewLayer() Layer {
	if loadFrameworks() != nil {
		return Layer{}
	}
	return Layer{foundation.Send0(clsCAMetalLayer, selLayer)}
}

func LayerFromPtr(ptr uintptr) Layer {
	return Layer{objc.ID(ptr)}
}

type Layer struct{ id objc.ID }

func (l Layer) IsNil() bool {
	return l.id == 0
}

func (l Layer) ID() objc.ID {
	return l.id
}

func (l Layer) Release() {
	foundation.Release(l.id)
}

func (l Layer) Ptr() uintptr {
	return uintptr(l.id)
}

func (l Layer) Retain() Layer {
	return Layer{foundation.Retain(l.id)}
}

func (l Layer) SetDevice(device Device) {
	foundation.Send1(l.id, selSetDevice, uintptr(device.id))
}

func (l Layer) SetPixelFormat(format PixelFormat) {
	foundation.Send1(l.id, selSetPixelFormat, uintptr(format))
}

func (l Layer) SetSRGBColorSpace() {
	foundation.Send1(l.id, selSetColorspace, *srgbColorSpace)
}

func (l Layer) SetFramebufferOnly(enabled bool) {
	foundation.Send1(l.id, selSetFramebufferOnly, foundation.BoolArg(enabled))
}

func (l Layer) SetDisplaySyncEnabled(enabled bool) {
	foundation.Send1(l.id, selSetDisplaySyncEnabled, foundation.BoolArg(enabled))
}

func (l Layer) SetBounds(bounds foundation.Rect) {
	msgSetBounds(l.id, selSetBounds, bounds)
}

func (l Layer) SetContentsScale(scale float64) {
	msgSetScale(l.id, selSetContentsScale, scale)
}

func (l Layer) SetDrawableSize(size foundation.Size) {
	msgSetSize(l.id, selSetDrawableSize, size)
}

func (l Layer) NextDrawable() Drawable {
	return Drawable{foundation.Send0(l.id, selNextDrawable)}
}

type Drawable struct{ id objc.ID }

func (d Drawable) IsNil() bool {
	return d.id == 0
}

func (d Drawable) ID() objc.ID {
	return d.id
}

func (d Drawable) Texture() Texture {
	return Texture{foundation.Send0(d.id, selTexture)}
}
