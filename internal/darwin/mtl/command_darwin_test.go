//go:build darwin

package mtl

import (
	"testing"

	"github.com/masterkeysrd/kite/internal/darwin/foundation"
)

func TestRenderPassDescriptorBeforeDevice(t *testing.T) {
	defer foundation.LockThreadWithPool()()
	if pass := NewRenderPassDescriptor(); pass == (RenderPassDescriptor{}) {
		t.Fatal("could not create a render pass descriptor before device creation")
	}
}
