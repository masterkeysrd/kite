package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseGUID(t *testing.T) {
	g, err := parseGUID("{b859ee5a-d838-4b5b-a2e8-1adc7d93db48}")
	if err != nil {
		t.Fatalf("parseGUID failed: %v", err)
	}
	if g.Data1 != 0xb859ee5a || g.Data2 != 0xd838 || g.Data3 != 0x4b5b {
		t.Fatalf("unexpected GUID header fields: %+v", g)
	}
	wantD4 := [8]byte{0xa2, 0xe8, 0x1a, 0xdc, 0x7d, 0x93, 0xdb, 0x48}
	if g.Data4 != wantD4 {
		t.Fatalf("Data4 = %x, want %x", g.Data4, wantD4)
	}

	if _, err := parseGUID("not-a-guid"); err == nil {
		t.Fatal("expected error for malformed GUID")
	}
}

func TestGenCOMEndToEndAndSlotValidation(t *testing.T) {
	tmp := t.TempDir()
	specSrc := `//go:build ignore

package samplecom

//gencom:vtable-only
//gencom:slots 5
type iBase interface {
	iUnknown
	SetData()
	GetData()
}

//gencom:iid 50c83a1c-e072-4c48-87b0-3630fa36a6d0
//gencom:iid-name iidIFactory2
//gencom:slots 8
// iFactory2 wraps a sample factory.
type iFactory2 interface {
	iBase
	//gencom:wrap makeAssociation IFactory::MakeAssociation
	MakeAssociation(hwnd uintptr, flags uint32) error
	//gencom:wrap getSize
	GetSize() uintptr
	//gencom:wrap flush
	Flush()
}
`
	if err := os.WriteFile(filepath.Join(tmp, "com_spec.go"), []byte(specSrc), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := config{
		pkgDir:   tmp,
		specFile: "com_spec.go",
		outFile:  "com_gen_windows.go",
		buildTag: "windows",
		check:    true,
	}

	// Check detects missing file.
	changed, err := run(cfg)
	if err != nil {
		t.Fatalf("check failed: %v", err)
	}
	if len(changed) != 1 {
		t.Fatalf("expected 1 stale file, got %v", changed)
	}

	// Generate.
	cfg.check = false
	changed, err = run(cfg)
	if err != nil {
		t.Fatalf("write failed: %v", err)
	}
	if len(changed) != 1 {
		t.Fatalf("expected 1 written file, got %v", changed)
	}

	raw, err := os.ReadFile(filepath.Join(tmp, "com_gen_windows.go"))
	if err != nil {
		t.Fatal(err)
	}
	got := string(raw)

	for _, want := range []string{
		"//go:build windows",
		"iidIFactory2 = guid{0x50c83a1c, 0xe072, 0x4c48, [8]byte{0x87, 0xb0, 0x36, 0x30, 0xfa, 0x36, 0xa6, 0xd0}}",
		"type iBaseVTable struct",
		"SetData uintptr // 3",
		"GetData uintptr // 4",
		"type iFactory2 struct",
		"MakeAssociation uintptr // 5",
		"GetSize         uintptr // 6",
		"Flush           uintptr // 7",
		"func (self *iFactory2) makeAssociation(hwnd uintptr, flags uint32) error",
		`return hrError("IFactory::MakeAssociation", hresult(uint32(r)))`,
		"func (self *iFactory2) getSize() uintptr",
		"func (self *iFactory2) flush()",
		"syscall.SyscallN(self.vtbl.Flush, uintptr(unsafe.Pointer(self)))",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in generated output:\n%s", want, got)
		}
	}
	if strings.Contains(got, "type iBase struct") {
		t.Errorf("vtable-only iBase should not generate wrapper struct")
	}

	// Second check reports zero drift.
	cfg.check = true
	changed, err = run(cfg)
	if err != nil {
		t.Fatalf("second check failed: %v", err)
	}
	if len(changed) != 0 {
		t.Fatalf("expected 0 stale files, got %v", changed)
	}
}

func TestGenCOMSlotCountMismatchErrors(t *testing.T) {
	tmp := t.TempDir()
	specSrc := `//go:build ignore

package bad

//gencom:slots 10
type iBad interface {
	iUnknown
	Foo()
}
`
	if err := os.WriteFile(filepath.Join(tmp, "com_spec.go"), []byte(specSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := run(config{pkgDir: tmp, specFile: "com_spec.go", outFile: "out.go"})
	if err == nil || !strings.Contains(err.Error(), "want gencom:slots=10") {
		t.Fatalf("expected slot count mismatch error, got %v", err)
	}
}
