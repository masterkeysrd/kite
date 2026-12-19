package element

import (
	"image"
	"sync/atomic"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/gfx/style"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
)

// ImageElement displays an image at its pixel dimensions by default.
type ImageElement struct {
	elementBase[ImageElement]
	source image.Image
	id     uint64
}

var nextImageID atomic.Uint64
var _ Element = (*ImageElement)(nil)

// NewImage creates a detached inline-block image element in doc.
func NewImage(doc dom.Document, img image.Image) *ImageElement {
	el := &ImageElement{}
	el.initBase(
		doc.CreateElement("image", el),
		el,
		elementStyles{Intrinsic: &displayInlineBlockStyle},
	)
	el.SetImage(img)
	return el
}

// Image creates a detached element displaying img.
func Image(img image.Image) *ImageElement {
	return NewImage(orphanDocument, img)
}

// SetImage assigns a new source ID and sets the default size from img's bounds.
// A nil image clears the source and its default dimensions.
func (el *ImageElement) SetImage(img image.Image) {
	el.assertMutable()
	el.id = nextImageID.Add(1)
	el.source = img
	el.defaultStyle = nil
	if img != nil {
		size := img.Bounds().Size()
		el.defaultStyle = new(style.S().
			Width(style.Px(float32(size.X))).
			Height(style.Px(float32(size.Y))))
	}
	internaldom.AsDirtyElement(el.Element).MarkStyleDirty()
}

// ImageID returns the source ID, which changes on every call to SetImage.
func (el *ImageElement) ImageID() uint64 {
	return el.id
}

// ImageSource returns the current source ID and image, which may be nil.
func (el *ImageElement) ImageSource() (uint64, image.Image) {
	return el.id, el.source
}
