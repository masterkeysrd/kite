package osdrive

import (
	"errors"
	"testing"
)

func TestNativePositions(t *testing.T) {
	for _, tc := range []struct {
		key  Code
		scan uint16
		name string
	}{
		{key: '!', scan: 2, name: "AE01"},
		{key: 'a', scan: 0x1e, name: "AC01"},
		{key: '?', scan: 0x35, name: "AB10"},
		{key: RightControl, scan: extendedScan | 0x1d, name: "RCTL"},
		{key: ArrowRight, scan: extendedScan | 0x4d, name: "RGHT"},
		{key: F12, scan: 0x58, name: "FK12"},
	} {
		id, _, ok := physical(tc.key)
		if got := positions[id]; !ok || got.scan != tc.scan || got.name != tc.name {
			t.Errorf("%v: %+v", tc, got)
		}
	}
	for code := Code(' '); code <= '~'; code++ {
		checkPosition(t, code)
	}
	for _, code := range namedKeys {
		checkPosition(t, code)
	}
	mods := modifierPositions(Control | Super)
	if len(mods) != 2 || mods[0].name != "LCTL" || mods[1].name != "LWIN" {
		t.Errorf("modifiers: %+v", mods)
	}
}

func checkPosition(t *testing.T, code Code) {
	t.Helper()
	id, _, ok := physical(code)
	if p := positions[id]; !ok || p.name == "" || p.scan == 0 {
		t.Errorf("missing position %d", code)
	}
}

func TestXKeymap(t *testing.T) {
	names := [][4]byte{{}, {'U', 'P'}, {'A', 'D', '0', '1'}}
	if keys := xKeyNames(names); keys["UP"] != 1 || keys["AD01"] != 2 {
		t.Errorf("names: %v", keys)
	}
	for r, want := range map[rune]uintptr{'日': 0x10065e5, 'A': 'A', '\n': 0xff0d} {
		if got := unicodeSymbol(r); got != want {
			t.Errorf("%q: %x", r, got)
		}
	}
	for delta, want := range map[int]int{-80: -2, 0: 0, 10: 1} {
		if wheelSteps(delta, Pixels) != want || wheelSteps(delta, Lines) != delta {
			t.Errorf("wheel: %d", delta)
		}
	}
}

func TestMappedSymbol(t *testing.T) {
	rows := map[uint8][2]uintptr{9: {'z', 'Z'}, 10: {'q', 'Q'}}
	lookup := func(key uint8, level int32) uintptr { return rows[key][level] }
	for _, tc := range []struct {
		symbol uintptr
		key    uint32
		mod    Mod
	}{
		{symbol: 'z', key: 9},
		{symbol: 'Q', key: 10, mod: Shift},
		{symbol: '日'},
		{},
	} {
		key, mod := mappedSymbol(8, 10, tc.symbol, lookup)
		if key != tc.key || mod != tc.mod {
			t.Errorf("%+v: key %v, mod %v", tc, key, mod)
		}
	}
}

func TestKeyboardLayouts(t *testing.T) {
	const (
		us = 0x04090409
		jp = 0x04110411
	)
	for _, tc := range []struct {
		want     InputSource
		selected uintptr
		err      error
	}{
		{want: InputSource{Kind: Japanese}, selected: jp},
		{want: InputSource{ID: "04110411", Kind: Default}, selected: jp},
		{want: InputSource{Kind: Korean}, selected: us, err: ErrNotFound},
	} {
		active := uintptr(us)
		r := layoutRuntime{
			list:    func() []uintptr { return []uintptr{us, jp} },
			current: func() (uintptr, error) { return active, nil },
			activate: func(id uintptr) error {
				active = id

				return nil
			},
		}
		all, err := r.sources(InputSource{})
		if err != nil || len(all) != 2 || all[0].Kind != Default || all[1].Kind != Japanese {
			t.Fatalf("layouts: %+v, %v", all, err)
		}
		restore, err := r.restore()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := r.sources(tc.want); !errors.Is(err, tc.err) || active != tc.selected {
			t.Errorf("%+v: selected %x: %v", tc, active, err)
		}
		if err := restore(); err != nil || active != us {
			t.Errorf("restore %x: %v", active, err)
		}
	}
}
