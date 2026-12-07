package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGenPropsEndToEndAndCheckMode(t *testing.T) {
	tmp := t.TempDir()
	pubDir := filepath.Join(tmp, "sample")
	vdomDir := filepath.Join(tmp, "vdom")
	if err := os.MkdirAll(pubDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(vdomDir, 0o755); err != nil {
		t.Fatal(err)
	}

	tagsSrc := `package sample

import (
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/kitex"
)

// ElementProps defines shared fields.
type ElementProps struct {
	// Key identifies this element.
	Key string
	// Style sets the author style.
	Style style.Style
	// Ref receives the host element.
	Ref kitex.RefSetter
	// OnClick handles clicks.
	OnClick func(*event.MouseEvent)
}
`
	specSrc := `//go:build ignore

package sample

import "image"

// ButtonProps configures a Button.
type ButtonProps struct {
	// OnPress runs when activated.
	OnPress func()
}

//genprops:vdom OptionProps
// SelectOptionProps configures an option.
type SelectOptionProps struct {
	// Value is the option value.
	Value string
	// Source is an optional icon.
	Source image.Image
}
`
	if err := os.WriteFile(filepath.Join(pubDir, "tags.go"), []byte(tagsSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pubDir, "props_spec.go"), []byte(specSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(vdomDir, "doc.go"), []byte("package vdom\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := config{
		pkgDir:   pubDir,
		baseFile: "tags.go",
		specFile: "props_spec.go",
		outFile:  "props_gen.go",
		vdomDir:  vdomDir,
		vdomOut:  "props_gen.go",
		check:    true,
	}

	// Check mode detects missing generated files without writing.
	changed, err := run(cfg)
	if err != nil {
		t.Fatalf("check mode failed: %v", err)
	}
	if len(changed) != 2 {
		t.Fatalf("expected 2 stale files, got %v", changed)
	}

	// Write mode generates both files.
	cfg.check = false
	changed, err = run(cfg)
	if err != nil {
		t.Fatalf("write mode failed: %v", err)
	}
	if len(changed) != 2 {
		t.Fatalf("expected 2 written files, got %v", changed)
	}

	pubOut, err := os.ReadFile(filepath.Join(pubDir, "props_gen.go"))
	if err != nil {
		t.Fatal(err)
	}
	pubStr := string(pubOut)
	for _, want := range []string{
		"type ButtonProps struct",
		"// OnPress runs when activated.",
		"type SelectOptionProps struct",
		"Source image.Image",
		"func (p ButtonProps) HostRef() kitex.RefSetter",
		"func (p ButtonProps) withStyle(s style.Style) ButtonProps",
		"func (p SelectOptionProps) elementProps() ElementProps",
	} {
		if !strings.Contains(pubStr, want) {
			t.Errorf("public props_gen.go missing %q:\n%s", want, pubStr)
		}
	}

	vdomOut, err := os.ReadFile(filepath.Join(vdomDir, "props_gen.go"))
	if err != nil {
		t.Fatal(err)
	}
	vdomStr := string(vdomOut)
	for _, want := range []string{
		"type ElementProps struct",
		"type ButtonProps struct",
		"type OptionProps struct",
		"func (p OptionProps) elementProps() ElementProps",
	} {
		if !strings.Contains(vdomStr, want) {
			t.Errorf("vdom props_gen.go missing %q:\n%s", want, vdomStr)
		}
	}
	if strings.Contains(vdomStr, "withStyle(") {
		t.Errorf("vdom props_gen.go should not generate public withStyle method")
	}

	// Second check mode sees zero drift.
	cfg.check = true
	changed, err = run(cfg)
	if err != nil {
		t.Fatalf("second check mode failed: %v", err)
	}
	if len(changed) != 0 {
		t.Fatalf("expected 0 stale files after generation, got %v", changed)
	}
}
