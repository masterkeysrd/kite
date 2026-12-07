//go:build darwin

package mtl

import (
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
)

func NewRenderPassDescriptor() RenderPassDescriptor {
	if loadFrameworks() != nil {
		return RenderPassDescriptor{}
	}
	return RenderPassDescriptor{foundation.Send0(clsMTLRenderPassDescriptor, selRenderPassDescriptor)}
}

func (r RenderPassDescriptor) ColorAttachment(index int) RenderPassColorAttachment {
	attachments := foundation.Send0(r.id, selColorAttachments)
	return RenderPassColorAttachment{foundation.Send1(attachments, selObjectAtIndexedSubscript, uintptr(index))}
}

func (c CommandBuffer) CheckError(operation string) error {
	errObj := foundation.ErrorFromID(foundation.Send0(c.id, selError))
	if errObj.IsNil() {
		return nil
	}
	return errObj.Wrap("metal", operation)
}
