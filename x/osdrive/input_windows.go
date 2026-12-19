package osdrive

import (
	"fmt"
	"image"
	"slices"
	"unicode/utf16"
	"unsafe"
)

// The pointer-aligned MOUSEINPUT member determines INPUT's union size.
type winInput struct {
	kind    uint32
	payload mouseInput
}

type mouseInput struct {
	x, y              int32
	data, flags, time uint32
	extra             uintptr
}

type keyInput struct {
	virtual, scan uint16
	flags, time   uint32
	extra         uintptr
}

var (
	sendInput  = user.NewProc("SendInput")
	getLayout  = user.NewProc("GetKeyboardLayout")
	getLayouts = user.NewProc("GetKeyboardLayoutList")
)

func open(g Guard) (*Session, error) {
	if _, err := Request(); err != nil {
		return nil, err
	}
	hwnd, _, _ := foreground.Call()
	r := keyboardLayouts(hwnd)
	restore, err := r.restore()
	if err != nil {
		return nil, err
	}

	return &Session{
		guard:   g,
		send:    sendWin,
		restore: restore,
		choose: func(src InputSource) error {
			if current, _, _ := foreground.Call(); current != hwnd {
				return ErrNotFound
			}
			_, err := r.sources(src)

			return err
		},
	}, nil
}

func sources(want InputSource) ([]InputSource, error) {
	hwnd, _, _ := foreground.Call()

	return keyboardLayouts(hwnd).sources(want)
}

func keyboardLayouts(hwnd uintptr) layoutRuntime {
	originalThread, _, _ := windowThread.Call(hwnd, 0)
	current := func() (uintptr, error) {
		thread, _, _ := windowThread.Call(hwnd, 0)
		if thread == 0 || thread != originalThread {
			return 0, ErrNotFound
		}
		id, _, _ := getLayout.Call(thread)
		if id == 0 {
			return 0, ErrNotFound
		}

		return id, nil
	}

	return layoutRuntime{
		list:    installedLayouts,
		current: current,
		activate: func(id uintptr) error {
			if got, err := current(); err != nil || got == id {
				return err
			}
			const (
				requestChange = 0x50 // WM_INPUTLANGCHANGEREQUEST targets the owner thread.
				abortHung     = 2    // SMTO_ABORTIFHUNG
				waitMS        = 1000 // Bound calls to an unresponsive foreground app.
			)
			ok, _, _ := user.NewProc("SendMessageTimeoutW").Call(
				hwnd,
				requestChange,
				0,
				id,
				abortHung,
				waitMS,
				0,
			)
			if ok == 0 {
				return ErrPermission
			}
			if got, err := current(); err != nil || got != id {
				return ErrNotFound
			}

			return nil
		},
	}
}

func installedLayouts() []uintptr {
	count, _, _ := getLayouts.Call(0, 0)
	if count == 0 {
		return nil
	}
	list := make([]uintptr, count)
	n, _, _ := getLayouts.Call(count, uintptr(unsafe.Pointer(&list[0])))

	return list[:n]
}

func sendWin(e event) error {
	var inputs []winInput
	mods := modifierPositions(e.mod)
	if e.action != Up {
		for _, p := range mods {
			inputs = append(inputs, winKey(p.scan, Down))
		}
	}

	switch {
	case e.mouse != nil:
		mouse, err := winMouse(*e.mouse)
		if err != nil {
			return err
		}
		inputs = append(inputs, mouse)
	case e.scroll != nil:
		inputs = append(inputs, winWheel(*e.scroll)...)
	case e.literal != "":
		for _, unit := range utf16.Encode([]rune(e.literal)) {
			inputs = append(inputs, winKeyboard(unit, unicodeFlag, e.action))
		}
	default:
		inputs = append(inputs, winKey(positions[e.code].scan, e.action))
	}

	if e.action != Down {
		for _, p := range slices.Backward(mods) {
			inputs = append(inputs, winKey(p.scan, Up))
		}
	}
	if len(inputs) == 0 {
		return nil
	}
	n, _, err := sendInput.Call(
		uintptr(len(inputs)),
		uintptr(unsafe.Pointer(&inputs[0])),
		unsafe.Sizeof(inputs[0]),
	)
	if n != uintptr(len(inputs)) {
		return fmt.Errorf("SendInput (check UIPI): %w: %w", ErrPermission, err)
	}

	return nil
}

const unicodeFlag = 4 // KEYEVENTF_UNICODE

func winKey(scan uint16, a KeyAction) winInput {
	const (
		scanFlag = 8 // KEYEVENTF_SCANCODE
		extended = 1 // KEYEVENTF_EXTENDEDKEY
	)
	flags := uint32(scanFlag)
	if scan&extendedScan != 0 {
		flags |= extended
	}

	return winKeyboard(scan&^extendedScan, flags, a)
}

func winKeyboard(scan uint16, flags uint32, a KeyAction) winInput {
	const (
		keyboard = 1 // INPUT_KEYBOARD
		release  = 2 // KEYEVENTF_KEYUP
	)
	if a == Up {
		flags |= release
	}
	input := winInput{kind: keyboard}
	*(*keyInput)(unsafe.Pointer(&input.payload)) = keyInput{scan: scan, flags: flags}

	return input
}

func winMouse(e MouseEvent) (winInput, error) {
	defer physicalThread()()
	d, err := winDesktop()
	if err != nil {
		return winInput{}, err
	}
	var virtual image.Rectangle
	for _, m := range d.monitors {
		virtual = virtual.Union(m.pixels)
	}
	hwnd, _, _ := foreground.Call()
	bounds, _ := winBounds(hwnd)
	p, err := d.pointer(e.Position, d.window(nativeWindow{pixels: bounds}).Display)
	if err != nil {
		return winInput{}, err
	}

	const (
		absoluteMove = 0x8000 | 0x4000 | 1 // ABSOLUTE | VIRTUALDESK | MOVE
		leftDown     = 2                   // MOUSEEVENTF_*DOWN; UP is the next bit.
		rightDown    = 8
		middleDown   = 32
	)
	flags := uint32(absoluteMove)
	if e.Action == MouseDown || e.Action == MouseUp {
		button := [...]uint32{leftDown, rightDown, middleDown}[e.Button]
		flags |= button << (e.Action - MouseDown)
	}

	return winInput{payload: mouseInput{
		x:     absoluteAxis(p.X-virtual.Min.X, virtual.Dx()),
		y:     absoluteAxis(p.Y-virtual.Min.Y, virtual.Dy()),
		flags: flags,
	}}, nil
}

func winWheel(e ScrollEvent) []winInput {
	const (
		vertical   = 0x0800 // MOUSEEVENTF_WHEEL
		horizontal = 0x1000 // MOUSEEVENTF_HWHEEL
		notch      = 120    // WHEEL_DELTA
	)
	unit := notch
	if e.Unit == Pixels {
		unit /= wheelPixels
	}
	var out []winInput
	for i, delta := range []int{e.DeltaY, -e.DeltaX} {
		if delta != 0 {
			flags := [...]uint32{vertical, horizontal}[i]
			data := uint32(delta * unit)
			out = append(out, winInput{payload: mouseInput{data: data, flags: flags}})
		}
	}

	return out
}
