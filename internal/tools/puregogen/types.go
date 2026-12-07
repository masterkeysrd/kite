package puregogen

import (
	"fmt"
	"strings"
)

// Backend selects which SyscallN implementation integer/pointer wrappers invoke.
type Backend uint8

const (
	// BackendPurego emits calls to github.com/ebitengine/purego.SyscallN.
	BackendPurego Backend = iota
	// BackendSyscall emits calls to Go's standard syscall.SyscallN (Windows COM/Win32).
	BackendSyscall
)

// Param describes one Go parameter in a generated FFI wrapper.
type Param struct {
	Name string
	Type string
}

// Return describes the return value of a generated FFI wrapper.
// An empty Type represents a void C function.
type Return struct {
	// Type is the Go return type (e.g. "vkResult", "uint32", "uintptr", or "" for void).
	Type string
	// Expr optionally overrides the return conversion expression using the raw
	// uintptr result variable "r" (e.g. "vkResult(int32(r))"). When empty, a
	// standard conversion from r to Type is emitted automatically.
	Expr string
}

// Func describes a single FFI wrapper function or method to emit.
type Func struct {
	// Doc is an optional Go doc comment emitted above the function.
	Doc string
	// Receiver is an optional method receiver without parentheses (e.g. "a *api").
	Receiver string
	// Name is the Go function or method name.
	Name string
	// ProcExpr is the Go expression evaluating to the function pointer uintptr
	// (e.g. "a.cmdDrawProc" or "vtbl.CreateDevice").
	ProcExpr string
	// ScratchExpr is an optional reusable [N]uintptr array expression (e.g. "a.args")
	// used for zero-alloc pointer-free calls. Ignored when any parameter is a Go pointer.
	ScratchExpr string
	// ScratchMax is the capacity of ScratchExpr when ScratchExpr is non-empty.
	ScratchMax int
	// Backend selects purego.SyscallN (default) or syscall.SyscallN.
	Backend Backend
	// Params lists the Go parameters in C ABI order.
	Params []Param
	// Return describes the Go return type and conversion.
	Return Return
}

// IsPointerType reports whether goType carries a Go pointer whose liveness
// requires passing uintptr(unsafe.Pointer(x)) inline directly to SyscallN (Rule 4).
func IsPointerType(goType string) bool {
	t := strings.TrimSpace(goType)
	return strings.HasPrefix(t, "*") || t == "unsafe.Pointer"
}

// IsFloatType reports whether goType uses floating-point registers in the C ABI.
func IsFloatType(goType string) bool {
	switch strings.TrimSpace(goType) {
	case "float32", "float64":
		return true
	default:
		return false
	}
}

// HasPointerParam reports whether any parameter of f is a Go pointer type.
func (f Func) HasPointerParam() bool {
	for _, p := range f.Params {
		if IsPointerType(p.Type) {
			return true
		}
	}
	return false
}

// HasFloatABI reports whether any parameter or return value of f uses float32/float64.
func (f Func) HasFloatABI() bool {
	if IsFloatType(f.Return.Type) {
		return true
	}
	for _, p := range f.Params {
		if IsFloatType(p.Type) {
			return true
		}
	}
	return false
}

// ArgToUintptr returns the Go expression converting parameter name of goType to uintptr.
// It returns an error if goType is a floating-point type (which cannot pass safely via SyscallN).
func ArgToUintptr(name, goType string) (expr string, isPtr bool, err error) {
	t := strings.TrimSpace(goType)
	switch {
	case IsFloatType(t):
		return "", false, fmt.Errorf("parameter %s (%s) uses floating-point ABI and requires purego.RegisterFunc", name, t)
	case IsPointerType(t):
		return fmt.Sprintf("uintptr(unsafe.Pointer(%s))", name), true, nil
	case t == "uintptr":
		return name, false, nil
	default:
		return fmt.Sprintf("uintptr(%s)", name), false, nil
	}
}

// DefaultReturnExpr returns the Go conversion expression mapping raw uintptr "r"
// to returnType.
func DefaultReturnExpr(returnType string) (string, error) {
	t := strings.TrimSpace(returnType)
	switch t {
	case "":
		return "", nil
	case "uintptr":
		return "r", nil
	case "bool":
		return "r != 0", nil
	case "float32", "float64":
		return "", fmt.Errorf("return type %s uses floating-point ABI and requires purego.RegisterFunc", t)
	case "int32", "int16", "int8", "int", "int64", "uint32", "uint16", "uint8", "uint", "uint64":
		return fmt.Sprintf("%s(r)", t), nil
	default:
		if strings.HasPrefix(t, "*") || t == "unsafe.Pointer" {
			return "", fmt.Errorf("return type %s is a pointer type; specify explicit Return.Expr or return uintptr", t)
		}
		return fmt.Sprintf("%s(r)", t), nil
	}
}
