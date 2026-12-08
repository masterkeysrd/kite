package d3d11

import (
	"strings"
	"testing"
	"unsafe"
)

func TestBatchUniformLayout(t *testing.T) {
	if got := unsafe.Sizeof(batchUniform{}); got != 16 {
		t.Fatalf("batchUniform is %d bytes, HLSL expects 16", got)
	}
	if got := unsafe.Offsetof(batchUniform{}.FirstInstance); got != 0 {
		t.Fatalf("batchUniform.FirstInstance at offset %d, want 0", got)
	}
}

func TestShaderSource(t *testing.T) {
	if shaderSource == "" {
		t.Fatal("embedded shaders.hlsl is empty")
	}
	for _, token := range []string{
		"VSMain",
		"PSMain",
		"KindQuad",
		"KindShadow",
		"KindGlyph",
		"KindImage",
		"KindCopy",
		"KindBlurH",
		"KindBackdropFilter",
		"KindBlendComposite",
		"StructuredBuffer<Instance>",
		"cbuffer Viewport",
		"cbuffer Batch",
	} {
		if !strings.Contains(shaderSource, token) {
			t.Errorf("shaders.hlsl missing expected token %q", token)
		}
	}
}
