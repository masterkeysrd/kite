//go:build darwin

package mtl

import (
	"github.com/ebitengine/purego/objc"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
)

func NewRenderPassDescriptor() RenderPassDescriptor {
	if loadFrameworks() != nil {
		return RenderPassDescriptor{}
	}
	return RenderPassDescriptor{foundation.Send0(clsMTLRenderPassDescriptor, selRenderPassDescriptor)}
}

type RenderPassDescriptor struct{ id objc.ID }

func (r RenderPassDescriptor) IsNil() bool {
	return r.id == 0
}

func (r RenderPassDescriptor) Retain() RenderPassDescriptor {
	return RenderPassDescriptor{foundation.Retain(r.id)}
}

func (r RenderPassDescriptor) Release() {
	foundation.Release(r.id)
}

func (r RenderPassDescriptor) ColorAttachment(index int) RenderPassColorAttachment {
	attachments := foundation.Send0(r.id, selColorAttachments)
	return RenderPassColorAttachment{foundation.Send1(attachments, selObjectAtIndexedSubscript, uintptr(index))}
}

type RenderPassColorAttachment struct{ id objc.ID }

func (r RenderPassColorAttachment) SetTexture(texture Texture) {
	foundation.Send1(r.id, selSetTexture, uintptr(texture.id))
}

func (r RenderPassColorAttachment) SetLoadAction(action LoadAction) {
	foundation.Send1(r.id, selSetLoadAction, uintptr(action))
}

func (r RenderPassColorAttachment) SetStoreAction(action StoreAction) {
	foundation.Send1(r.id, selSetStoreAction, uintptr(action))
}

func (r RenderPassColorAttachment) SetClearColor(color ClearColor) {
	msgSetClearColor(r.id, selSetClearColor, color)
}

type CommandQueue struct{ id objc.ID }

func (c CommandQueue) IsNil() bool {
	return c.id == 0
}

func (c CommandQueue) Release() {
	foundation.Release(c.id)
}

func (c CommandQueue) CommandBuffer() CommandBuffer {
	return CommandBuffer{foundation.Send0(c.id, selCommandBuffer)}
}

type CommandBuffer struct{ id objc.ID }

func (c CommandBuffer) IsNil() bool {
	return c.id == 0
}

func (c CommandBuffer) Release() {
	foundation.Release(c.id)
}

func (c CommandBuffer) Retain() CommandBuffer {
	return CommandBuffer{foundation.Retain(c.id)}
}

func (c CommandBuffer) RenderCommandEncoder(pass RenderPassDescriptor) RenderCommandEncoder {
	return RenderCommandEncoder{foundation.Send1(c.id, selRenderCommandEncoderWithDescriptor, uintptr(pass.id))}
}

func (c CommandBuffer) BlitCommandEncoder() BlitCommandEncoder {
	return BlitCommandEncoder{foundation.Send0(c.id, selBlitCommandEncoder)}
}

func (c CommandBuffer) PresentDrawable(drawable Drawable) {
	foundation.Send1(c.id, selPresentDrawable, uintptr(drawable.id))
}

func (c CommandBuffer) Commit() {
	foundation.Send0(c.id, selCommit)
}

func (c CommandBuffer) WaitUntilCompleted() {
	foundation.Send0(c.id, selWaitUntilCompleted)
}

func (c CommandBuffer) CheckError(operation string) error {
	errObj := foundation.ErrorFromID(foundation.Send0(c.id, selError))
	if errObj.IsNil() {
		return nil
	}
	return errObj.Wrap("metal", operation)
}

type RenderCommandEncoder struct{ id objc.ID }

func (r RenderCommandEncoder) IsNil() bool {
	return r.id == 0
}

func (r RenderCommandEncoder) SetRenderPipelineState(state RenderPipelineState) {
	foundation.Send1(r.id, selSetRenderPipelineState, uintptr(state.id))
}

func (r RenderCommandEncoder) SetFragmentSamplerState(state SamplerState, index int) {
	foundation.Send2(r.id, selSetFragmentSamplerStateAtIndex, uintptr(state.id), uintptr(index))
}

func (r RenderCommandEncoder) SetFragmentTexture(texture Texture, index int) {
	foundation.Send2(r.id, selSetFragmentTextureAtIndex, uintptr(texture.id), uintptr(index))
}

func (r RenderCommandEncoder) SetVertexBuffer(buffer Buffer, offset, index int) {
	foundation.Send3(r.id, selSetVertexBufferOffsetAtIndex, uintptr(buffer.id), uintptr(offset), uintptr(index))
}

func (r RenderCommandEncoder) SetFragmentBuffer(buffer Buffer, offset, index int) {
	foundation.Send3(r.id, selSetFragmentBufferOffsetAtIndex, uintptr(buffer.id), uintptr(offset), uintptr(index))
}

func (r RenderCommandEncoder) DrawPrimitives(primitive PrimitiveType, start, count, instances, baseInstance int) {
	foundation.Send5(r.id, selDrawPrimitivesVertexStartVertexCountInstanceCountBaseInstance, uintptr(primitive), uintptr(start), uintptr(count), uintptr(instances), uintptr(baseInstance))
}

func (r RenderCommandEncoder) EndEncoding() {
	foundation.Send0(r.id, selEndEncoding)
}

type BlitCommandEncoder struct{ id objc.ID }

func (b BlitCommandEncoder) SynchronizeResource(texture Texture) {
	foundation.Send1(b.id, selSynchronizeResource, uintptr(texture.id))
}

func (b BlitCommandEncoder) EndEncoding() {
	foundation.Send0(b.id, selEndEncoding)
}
