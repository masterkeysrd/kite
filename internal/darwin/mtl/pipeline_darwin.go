//go:build darwin

package mtl

import (
	"github.com/ebitengine/purego/objc"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
)

type Library struct{ id objc.ID }

func (l Library) IsNil() bool {
	return l.id == 0
}

func (l Library) Release() {
	foundation.Release(l.id)
}

func (l Library) NewFunction(name string) Function {
	return Function{foundation.Send1(l.id, selNewFunctionWithName, uintptr(foundation.NewString(name).ID()))}
}

type Function struct{ id objc.ID }

func (f Function) IsNil() bool {
	return f.id == 0
}

func (f Function) Release() {
	foundation.Release(f.id)
}

func NewRenderPipelineDescriptor() RenderPipelineDescriptor {
	if loadFrameworks() != nil {
		return RenderPipelineDescriptor{}
	}
	return RenderPipelineDescriptor{foundation.Send0(clsMTLRenderPipelineDescriptor, selNew)}
}

type RenderPipelineDescriptor struct{ id objc.ID }

func (r RenderPipelineDescriptor) Release() {
	foundation.Release(r.id)
}

func (r RenderPipelineDescriptor) SetVertexFunction(function Function) {
	foundation.Send1(r.id, selSetVertexFunction, uintptr(function.id))
}

func (r RenderPipelineDescriptor) SetFragmentFunction(function Function) {
	foundation.Send1(r.id, selSetFragmentFunction, uintptr(function.id))
}

func (r RenderPipelineDescriptor) ColorAttachment(index int) RenderPipelineColorAttachment {
	attachments := foundation.Send0(r.id, selColorAttachments)
	return RenderPipelineColorAttachment{foundation.Send1(attachments, selObjectAtIndexedSubscript, uintptr(index))}
}

type RenderPipelineColorAttachment struct{ id objc.ID }

func (r RenderPipelineColorAttachment) SetPixelFormat(format PixelFormat) {
	foundation.Send1(r.id, selSetPixelFormat, uintptr(format))
}

func (r RenderPipelineColorAttachment) EnablePremultipliedAlphaBlending() {
	foundation.Send1(r.id, selSetBlendingEnabled, 1)
	foundation.Send1(r.id, selSetSourceRGBBlendFactor, uintptr(BlendFactorOne))
	foundation.Send1(r.id, selSetSourceAlphaBlendFactor, uintptr(BlendFactorOne))
	foundation.Send1(r.id, selSetDestinationRGBBlendFactor, uintptr(BlendFactorOneMinusSourceAlpha))
	foundation.Send1(r.id, selSetDestinationAlphaBlendFactor, uintptr(BlendFactorOneMinusSourceAlpha))
}

type RenderPipelineState struct{ id objc.ID }

func (r RenderPipelineState) IsNil() bool {
	return r.id == 0
}

func (r RenderPipelineState) Release() {
	foundation.Release(r.id)
}

func NewSamplerDescriptor() SamplerDescriptor {
	if loadFrameworks() != nil {
		return SamplerDescriptor{}
	}
	return SamplerDescriptor{foundation.Send0(clsMTLSamplerDescriptor, selNew)}
}

type SamplerDescriptor struct{ id objc.ID }

func (s SamplerDescriptor) IsNil() bool {
	return s.id == 0
}

func (s SamplerDescriptor) Release() {
	foundation.Release(s.id)
}

func (s SamplerDescriptor) SetLinearMinMagFilter() {
	foundation.Send1(s.id, selSetMinFilter, uintptr(SamplerFilterLinear))
	foundation.Send1(s.id, selSetMagFilter, uintptr(SamplerFilterLinear))
}

type SamplerState struct{ id objc.ID }

func (s SamplerState) IsNil() bool {
	return s.id == 0
}

func (s SamplerState) Release() {
	foundation.Release(s.id)
}
