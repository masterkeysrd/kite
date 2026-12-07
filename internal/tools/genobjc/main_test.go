package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSelectorVarName(t *testing.T) {
	cases := []struct {
		sel, want string
	}{
		{"commit", "selCommit"},
		{"setDrawableSize:", "selSetDrawableSize"},
		{"setVertexBuffer:offset:atIndex:", "selSetVertexBufferOffsetAtIndex"},
		{"drawPrimitives:vertexStart:vertexCount:instanceCount:baseInstance:", "selDrawPrimitivesVertexStartVertexCountInstanceCountBaseInstance"},
	}
	for _, tc := range cases {
		if got := selectorVarName(tc.sel); got != tc.want {
			t.Errorf("selectorVarName(%q) = %q, want %q", tc.sel, got, tc.want)
		}
	}
}

func TestGenObjCEndToEnd(t *testing.T) {
	tmp := t.TempDir()
	specSrc := `//go:build ignore

package sampleobjc

import (
	"unsafe"

	"github.com/ebitengine/purego/objc"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
)

//genobjc:classes
const (
	clsCAMetalLayer = "CAMetalLayer"
)

//genobjc:selectors
const (
	selNew = "new"
)

//genobjc:trampolines
type extraTrampolines interface {
	//genobjc:stret
	msgBounds(objc.ID, objc.SEL) foundation.Rect
}

//genobjc:id
//genobjc:ptr
//genobjc:from-ptr
//genobjc:retain
//genobjc:release
type Layer interface {
	//genobjc:sel setFramebufferOnly:
	SetFramebufferOnly(enabled bool)
	//genobjc:sel setContentsScale:
	SetContentsScale(scale float64)
	//genobjc:sel setBounds:
	SetBounds(bounds foundation.Rect)
	//genobjc:sel bounds
	//genobjc:stret
	Bounds() foundation.Rect
	//genobjc:sel nextDrawable
	NextDrawable() Drawable
	//genobjc:sel contents
	Contents() unsafe.Pointer
	//genobjc:sel setTitle:
	SetTitle(title string)
	//genobjc:sel title
	Title() string
	//genobjc:sel setLayer:
	//genobjc:id-arg layer
	SetLayer(layer foundation.String)
	//genobjc:sel hasUnifiedMemory
	HasUnifiedMemory() bool
}

//genobjc:id
type Drawable interface {
	//genobjc:sel width
	Width() int
}
`
	if err := os.WriteFile(filepath.Join(tmp, "objc_spec.go"), []byte(specSrc), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := config{
		pkgDir:   tmp,
		specFile: "objc_spec.go",
		outFile:  "objc_gen_darwin.go",
		buildTag: "darwin",
		check:    false,
	}
	changed, err := run(cfg)
	if err != nil {
		t.Fatalf("run failed: %v", err)
	}
	if len(changed) != 1 {
		t.Fatalf("expected 1 written file, got %v", changed)
	}

	raw, err := os.ReadFile(filepath.Join(tmp, "objc_gen_darwin.go"))
	if err != nil {
		t.Fatal(err)
	}
	got := string(raw)

	for _, want := range []string{
		"//go:build darwin",
		`selNew`,
		`objc.RegisterName("new")`,
		`selSetFramebufferOnly`,
		`objc.RegisterName("setFramebufferOnly:")`,
		`selSetContentsScale`,
		`foundation.RegisterMsgSend(&msgLayerSetContentsScale)`,
		`foundation.RegisterMsgSend(&msgLayerSetBounds)`,
		`foundation.RegisterMsgSendStret(&msgLayerBounds)`,
		`foundation.RegisterMsgSendStret(&msgBounds)`,
		"func LayerFromPtr(ptr uintptr) Layer",
		"func (l Layer) IsNil() bool",
		"func (l Layer) ID() objc.ID",
		"func (l Layer) Ptr() uintptr",
		"func (l Layer) Retain() Layer",
		"func (l Layer) Release()",
		"foundation.Send1(l.id, selSetFramebufferOnly, foundation.BoolArg(enabled))",
		"msgLayerSetContentsScale(l.id, selSetContentsScale, scale)",
		"msgLayerSetBounds(l.id, selSetBounds, bounds)",
		"return msgLayerBounds(l.id, selBounds)",
		"return Drawable{foundation.Send0(l.id, selNextDrawable)}",
		"return foundation.SendPtr(l.id, selContents)",
		"clsCAMetalLayer objc.ID",
		`clsCAMetalLayer = objc.ID(objc.GetClass("CAMetalLayer"))`,
		"foundation.Send1(l.id, selSetTitle, uintptr(foundation.NewString(title).ID()))",
		"return foundation.StringFromID(foundation.Send0(l.id, selTitle)).GoString()",
		"foundation.Send1(l.id, selSetLayer, uintptr(layer.ID()))",
		"return foundation.SendBool(l.id, selHasUnifiedMemory)",
		"return int(foundation.Send0(d.id, selWidth))",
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

func TestGenObjCSelectorColonMismatchErrors(t *testing.T) {
	tmp := t.TempDir()
	specSrc := `//go:build ignore

package bad

type Foo interface {
	//genobjc:sel setValue:forKey:
	SetValue(v int)
}
`
	if err := os.WriteFile(filepath.Join(tmp, "objc_spec.go"), []byte(specSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := run(config{pkgDir: tmp, specFile: "objc_spec.go", outFile: "out.go"})
	if err == nil || !strings.Contains(err.Error(), "expects 2 argument(s)") {
		t.Fatalf("expected selector colon mismatch error, got %v", err)
	}
}
