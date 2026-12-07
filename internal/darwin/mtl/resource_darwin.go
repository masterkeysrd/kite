//go:build darwin

package mtl

import (
	"runtime"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
)

func NewTexture2DDescriptor(format PixelFormat, width, height int) TextureDescriptor {
	if loadFrameworks() != nil {
		return TextureDescriptor{}
	}
	return TextureDescriptor{foundation.Send4(clsMTLTextureDescriptor, selTexture2DDescriptorWithPixelFormatWidthHeightMipmapped, uintptr(format), uintptr(width), uintptr(height), 0)}
}

func (t Texture) ReplaceRegion(region Region, pixels unsafe.Pointer, bytesPerRow int) {
	if runtime.GOARCH == "arm64" {
		// On AAPCS64, 48-byte MTLRegion (> 16B, non-HFA) is passed by invisible reference.
		purego.SyscallN(
			foundation.MsgSendAddr(),
			uintptr(t.id),
			uintptr(selReplaceRegionMipmapLevelWithBytesBytesPerRow),
			uintptr(unsafe.Pointer(&region)),
			0,
			uintptr(pixels),
			uintptr(bytesPerRow),
		)
		return
	}
	msgReplaceRegion(t.id, selReplaceRegionMipmapLevelWithBytesBytesPerRow, region, 0, pixels, uintptr(bytesPerRow))
}

func (t Texture) GetBytes(dst unsafe.Pointer, bytesPerRow int, region Region) {
	if runtime.GOARCH == "arm64" {
		purego.SyscallN(
			foundation.MsgSendAddr(),
			uintptr(t.id),
			uintptr(selGetBytesBytesPerRowFromRegionMipmapLevel),
			uintptr(dst),
			uintptr(bytesPerRow),
			uintptr(unsafe.Pointer(&region)),
			0,
		)
		return
	}
	msgGetBytes(t.id, selGetBytesBytesPerRowFromRegionMipmapLevel, dst, uintptr(bytesPerRow), region, 0)
}
