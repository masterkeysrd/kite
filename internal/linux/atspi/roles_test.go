package atspi

import (
	"testing"

	"github.com/masterkeysrd/kite/core/a11y"
)

func TestRoleOf(t *testing.T) {
	tests := []struct {
		role string
		want Role
		name string
	}{
		{"button", 43, "push button"},
		{"checkbox", 7, "check box"},
		{"radio", 44, "radio button"},
		{"textbox", 61, "text"},
		{"password", 40, "password text"},
		{"label", 29, "label"},
		{"generic", 39, "panel"},
		{"", 39, "panel"},
		{"list", 31, "list"},
		{"listitem", 32, "list item"},
		{"table", 55, "table"},
		{"row", 90, "table row"},
		{"cell", 56, "table cell"},
		{"columnheader", 10, "column header"},
		{"tablist", 38, "page tab list"},
		{"tab", 37, "page tab"},
		{"menu", 33, "menu"},
		{"menuitem", 35, "menu item"},
		{"menubar", 34, "menu bar"},
		{"dialog", 16, "dialog"},
		{"progressbar", 42, "progress bar"},
		{"slider", 51, "slider"},
		{"link", 88, "link"},
		{"img", 27, "image"},
		{"combobox", 11, "combo box"},
		{"toolbar", 63, "tool bar"},
		{"tooltip", 64, "tool tip"},
		{"heading", 83, "heading"},
		{"separator", 50, "separator"},
		{"document", 82, "document frame"},
		{"frame", 23, "frame"},
		{"mystery", 67, "unknown"},
	}

	for _, tt := range tests {
		t.Run(tt.role, func(t *testing.T) {
			got := RoleOf(tt.role)
			if got != tt.want {
				t.Fatalf("RoleOf(%q) = %d, want %d", tt.role, got, tt.want)
			}

			if got.Name() != tt.name {
				t.Fatalf("Name() = %q, want %q", got.Name(), tt.name)
			}
		})
	}
}

func TestStatesOf(t *testing.T) {
	tests := []struct {
		name string
		role string
		mask a11y.StateMask
		has  []State
		not  []State
	}{
		{
			name: "plain node",
			has:  []State{StateVisible, StateShowing, StateEnabled, StateSensitive},
			not:  []State{StateFocused, StateEditable},
		},
		{
			name: "disabled",
			mask: a11y.StateDisabled,
			has:  []State{StateVisible, StateShowing},
			not:  []State{StateEnabled, StateSensitive},
		},
		{
			name: "focused checked",
			mask: a11y.StateFocused | a11y.StateFocusable | a11y.StateChecked,
			has:  []State{StateFocused, StateFocusable, StateChecked},
		},
		{
			name: "mixed",
			mask: a11y.StateMixed,
			has:  []State{StateIndeterminate},
			not:  []State{StateChecked},
		},
		{
			name: "expanded",
			mask: a11y.StateExpanded,
			has:  []State{StateExpandable, StateExpanded},
			not:  []State{StateCollapsed},
		},
		{
			name: "collapsed",
			mask: a11y.StateCollapsed,
			has:  []State{StateExpandable, StateCollapsed},
			not:  []State{StateExpanded},
		},
		{
			name: "selected pressed modal",
			mask: a11y.StateSelected | a11y.StatePressed | a11y.StateModal,
			has:  []State{StateSelectable, StateSelected, StatePressed, StateModal},
		},
		{
			name: "form flags",
			mask: a11y.StateRequired | a11y.StateInvalid | a11y.StateBusy |
				a11y.StateMultiselectable,
			has: []State{StateRequired, StateInvalidEntry, StateBusy, StateMultiselectable},
		},
		{
			name: "single line text",
			role: "textbox",
			has:  []State{StateEditable, StateSingleLine},
			not:  []State{StateMultiLine},
		},
		{
			name: "multi line read-only text",
			role: "textbox",
			mask: a11y.StateMultiline | a11y.StateReadOnly,
			has:  []State{StateMultiLine},
			not:  []State{StateEditable, StateSingleLine},
		},
		{
			name: "button is never editable",
			role: "button",
			not:  []State{StateEditable, StateSingleLine},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bits := StatesOf(tt.role, tt.mask)

			for _, state := range tt.has {
				if !bits.Has(state) {
					t.Errorf("state %d missing from %v", state, bits)
				}
			}

			for _, state := range tt.not {
				if bits.Has(state) {
					t.Errorf("state %d unexpectedly set in %v", state, bits)
				}
			}
		})
	}
}

func TestStateBitsEncoding(t *testing.T) {
	var bits StateBits

	bits.Set(StateEnabled)
	bits.Set(StateIndeterminate)
	bits.Set(StateInvalidEntry)

	want := StateBits{1 << StateEnabled, 1<<(StateIndeterminate-32) | 1<<(StateInvalidEntry-32)}
	if bits != want {
		t.Fatalf("bits = %#v, want %#v", bits, want)
	}
}
