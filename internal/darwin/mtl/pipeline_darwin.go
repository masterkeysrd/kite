//go:build darwin

package mtl

import (
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
)

func NewRenderPipelineDescriptor() RenderPipelineDescriptor {
	if loadFrameworks() != nil {
		return RenderPipelineDescriptor{}
	}
	return RenderPipelineDescriptor{foundation.Send0(clsMTLRenderPipelineDescriptor, selNew)}
}

func (r RenderPipelineDescriptor) ColorAttachment(index int) RenderPipelineColorAttachment {
	attachments := foundation.Send0(r.id, selColorAttachments)
	return RenderPipelineColorAttachment{foundation.Send1(attachments, selObjectAtIndexedSubscript, uintptr(index))}
}

func (r RenderPipelineColorAttachment) EnablePremultipliedAlphaBlending() {
	foundation.Send1(r.id, selSetBlendingEnabled, 1)
	foundation.Send1(r.id, selSetSourceRGBBlendFactor, uintptr(BlendFactorOne))
	foundation.Send1(r.id, selSetSourceAlphaBlendFactor, uintptr(BlendFactorOne))
	foundation.Send1(r.id, selSetDestinationRGBBlendFactor, uintptr(BlendFactorOneMinusSourceAlpha))
	foundation.Send1(r.id, selSetDestinationAlphaBlendFactor, uintptr(BlendFactorOneMinusSourceAlpha))
}

func NewSamplerDescriptor() SamplerDescriptor {
	if loadFrameworks() != nil {
		return SamplerDescriptor{}
	}
	return SamplerDescriptor{foundation.Send0(clsMTLSamplerDescriptor, selNew)}
}

func (s SamplerDescriptor) SetLinearMinMagFilter() {
	foundation.Send1(s.id, selSetMinFilter, uintptr(SamplerFilterLinear))
	foundation.Send1(s.id, selSetMagFilter, uintptr(SamplerFilterLinear))
}
