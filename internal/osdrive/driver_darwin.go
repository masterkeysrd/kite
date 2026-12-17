package osdrive

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"sync"
	"unicode/utf16"
	"unsafe"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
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
	if err := load(); err != nil {
		return false, err
	}
	var serial uint64
	var pid int32
	if tis.front(&serial) != 0 || tis.pid(&serial, &pid) != 0 {
		return false, errors.New("osdrive: unknown frontmost process")
	}
	return pid > 0 && int(pid) == int(g), nil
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
	if m := e.mouse; m != nil {
		kinds := [...][3]uint32{
			Move: {5, 5, 5}, MouseDown: {1, 3, 25}, MouseUp: {2, 4, 26}, Drag: {6, 7, 27},
		}
		p := cgPoint{float64(m.Position.X), float64(m.Position.Y)}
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
		cg.field(ref, 1, 1)
	}
	var flags uint64
	for i, mod := range []key.Mod{key.ModShift, key.ModCtrl, key.ModAlt, key.ModSuper | key.ModMeta} {
		if e.mod&mod != 0 {
			flags |= 1 << (17 + i)
		}
	}
	cg.flags(ref, flags)
	cg.post(0, ref)
	return nil
}

func screenshot(r geom.Rect) (image.Image, error) {
	if cg.screenshot == nil {
		return nil, ErrUnsupported
	}
	if !cg.capture() {
		return nil, errors.New("osdrive: screen recording denied")
	}
	bounds := cgRect{
		float64(r.Origin.X), float64(r.Origin.Y),
		float64(r.Size.Width), float64(r.Size.Height),
	}
	ref := cg.screenshot(bounds, 1, 0, 0)
	if ref == 0 {
		return nil, errors.New("osdrive: screen capture failed")
	}
	defer cf.release(ref)
	w, h, stride := cg.width(ref), cg.height(ref), cg.stride(ref)
	if cg.bits(ref) != 32 || cg.info(ref)&0x7000 != 0x2000 || stride < w*4 {
		return nil, errors.New("osdrive: expected a 32-bit BGRA screen image")
	}
	data := cg.data(cg.provider(ref))
	if data == 0 {
		return nil, errors.New("osdrive: missing pixels")
	}
	defer cf.release(data)
	if cf.length(data) < stride*h {
		return nil, errors.New("osdrive: truncated image")
	}
	pixels := unsafe.Slice(cf.bytes(data), stride*h)
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		row := pixels[y*stride:]
		for x := range w {
			i := x * 4
			out := dst.Pix[y*dst.Stride+i:]
			out[0], out[1], out[2], out[3] = row[i+2], row[i+1], row[i], 255
		}
	}
	return dst, nil
}
