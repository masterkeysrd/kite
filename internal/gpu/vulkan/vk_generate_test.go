//go:build (darwin || linux) && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

package vulkan

import (
	"bytes"
	"os"
	"testing"

	"github.com/masterkeysrd/kite/internal/tools/genvulkan/abi"
)

// TestCommittedABIMatchesHeaders regenerates vk_abi.go and vk_api.go in memory from the
// installed Vulkan headers when they are present and requires the committed files to match,
// so struct mirrors and entry-point wrappers never drift from the ABI they target.
// Environments without the Vulkan SDK skip cleanly, mirroring the shader drift test.
func TestCommittedABIMatchesHeaders(t *testing.T) {
	headerDir, ok := abi.FindHeaderDir()
	if !ok {
		t.Skip("Vulkan headers unavailable")
	}
	h, err := abi.Load(headerDir)
	if err != nil {
		t.Fatalf("load headers from %s: %v", headerDir, err)
	}
	abiBytes, err := h.EmitGo()
	if err != nil {
		t.Fatalf("emit vk_abi.go: %v", err)
	}
	apiBytes, err := h.EmitAPI()
	if err != nil {
		t.Fatalf("emit vk_api.go: %v", err)
	}
	for _, tc := range []struct {
		file string
		want []byte
	}{
		{"vk_abi.go", abiBytes},
		{"vk_api.go", apiBytes},
	} {
		got, err := os.ReadFile(tc.file)
		if err != nil {
			t.Fatalf("read %s: %v", tc.file, err)
		}
		if !bytes.Equal(got, tc.want) {
			t.Errorf("%s differs from header-generated output; run `go generate ./internal/gpu/vulkan/...` and commit the result", tc.file)
		}
	}
}
