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

// BeginTransaction opens an explicit Core Animation transaction on the calling
// thread. Threads without a run loop, such as the GPU goroutine, never commit
// their implicit transaction, so layer changes and transactional presents made
// there must sit between BeginTransaction and CommitTransaction.
func BeginTransaction() {
	if loadFrameworks() != nil {
		return
	}
	foundation.Send0(clsCATransaction, selBegin)
}

// CommitTransaction commits the transaction opened by [BeginTransaction].
func CommitTransaction() {
	if loadFrameworks() != nil {
		return
	}
	foundation.Send0(clsCATransaction, selCommitTransaction)
}

// SetCornerCurveContinuous switches the layer to Apple's continuous squircle
// corner curve (kCACornerCurveContinuous), matching NSGlassEffectView and
// native macOS menus/popovers.
func (l Layer) SetCornerCurveContinuous() {
	if l.id == 0 {
		return
	}
	curve := foundation.NewString("continuous")
	foundation.Send1(l.id, selSetCornerCurve, uintptr(curve.ID()))
}
