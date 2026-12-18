package osdrive

import (
	"bytes"
	"errors"
	"fmt"
	"sync"
	"unicode/utf16"
)

type cgPoint struct{ X, Y float64 }
type cgRect struct{ X, Y, Width, Height float64 }

var (
	cg   graphics
	cf   foundation
	tis  carbon
	load = sync.OnceValue(func() error { return errors.Join(cf.load(), cg.load(), tis.load()) })
)

const utf8Encoding = 0x08000100

// Check reads macOS authorization without prompting for access.
func Check() Permissions {
	if load() != nil {
		return Permissions{}
	}
	p := Permissions{Accessibility: cg.trusted(), ScreenRecording: cg.capture()}
	dict := cg.session()
	if dict == 0 {
		return p
	}
	defer cf.release(dict)
	flag := func(name string) bool {
		k := cf.create(0, name, utf8Encoding)
		if k == 0 {
			return false
		}
		defer cf.release(k)
		v := cf.get(dict, k)

		return v != 0 && cf.boolean(v)
	}
	p.Unlocked = flag("kCGSSessionOnConsoleKey") && !flag("CGSSessionScreenIsLocked")

	return p
}

// Frontmost compares the foreground application PID with the launch PID.
func (g ProcessGuard) Frontmost() (bool, error) {
	app, err := Frontmost()

	return app.PID > 0 && app.PID == int(g), err
}

func open(g Guard) (*Session, error) {
	if err := load(); err != nil {
		return nil, err
	}
	original := tis.current()
	if original == 0 {
		return nil, errors.New("osdrive: missing current input source")
	}

	return &Session{guard: g, send: post, restore: func() error {
		defer cf.release(original)
		current := tis.current()
		if current != 0 {
			defer cf.release(current)
			if current == original {
				return nil
			}
		}

		return selectSource(original)
	}}, nil
}

func selectSource(ref uintptr) error {
	if status := tis.choose(ref); status != 0 {
		return fmt.Errorf("TISSelectInputSource: %d", status)
	}

	return nil
}

func sources(want InputSource) ([]InputSource, error) {
	if err := load(); err != nil {
		return nil, err
	}
	list := tis.list(0, false)
	if list == 0 {
		return nil, errors.New("osdrive: cannot list input sources")
	}
	defer cf.release(list)
	var result []InputSource
	for i := range cf.count(list) {
		ref := cf.at(list, i)
		category := tis.property(ref, tis.category)
		if category == 0 || !tis.equal(category, tis.keyboard) {
			continue
		}
		enabled := tis.property(ref, tis.selectable)
		if enabled == 0 || !cf.boolean(enabled) {
			continue
		}
		id := tis.property(ref, tis.id)
		var buf [1024]byte
		if id == 0 || !cf.read(id, &buf[0], len(buf), utf8Encoding) {
			continue
		}
		name := string(buf[:bytes.IndexByte(buf[:], 0)])
		if want.matches(name) {
			return nil, selectSource(ref)
		}
		result = append(result, source(name))
	}
	if want != (InputSource{}) {
		return nil, fmt.Errorf("osdrive: input source unavailable: %+v", want)
	}

	return result, nil
}

func post(e event) error {
	var ref uintptr
	if wheel := e.scroll; wheel != nil {
		const axes = 2     // Vertical and horizontal Quartz wheels.
		const lineUnit = 1 // Quartz uses zero for pixels.
		unit := uint32(lineUnit)
		if wheel.Unit == Pixels {
			unit = 0
		}
		ref = cg.wheel(0, unit, axes, int32(wheel.DeltaY), int32(wheel.DeltaX), 0)
	} else if m := e.mouse; m != nil {
		kinds := [...][3]uint32{
			Move: {5, 5, 5}, MouseDown: {1, 3, 25}, MouseUp: {2, 4, 26}, Drag: {6, 7, 27},
		}
		p := cgPoint(m.Position)
		ref = cg.mouse(0, kinds[m.Action][m.Button], p, uint32(m.Button))
	} else {
		ref = cg.keyboard(0, e.code, e.action == Down)
	}
	if ref == 0 {
		return errors.New("osdrive: event creation failed")
	}
	defer cf.release(ref)
	if e.literal != "" {
		text := utf16.Encode([]rune(e.literal))
		cg.unicode(ref, len(text), &text[0])
	}
	if e.mouse != nil && (e.mouse.Action == MouseDown || e.mouse.Action == MouseUp) {
		const clickState = 1 // kCGMouseEventClickState
		cg.field(ref, clickState, int64(e.mouse.Count))
	}
	var flags uint64
	for i, mod := range []Mod{Shift, Control, Option, Command} {
		if e.mod&mod != 0 {
			flags |= 1 << (17 + i)
		}
	}
	cg.flags(ref, flags)
	cg.post(0, ref)

	return nil
}
