package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGenCABIEndToEnd(t *testing.T) {
	tmp := t.TempDir()
	specSrc := `//go:build ignore

package samplecabi

import "unsafe"

//gencabi:lib libsample.so.1 libsample.so
//gencabi:flags RTLD_NOW|RTLD_LOCAL
//gencabi:struct sampleLib
type sampleABI interface {
	//gencabi:sym sample_init
	initLib(out *uintptr) int32
	//gencabi:syscall sample_load_glyph
	loadGlyph(face unsafe.Pointer, glyph uint32, flags int32) int32
	//gencabi:addr sample_raw_sym
	rawSym()
	//gencabi:deref kSampleAttr
	//gencabi:optional
	attrKey()
}
`
	if err := os.WriteFile(filepath.Join(tmp, "cabi_spec.go"), []byte(specSrc), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := config{
		pkgDir:   tmp,
		specFile: "cabi_spec.go",
		outFile:  "cabi_gen_linux.go",
		buildTag: "linux",
		check:    false,
	}
	changed, err := run(cfg)
	if err != nil {
		t.Fatalf("run failed: %v", err)
	}
	if len(changed) != 1 {
		t.Fatalf("expected 1 written file, got %v", changed)
	}

	raw, err := os.ReadFile(filepath.Join(tmp, "cabi_gen_linux.go"))
	if err != nil {
		t.Fatal(err)
	}
	got := string(raw)

	for _, want := range []string{
		"//go:build linux",
		"type sampleLib struct",
		"initLib      func(out *uintptr) int32",
		"symLoadGlyph uintptr",
		"rawSym       uintptr",
		"attrKey      uintptr",
		`[]string{"libsample.so.1", "libsample.so"}`,
		"purego.RTLD_NOW|purego.RTLD_LOCAL",
		`purego.RegisterFunc(&l.initLib, addr)`,
		`l.symLoadGlyph = addr`,
		`l.rawSym = addr`,
		`val := *(**uintptr)(unsafe.Pointer(&addr))`,
		"func (l *sampleLib) loadGlyph(face unsafe.Pointer, glyph uint32, flags int32) int32",
		"r, _, _ := purego.SyscallN(l.symLoadGlyph, uintptr(unsafe.Pointer(face)), uintptr(glyph), uintptr(flags))",
		"return int32(r)",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in generated output:\n%s", want, got)
		}
	}

	// Check mode reports zero drift.
	cfg.check = true
	changed, err = run(cfg)
	if err != nil {
		t.Fatalf("check failed: %v", err)
	}
	if len(changed) != 0 {
		t.Fatalf("expected 0 stale files, got %v", changed)
	}
}
