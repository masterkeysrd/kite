package osdrive

import (
	"fmt"
	"path/filepath"
	"unsafe"

	win "golang.org/x/sys/windows"
)

var (
	user         = win.NewLazySystemDLL("user32.dll")
	foreground   = user.NewProc("GetForegroundWindow")
	windowThread = user.NewProc("GetWindowThreadProcessId")
)

// Check reports whether the input desktop is the interactive desktop.
func Check() Permissions {
	const (
		readObjects  = 0x0001 // DESKTOP_READOBJECTS
		objectName   = 2      // UOI_NAME
		nameCapacity = 256    // Desktop names are shorter than MAX_PATH.
	)
	p := Permissions{Accessibility: true, ScreenRecording: true}
	d, _, _ := user.NewProc("OpenInputDesktop").Call(0, 0, readObjects)
	if d == 0 {
		return p
	}
	defer user.NewProc("CloseDesktop").Call(d)

	var name [nameCapacity]uint16
	var used uint32
	ok, _, _ := user.NewProc("GetUserObjectInformationW").Call(
		d,
		objectName,
		uintptr(unsafe.Pointer(&name[0])),
		unsafe.Sizeof(name),
		uintptr(unsafe.Pointer(&used)),
	)
	p.Unlocked = ok != 0 && win.UTF16ToString(name[:]) == "Default"

	return p
}

// Request reports locked and secure desktops without prompting.
func Request() (Permissions, error) {
	p := Check()
	if !p.Unlocked {
		return p, fmt.Errorf("locked or secure input desktop: %w", ErrPermission)
	}

	return p, nil
}

func processImage(hwnd uintptr) (App, error) {
	var pid uint32
	thread, _, _ := windowThread.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if hwnd == 0 || thread == 0 || pid == 0 {
		return App{}, ErrNotFound
	}
	app := App{PID: int(pid)}
	process, err := win.OpenProcess(win.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return app, fmt.Errorf("process %d: %w: %w", pid, ErrPermission, err)
	}
	defer win.CloseHandle(process)

	const maxPath = 32768 // Extended UTF-16 Win32 paths.
	buf := make([]uint16, maxPath)
	size := uint32(len(buf))
	if err := win.QueryFullProcessImageName(process, 0, &buf[0], &size); err != nil {
		return app, err
	}
	app.Name = filepath.Base(win.UTF16ToString(buf[:size]))

	return app, nil
}

func frontmost() (App, error) {
	if _, err := Request(); err != nil {
		return App{}, err
	}

	return verifiedOwner(func() uintptr {
		hwnd, _, _ := foreground.Call()

		return hwnd
	}, processImage)
}

// Frontmost permits only the verified foreground process.
func (g ProcessGuard) Frontmost() (bool, error) {
	app, err := frontmost()

	return err == nil && g > 0 && app.PID == int(g), err
}

func read(Window, ReadOptions) (*Tree, error) { return nil, ErrUnsupported }
