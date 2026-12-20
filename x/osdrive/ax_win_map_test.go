package osdrive

import (
	"errors"
	"image"
	"slices"
	"testing"
)

func TestUIARole(t *testing.T) {
	for _, tc := range []struct {
		controlType int32
		want        string
	}{
		{controlType: 50000, want: "Button"},
		{controlType: 50002, want: "CheckBox"},
		{controlType: 50004, want: "Edit"},
		{controlType: 50011, want: "MenuItem"},
		{controlType: 50020, want: "Text"},
		{controlType: 50025, want: "Custom"},
		{controlType: 50026, want: "Group"},
		{controlType: 50032, want: "Window"},
		{controlType: 50033, want: "Pane"},
		{controlType: 50037, want: "TitleBar"},
		{controlType: 50040, want: "AppBar"},
		{controlType: 49999, want: "Custom"},
		{controlType: 50041, want: "Custom"},
		{controlType: 0, want: "Custom"},
	} {
		if got := uiaRole(tc.controlType); got != tc.want {
			t.Errorf("control type %d: %q, want %q", tc.controlType, got, tc.want)
		}
	}
	if len(uiaRoles) != 50040-uiaControlTypeBase+1 {
		t.Errorf("role table has %d entries", len(uiaRoles))
	}
}

func TestUIAActions(t *testing.T) {
	for _, tc := range []struct {
		name string
		have []int32
		want []string
	}{
		{name: "none"},
		{name: "button", have: []int32{uiaInvokePattern}, want: []string{"Invoke"}},
		{
			name: "everything is reported in a fixed order",
			have: []int32{
				uiaScrollPattern,
				uiaExpandCollapsePattern,
				uiaSelectionItemPattern,
				uiaValuePattern,
				uiaTogglePattern,
				uiaInvokePattern,
			},
			want: []string{"Invoke", "Toggle", "SetValue", "Select", "ExpandCollapse", "Scroll"},
		},
		{name: "unprobed patterns are ignored", have: []int32{10014}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := uiaActions(func(id int32) bool { return slices.Contains(tc.have, id) })
			if !slices.Equal(got, tc.want) {
				t.Errorf("actions %v, want %v", got, tc.want)
			}
		})
	}
}

func TestUIAPasswordIsRedacted(t *testing.T) {
	source := func(uintptr, func(uintptr) bool) Node {
		return Node{Role: uiaRole(50004), Subrole: uiaSubrole(true), Value: "hunter2"}
	}

	tree := snapshot(1, ReadOptions{}, source)
	if tree.Root.Value != "" || tree.Root.Role != "edit" || tree.Root.Subrole != "securetextfield" {
		t.Errorf("password node leaked or lost its role: %+v", tree.Root)
	}

	plain := func(uintptr, func(uintptr) bool) Node {
		return Node{Role: uiaRole(50004), Subrole: uiaSubrole(false), Value: "visible"}
	}
	if got := snapshot(1, ReadOptions{}, plain).Root; got.Value != "visible" || got.Subrole != "" {
		t.Errorf("plain edit changed: %+v", got)
	}
}

func TestUIABounds(t *testing.T) {
	d := fakeDesktop(t)
	for _, tc := range []struct {
		name   string
		pixels image.Rectangle
		want   Rect
	}{
		{
			name:   "main monitor at scale one",
			pixels: image.Rect(1300, 10, 1500, 110),
			want:   Rect{Origin: Point{X: 100, Y: 10}, Size: Size{Width: 200, Height: 100}},
		},
		{
			name:   "scaled monitor left of the origin",
			pixels: image.Rect(0, 0, 300, 150),
			want:   Rect{Origin: Point{X: -800}, Size: Size{Width: 200, Height: 100}},
		},
	} {
		if got := uiaBounds(d, tc.pixels); got != tc.want {
			t.Errorf("%s: %+v, want %+v", tc.name, got, tc.want)
		}
	}
}

func TestDecodeBSTR(t *testing.T) {
	for _, tc := range []struct {
		name  string
		units []uint16
		want  string
	}{
		{name: "empty"},
		{name: "ascii", units: []uint16{'O', 'K'}, want: "OK"},
		{name: "surrogate pair", units: []uint16{0xd83d, 0xde00}, want: "\U0001F600"},
		{name: "lone surrogate", units: []uint16{0xd800}, want: "\uFFFD"},
	} {
		if got := decodeBSTR(tc.units); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestHRESULTError(t *testing.T) {
	for _, tc := range []struct {
		code uint32
		want error
	}{
		{code: hresultAccessDenied, want: ErrPermission},
		{code: hresultInvalidWindow, want: ErrNotFound},
		{code: hresultElementGone, want: ErrNotFound},
		{code: hresultNotEnabled, want: ErrNotFound},
		{code: hresultAutomationTimeout, want: ErrTimeout},
	} {
		if err := hresultError("op", tc.code); !errors.Is(err, tc.want) {
			t.Errorf("%#x: %v, want %v", tc.code, err, tc.want)
		}
	}

	err := hresultError("op", hresultChangedMode)
	if errors.Is(err, ErrPermission) || errors.Is(err, ErrNotFound) || err == nil {
		t.Errorf("unmapped code: %v", err)
	}
	if !failedHRESULT(hresultAccessDenied) || failedHRESULT(0) || failedHRESULT(1) {
		t.Error("failure bit misclassified")
	}
}
