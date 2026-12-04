//go:build darwin

package mtl

import (
	"github.com/ebitengine/purego/objc"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
	"unsafe"
)

func NewTexture2DDescriptor(format PixelFormat, width, height int) TextureDescriptor {
	if loadFrameworks() != nil {
		return TextureDescriptor{}
	}
	return TextureDescriptor{foundation.Send4(clsMTLTextureDescriptor, selTexture2DDescriptorWithPixelFormatWidthHeightMipmapped, uintptr(format), uintptr(width), uintptr(height), 0)}
}

type TextureDescriptor struct{ id objc.ID }

func (t TextureDescriptor) IsNil() bool {
	return t.id == 0
}

func (t TextureDescriptor) SetStorageMode(mode StorageMode) {
	foundation.Send1(t.id, selSetStorageMode, uintptr(mode))
}

func (t TextureDescriptor) SetUsage(usage TextureUsage) {
	foundation.Send1(t.id, selSetUsage, uintptr(usage))
}

type Texture struct{ id objc.ID }

func (t Texture) IsNil() bool {
	return t.id == 0
}

func (t Texture) Release() {
	foundation.Release(t.id)
}

func (t Texture) Width() int {
	return int(foundation.Send0(t.id, selWidth))
}

func (t Texture) Height() int {
	return int(foundation.Send0(t.id, selHeight))
}

func (t Texture) ReplaceRegion(region Region, pixels unsafe.Pointer, bytesPerRow int) {
	msgReplaceRegion(t.id, selReplaceRegionMipmapLevelWithBytesBytesPerRow, region, 0, pixels, uintptr(bytesPerRow))
}

func (t Texture) GetBytes(dst unsafe.Pointer, bytesPerRow int, region Region) {
	msgGetBytes(t.id, selGetBytesBytesPerRowFromRegionMipmapLevel, dst, uintptr(bytesPerRow), region, 0)
}

type Buffer struct{ id objc.ID }

func (b Buffer) IsNil() bool {
	return b.id == 0
}

func (b Buffer) Release() {
	foundation.Release(b.id)
}

func (b Buffer) Contents() unsafe.Pointer {
	return foundation.SendPtr(b.id, selContents)
}
