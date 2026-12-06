package abi

import (
	"strings"
	"testing"
)

func TestEvalCLiteral(t *testing.T) {
	cases := []struct {
		expr string
		want uint64
	}{
		{"0", 0},
		{"37", 37},
		{"0x00000001", 1},
		{"1 << 3", 8},
		{"(1 << 0) | (1 << 2)", 5},
		{"~0U", 0xFFFFFFFF},
		{"(~0U)", 0xFFFFFFFF},
		{"~0ULL", 0xFFFFFFFFFFFFFFFF},
		{"(~0ULL)", 0xFFFFFFFFFFFFFFFF},
		{"~1U", 0xFFFFFFFE},
		{"-9", ^uint64(8)},
		{"-1000001004", ^uint64(1000001003)},
	}
	for _, tc := range cases {
		got, err := evalCLiteral(tc.expr)
		if err != nil {
			t.Errorf("evalCLiteral(%q): %v", tc.expr, err)
			continue
		}
		if got != tc.want {
			t.Errorf("evalCLiteral(%q) = 0x%x, want 0x%x", tc.expr, got, tc.want)
		}
	}
}

func TestGoConstName(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"VK_TRUE", "vkTrue"},
		{"VK_FALSE", "vkFalse"},
		{"VK_FORMAT_R8G8B8A8_UNORM", "formatR8G8B8A8Unorm"},
		{"VK_IMAGE_TYPE_2D", "imageType2D"},
		{"VK_API_VERSION_1_1", "apiVersion11"},
		{"VK_ERROR_INCOMPATIBLE_DRIVER", "errorIncompatibleDriver"},
	}
	for _, tc := range cases {
		if got := goConstName(tc.in); got != tc.want {
			t.Errorf("goConstName(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestEmitAPIRule4Split(t *testing.T) {
	dir, ok := FindHeaderDir()
	if !ok {
		t.Skip("Vulkan headers unavailable")
	}
	h, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	out, err := h.EmitAPI()
	if err != nil {
		t.Fatal(err)
	}
	src := string(out)

	// Pointer-free hot call uses a.args without allocating.
	if !strings.Contains(src, "purego.SyscallN(a.cmdDrawProc, a.args[:5]...)") {
		t.Errorf("expected pointer-free cmdDraw to use a.args[:5]...")
	}
	// Pointer-taking call passes uintptr(unsafe.Pointer(...)) directly to SyscallN (Rule 4).
	if !strings.Contains(src, "purego.SyscallN(a.cmdSetScissorProc, commandBuffer, uintptr(firstScissor), uintptr(scissorCount), uintptr(unsafe.Pointer(pScissors)))") {
		t.Errorf("expected pointer-taking cmdSetScissor to pass unsafe.Pointer directly to SyscallN")
	}
}
