package osdrive

import (
	"fmt"
	"math"
	"strings"
)

const (
	extendedScan = 0x100 // Set-1 E0 prefix, separate from the scan byte.
	wheelPixels  = 40    // Approximate a discrete wheel notch for pixel requests.
)

type position struct {
	scan uint16
	name string
}

type layoutRuntime struct {
	list     func() []uintptr
	current  func() (uintptr, error)
	activate func(uintptr) error
	describe func(uintptr) InputSource // Optional; layoutSource when nil.
}

var positions = keyPositions()

// Index both PC set-1 codes and XKB physical names by Session's position ID.
func keyPositions() map[uint16]position {
	out := make(map[uint16]position)
	add := func(code Code, scan uint16, name string) {
		index, _, ok := physical(code)
		if ok {
			out[index] = position{scan: scan, name: name}
		}
	}
	for _, row := range []struct {
		keys, prefix string
		first        uint16
	}{
		{keys: "1234567890-=", prefix: "AE", first: 0x02},
		{keys: "qwertyuiop[]", prefix: "AD", first: 0x10},
		{keys: "asdfghjkl;'", prefix: "AC", first: 0x1e},
		{keys: "zxcvbnm,./", prefix: "AB", first: 0x2c},
	} {
		for i, key := range row.keys {
			add(Code(key), row.first+uint16(i), fmt.Sprintf("%s%02d", row.prefix, i+1))
		}
	}

	for code, p := range map[Code]position{
		Escape:       {scan: 0x01, name: "ESC"},
		Backspace:    {scan: 0x0e, name: "BKSP"},
		Tab:          {scan: 0x0f, name: "TAB"},
		Enter:        {scan: 0x1c, name: "RTRN"},
		LeftControl:  {scan: 0x1d, name: "LCTL"},
		RightControl: {scan: 0x11d, name: "RCTL"},
		'`':          {scan: 0x29, name: "TLDE"},
		LeftShift:    {scan: 0x2a, name: "LFSH"},
		'\\':         {scan: 0x2b, name: "BKSL"},
		RightShift:   {scan: 0x36, name: "RTSH"},
		LeftOption:   {scan: 0x38, name: "LALT"},
		RightOption:  {scan: 0x138, name: "RALT"},
		Space:        {scan: 0x39, name: "SPCE"},
		Home:         {scan: 0x147, name: "HOME"},
		ArrowUp:      {scan: 0x148, name: "UP"},
		PageUp:       {scan: 0x149, name: "PGUP"},
		ArrowLeft:    {scan: 0x14b, name: "LEFT"},
		ArrowRight:   {scan: 0x14d, name: "RGHT"},
		End:          {scan: 0x14f, name: "END"},
		ArrowDown:    {scan: 0x150, name: "DOWN"},
		PageDown:     {scan: 0x151, name: "PGDN"},
		Delete:       {scan: 0x153, name: "DELE"},
		LeftCommand:  {scan: 0x15b, name: "LWIN"},
		RightCommand: {scan: 0x15c, name: "RWIN"},
	} {
		add(code, p.scan, p.name)
	}
	keys := []uint16{0x3b, 0x3c, 0x3d, 0x3e, 0x3f, 0x40, 0x41, 0x42, 0x43, 0x44, 0x57, 0x58}
	for i, scan := range keys {
		add(F1-Code(i), scan, fmt.Sprintf("FK%02d", i+1))
	}

	return out
}

func modifierPositions(mod Mod) []position {
	var out []position
	for i, code := range []Code{LeftShift, LeftControl, LeftOption, LeftCommand} {
		if mod&(1<<i) != 0 {
			index, _, _ := physical(code)
			out = append(out, positions[index])
		}
	}

	return out
}

func xKeyNames(names [][4]byte) map[string]uint32 {
	out := make(map[string]uint32)
	for i, name := range names {
		key := strings.TrimRight(string(name[:]), "\x00 ")
		if key != "" {
			out[key] = uint32(i)
		}
	}

	return out
}

func mappedSymbol(
	first, last int,
	symbol uintptr,
	lookup func(uint8, int32) uintptr,
) (uint32, Mod) {
	if symbol == 0 {
		return 0, 0
	}
	for key := first; key <= last; key++ {
		for level, mod := range []Mod{0, Shift} {
			if lookup(uint8(key), int32(level)) == symbol {
				return uint32(key), mod
			}
		}
	}

	return 0, 0
}

func unicodeSymbol(r rune) uintptr {
	const (
		unicodeBase = 0x01000000 // X11 Unicode keysym prefix outside Latin-1.
		returnKey   = 0xff0d
		tabKey      = 0xff09
	)
	switch r {
	case '\r', '\n':
		return returnKey
	case '\t':
		return tabKey
	}
	if r <= math.MaxUint8 {
		return uintptr(r)
	}

	return unicodeBase | uintptr(r)
}

func wheelSteps(delta int, unit ScrollUnit) int {
	if unit == Lines || delta == 0 {
		return delta
	}
	if delta < 0 {
		return min(-1, delta/wheelPixels)
	}

	return max(1, delta/wheelPixels)
}

func layoutSource(handle uintptr) InputSource {
	const (
		us    = 0x0409 // Low word of HKL is a Windows language identifier.
		japan = 0x0411
		china = 0x0804
		korea = 0x0412
	)
	s := InputSource{ID: fmt.Sprintf("%08X", uint32(handle))}
	switch uint16(handle) {
	case us:
		s.Kind = Default
	case japan:
		s.Kind = Japanese
	case china:
		s.Kind = Pinyin
	case korea:
		s.Kind = Korean
	}

	return s
}

func (r layoutRuntime) source(id uintptr) InputSource {
	if r.describe != nil {
		return r.describe(id)
	}

	return layoutSource(id)
}

func (r layoutRuntime) sources(want InputSource) ([]InputSource, error) {
	var all []InputSource
	for _, id := range r.list() {
		s := r.source(id)
		if want.ID == s.ID || want.ID == "" && want.Kind != Current && want.Kind == s.Kind {
			return nil, r.activate(id)
		}
		all = append(all, s)
	}
	if want != (InputSource{}) || len(all) == 0 {
		return nil, fmt.Errorf("keyboard layout %+v: %w", want, ErrNotFound)
	}

	return all, nil
}

func (r layoutRuntime) restore() (func() error, error) {
	original, err := r.current()
	if err != nil {
		return nil, err
	}

	return func() error {
		current, err := r.current()
		if err != nil || current == original {
			return err
		}

		return r.activate(original)
	}, nil
}
