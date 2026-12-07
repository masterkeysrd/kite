package puregogen

import (
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/internal/tools/codegen"
)

func TestEmitSyscallWrapperRule4Split(t *testing.T) {
	f := codegen.NewFile("demo", "test")

	// 1. Pointer-free call packs into scratch buffer.
	if err := EmitSyscallWrapper(f, Func{
		Receiver:    "a *api",
		Name:        "cmdDraw",
		ProcExpr:    "a.cmdDrawProc",
		ScratchExpr: "a.args",
		ScratchMax:  16,
		Params: []Param{
			{Name: "cmd", Type: "uintptr"},
			{Name: "vertexCount", Type: "uint32"},
			{Name: "instanceCount", Type: "uint32"},
		},
	}); err != nil {
		t.Fatalf("pointer-free emit failed: %v", err)
	}

	// 2. Pointer-taking call passes uintptr(unsafe.Pointer(...)) directly inline (Rule 4).
	if err := EmitSyscallWrapper(f, Func{
		Receiver:    "a *api",
		Name:        "createDevice",
		ProcExpr:    "a.createDeviceProc",
		ScratchExpr: "a.args",
		ScratchMax:  16,
		Params: []Param{
			{Name: "phys", Type: "uintptr"},
			{Name: "info", Type: "*deviceCreateInfo"},
			{Name: "out", Type: "*uintptr"},
		},
		Return: Return{Type: "vkResult", Expr: "vkResult(int32(r))"},
	}); err != nil {
		t.Fatalf("pointer-taking emit failed: %v", err)
	}

	// 3. Zero-arg Windows syscall backend call.
	if err := EmitSyscallWrapper(f, Func{
		Receiver: "c *comObj",
		Name:     "release",
		ProcExpr: "c.vtbl.Release",
		Backend:  BackendSyscall,
		Return:   Return{Type: "uint32"},
	}); err != nil {
		t.Fatalf("syscall backend emit failed: %v", err)
	}

	gotBytes, err := f.Bytes()
	if err != nil {
		t.Fatalf("Bytes failed: %v", err)
	}
	got := string(gotBytes)

	for _, want := range []string{
		`"syscall"`,
		`"unsafe"`,
		`"github.com/ebitengine/purego"`,
		"a.args[0] = cmd",
		"a.args[1] = uintptr(vertexCount)",
		"purego.SyscallN(a.cmdDrawProc, a.args[:3]...)",
		"r, _, _ := purego.SyscallN(a.createDeviceProc, phys, uintptr(unsafe.Pointer(info)), uintptr(unsafe.Pointer(out)))",
		"return vkResult(int32(r))",
		"r, _, _ := syscall.SyscallN(c.vtbl.Release)",
		"return uint32(r)",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in generated output:\n%s", want, got)
		}
	}
}

func TestFloatABIRoutingAndGuard(t *testing.T) {
	f := codegen.NewFile("demo", "test")
	floatFn := Func{
		Receiver: "f *face",
		Name:     "measure",
		ProcExpr: "f.vtbl.Measure",
		Params: []Param{
			{Name: "self", Type: "uintptr"},
			{Name: "emSize", Type: "float32"},
		},
		Return: Return{Type: "float32"},
	}

	// Raw SyscallN must reject float32/float64.
	if err := EmitSyscallWrapper(f, floatFn); err == nil || !strings.Contains(err.Error(), "float32/float64") {
		t.Fatalf("expected float ABI error from EmitSyscallWrapper, got %v", err)
	}

	// EmitFunc automatically routes float-ABI functions to RegisterFunc trampoline.
	if err := EmitFunc(f, floatFn, "f.measureFn"); err != nil {
		t.Fatalf("EmitFunc failed: %v", err)
	}
	f.Func(codegen.FuncSpec{
		Name:   "bind",
		Params: []codegen.Param{{Name: "f", Type: "*face"}},
	}, func() {
		EmitRegisterFuncBinding(f, "f.measureFn", "f.vtbl.Measure")
	})

	gotBytes, err := f.Bytes()
	if err != nil {
		t.Fatalf("Bytes failed: %v", err)
	}
	got := string(gotBytes)
	for _, want := range []string{
		"func (f *face) measure(self uintptr, emSize float32) float32",
		"return f.measureFn(self, emSize)",
		"purego.RegisterFunc(&f.measureFn, f.vtbl.Measure)",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in output:\n%s", want, got)
		}
	}
}

func TestScratchMaxOverflowGuard(t *testing.T) {
	f := codegen.NewFile("demo", "")
	err := EmitSyscallWrapper(f, Func{
		Name:        "tooMany",
		ProcExpr:    "proc",
		ScratchExpr: "args",
		ScratchMax:  2,
		Params: []Param{
			{Name: "a", Type: "uint32"},
			{Name: "b", Type: "uint32"},
			{Name: "c", Type: "uint32"},
		},
	})
	if err == nil || !strings.Contains(err.Error(), "exceeds ScratchMax=2") {
		t.Fatalf("expected ScratchMax error, got %v", err)
	}
}

func TestCProbeEmitAndParse(t *testing.T) {
	cSrc := string(EmitCProbe(
		[]string{"<vulkan/vulkan.h>"},
		[]ProbeStruct{
			{CName: "VkExtent2D", Fields: []string{"width", "height"}},
			{CName: "VkClearValue"},
		},
	))
	for _, want := range []string{
		"#include <vulkan/vulkan.h>",
		`sizeof(VkExtent2D), _Alignof(VkExtent2D)`,
		`offsetof(VkExtent2D, width)`,
		`offsetof(VkExtent2D, height)`,
		`sizeof(VkClearValue)`,
	} {
		if !strings.Contains(cSrc, want) {
			t.Errorf("C probe missing %q:\n%s", want, cSrc)
		}
	}

	dump := "VkExtent2D 8 4\nVkExtent2D.width 0\nVkExtent2D.height 4\nVkClearValue 16 4\n"
	res, err := ParseCProbeDump(dump)
	if err != nil {
		t.Fatalf("ParseCProbeDump failed: %v", err)
	}
	if res.Sizes["VkExtent2D"] != 8 || res.Aligns["VkExtent2D"] != 4 {
		t.Fatalf("unexpected VkExtent2D size/align: %+v", res)
	}
	if res.Offsets["VkExtent2D"]["height"] != 4 || res.Sizes["VkClearValue"] != 16 {
		t.Fatalf("unexpected offsets/sizes: %+v", res)
	}
}
