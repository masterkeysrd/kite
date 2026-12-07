package puregogen

import (
	"fmt"
	"strings"

	"github.com/masterkeysrd/kite/internal/tools/codegen"
)

const puregoImportPath = "github.com/ebitengine/purego"

// EmitSyscallWrapper writes a Go function or method calling SyscallN directly.
//
// Go Rule 4 enforcement:
//   - If any parameter is a Go pointer (*T or unsafe.Pointer), every argument is
//     passed inline in the SyscallN argument list so //go:uintptrescapes keeps
//     each target pinned across the C call.
//   - Otherwise, if fn.ScratchExpr is non-empty and there is at least one
//     argument, arguments are packed into fn.ScratchExpr[:n]... for zero-alloc
//     dispatch.
//
// Functions with float32/float64 parameters or return values return an error
// because SyscallN only handles integer/pointer registers on arm64.
func EmitSyscallWrapper(f *codegen.File, fn Func) error {
	if fn.Name == "" {
		return fmt.Errorf("puregogen: Func.Name is required")
	}
	if fn.ProcExpr == "" {
		return fmt.Errorf("puregogen: %s: Func.ProcExpr is required", fn.Name)
	}
	if fn.HasFloatABI() {
		return fmt.Errorf("puregogen: %s uses float32/float64 ABI; use EmitRegisterFuncWrapper instead of SyscallN", fn.Name)
	}

	params := make([]codegen.Param, 0, len(fn.Params))
	conversions := make([]string, 0, len(fn.Params))
	hasPtr := false
	for _, p := range fn.Params {
		conv, isPtr, err := ArgToUintptr(p.Name, p.Type)
		if err != nil {
			return fmt.Errorf("puregogen: %s: %w", fn.Name, err)
		}
		if isPtr {
			hasPtr = true
		}
		params = append(params, codegen.Param{Name: p.Name, Type: p.Type})
		conversions = append(conversions, conv)
	}

	retExpr := fn.Return.Expr
	if fn.Return.Type != "" && retExpr == "" {
		var err error
		retExpr, err = DefaultReturnExpr(fn.Return.Type)
		if err != nil {
			return fmt.Errorf("puregogen: %s: %w", fn.Name, err)
		}
	}

	useScratch := !hasPtr && fn.ScratchExpr != "" && len(conversions) > 0
	if useScratch && fn.ScratchMax > 0 && len(conversions) > fn.ScratchMax {
		return fmt.Errorf("puregogen: %s has %d args, exceeds ScratchMax=%d", fn.Name, len(conversions), fn.ScratchMax)
	}

	if hasPtr {
		f.Import("unsafe")
	}
	syscallIdent := syscallNIdent(f, fn.Backend)

	if fn.Doc != "" {
		f.Comment(fn.Doc)
	}
	f.Func(codegen.FuncSpec{
		Receiver: fn.Receiver,
		Name:     fn.Name,
		Params:   params,
		Return:   fn.Return.Type,
	}, func() {
		switch {
		case useScratch:
			for i, expr := range conversions {
				f.P(fn.ScratchExpr, "[", i, "] = ", expr)
			}
			emitCallReturn(f, fn.Return.Type, retExpr, syscallIdent, fmt.Sprintf("%s, %s[:%d]...", fn.ProcExpr, fn.ScratchExpr, len(conversions)))
		case len(conversions) == 0:
			emitCallReturn(f, fn.Return.Type, retExpr, syscallIdent, fn.ProcExpr)
		default:
			emitCallReturn(f, fn.Return.Type, retExpr, syscallIdent, fn.ProcExpr+", "+strings.Join(conversions, ", "))
		}
	})
	return nil
}

// EmitRegisterFuncBinding emits a purego.RegisterFunc(&targetExpr, procExpr)
// statement, automatically importing github.com/ebitengine/purego.
func EmitRegisterFuncBinding(f *codegen.File, targetExpr, procExpr string) {
	f.P(f.Qual(puregoImportPath, "RegisterFunc"), "(&", targetExpr, ", ", procExpr, ")")
}

// EmitRegisterFuncWrapper writes a Go function or method delegating to a
// pre-registered purego.RegisterFunc trampoline variable/field (trampolineExpr).
// Use this for signatures that pass or return float32/float64 on arm64.
func EmitRegisterFuncWrapper(f *codegen.File, fn Func, trampolineExpr string) error {
	if fn.Name == "" {
		return fmt.Errorf("puregogen: Func.Name is required")
	}
	if trampolineExpr == "" {
		return fmt.Errorf("puregogen: %s: trampolineExpr is required", fn.Name)
	}

	params := make([]codegen.Param, 0, len(fn.Params))
	argNames := make([]string, 0, len(fn.Params))
	for _, p := range fn.Params {
		params = append(params, codegen.Param{Name: p.Name, Type: p.Type})
		argNames = append(argNames, p.Name)
	}

	if fn.Doc != "" {
		f.Comment(fn.Doc)
	}
	f.Func(codegen.FuncSpec{
		Receiver: fn.Receiver,
		Name:     fn.Name,
		Params:   params,
		Return:   fn.Return.Type,
	}, func() {
		call := fmt.Sprintf("%s(%s)", trampolineExpr, strings.Join(argNames, ", "))
		if fn.Return.Type != "" {
			f.P("return ", call)
		} else {
			f.P(call)
		}
	})
	return nil
}

// EmitFunc dispatches automatically: float-ABI signatures emit a RegisterFunc
// trampoline wrapper (using trampolineExpr), while integer/pointer signatures
// emit a Rule-4-safe SyscallN wrapper.
func EmitFunc(f *codegen.File, fn Func, trampolineExpr string) error {
	if fn.HasFloatABI() {
		return EmitRegisterFuncWrapper(f, fn, trampolineExpr)
	}
	return EmitSyscallWrapper(f, fn)
}

func syscallNIdent(f *codegen.File, backend Backend) codegen.Ident {
	if backend == BackendSyscall {
		return f.Qual("syscall", "SyscallN")
	}
	return f.Qual(puregoImportPath, "SyscallN")
}

func emitCallReturn(f *codegen.File, retType, retExpr string, syscallIdent codegen.Ident, callArgs string) {
	if retType != "" {
		f.P("r, _, _ := ", syscallIdent, "(", callArgs, ")")
		f.P("return ", retExpr)
		return
	}
	f.P(syscallIdent, "(", callArgs, ")")
}
