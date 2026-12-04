package testutil

import (
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/core/key"
)

func TestTerminalKey(t *testing.T) {
	for _, tc := range []struct {
		name string
		code rune
		text string
	}{
		{"Left", key.KeyLeft, ""},
		{"RIGHT", key.KeyRight, ""},
		{"up", key.KeyUp, ""},
		{"down", key.KeyDown, ""},
		{"home", key.KeyHome, ""},
		{"end", key.KeyEnd, ""},
		{"backspace", key.KeyBackspace, ""},
		{"delete", key.KeyDelete, ""},
		{"enter", key.KeyEnter, ""},
		{"tab", key.KeyTab, ""},
		{"esc", key.KeyEscape, ""},
		{"Escape", key.KeyEscape, ""},
		{"space", key.KeySpace, ""},
		{" ", ' ', " "},
		{"A", 'A', "A"},
		{"Unsupported", 'U', "Unsupported"},
		{"É", 0xc3, "É"},
		{" Left", ' ', " Left"},
		{"", 0, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want := key.Key{Code: tc.code, Text: tc.text, Mod: key.ModCtrl | key.ModShift}
			if got := TerminalKey(tc.name, key.ModCtrl, key.ModShift); got != want {
				t.Errorf("TerminalKey(%q) = %#v; want %#v", tc.name, got, want)
			}
		})
	}
}

func TestPlay(t *testing.T) {
	literal := []key.Key{{Code: 'A', Text: "A"}, {Code: '界', Text: "界"}}
	partial := []key.Key{{Code: '<', Text: "<"}, {Code: 'X', Text: "X"}}
	for _, tc := range []struct {
		action            string
		desktop, terminal []key.Key
		desktopErr        string
	}{
		{action: ""},
		{action: "A界", desktop: literal, terminal: literal},
		{action: "<X", desktop: partial, terminal: partial},
		{
			action:   "<Ctrl+Shift+LEFT>",
			desktop:  []key.Key{{Code: key.KeyLeft, Mod: key.ModCtrl | key.ModShift}},
			terminal: []key.Key{{Code: key.KeyLeft, Mod: key.ModCtrl | key.ModShift}},
		},
		{
			action:   "<Cmd+A>",
			desktop:  []key.Key{{Code: 'a', Mod: key.ModSuper}},
			terminal: []key.Key{{Code: 'A', Text: "A", Mod: key.ModMeta}},
		},
		{
			action:   "<Alt+Meta+É>",
			desktop:  []key.Key{{Code: 'é', Mod: key.ModAlt | key.ModMeta}},
			terminal: []key.Key{{Code: 0xc3, Text: "É", Mod: key.ModAlt | key.ModMeta}},
		},
		{
			action: "< Control +Option+super+Enter>",
			terminal: []key.Key{{
				Code: key.KeyEnter,
				Mod:  key.ModCtrl | key.ModAlt | key.ModMeta,
			}},
			desktopErr: `unknown modifier " control "`,
		},
		{
			action:     "<Command+Tab>",
			terminal:   []key.Key{{Code: key.KeyTab, Mod: key.ModMeta}},
			desktopErr: `unknown modifier "command"`,
		},
		{
			action:     "<Unknown+Ctrl+z>",
			terminal:   []key.Key{{Code: 'z', Text: "z", Mod: key.ModCtrl}},
			desktopErr: `unknown modifier "unknown"`,
		},
		{
			action:     "<Escape>",
			terminal:   []key.Key{{Code: key.KeyEscape}},
			desktopErr: `unknown key "escape"`,
		},
		{
			action:     "<Missing>",
			terminal:   []key.Key{{Code: 'M', Text: "Missing"}},
			desktopErr: `unknown key "missing"`,
		},
		{
			action:     "<>",
			terminal:   []key.Key{{}},
			desktopErr: `unknown key ""`,
		},
	} {
		t.Run(tc.action, func(t *testing.T) {
			var got []key.Key
			send := func(k key.Key) {
				got = append(got, k)
			}

			err := PlayDesktop(tc.action, send)
			wantErr := tc.desktopErr != ""
			if (err != nil) != wantErr || (err != nil && err.Error() != tc.desktopErr) {
				t.Errorf("desktop error = %v; want %q", err, tc.desktopErr)
			}
			if !slices.Equal(got, tc.desktop) {
				t.Errorf("desktop keys = %#v; want %#v", got, tc.desktop)
			}
			got = nil
			PlayTerminal(tc.action, send)
			if !slices.Equal(got, tc.terminal) {
				t.Errorf("terminal keys = %#v; want %#v", got, tc.terminal)
			}
		})
	}
}
