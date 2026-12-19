package osdrive

import (
	"image"
	"runtime"
	"sync"
	"unsafe"

	win "golang.org/x/sys/windows"
)

type winRect struct{ left, top, right, bottom int32 }

type monitorInfo struct {
	size         uint32
	bounds, work winRect
	flags        uint32
}

var (
	dpiContext       = user.NewProc("SetThreadDpiAwarenessContext")
	monitorDPI       = win.NewLazySystemDLL("shcore.dll").NewProc("GetDpiForMonitor")
	dwmAttribute     = win.NewLazySystemDLL("dwmapi.dll").NewProc("DwmGetWindowAttribute")
	getRect          = user.NewProc("GetWindowRect")
	getTitle         = user.NewProc("GetWindowTextW")
	visible          = user.NewProc("IsWindowVisible")
	iconic           = user.NewProc("IsIconic")
	foregroundWindow = user.NewProc("SetForegroundWindow")
	enumMu           sync.Mutex
	enumerated       []uintptr
	windowCallback   = win.NewCallback(func(hwnd, _ uintptr) uintptr {
		enumerated = append(enumerated, hwnd)

		return 1
	})
	monitorCallback = win.NewCallback(func(handle, _, _, _ uintptr) uintptr {
		enumerated = append(enumerated, handle)

		return 1
	})
)

// DPI virtualization is thread-local; never change the host's process policy.
func physicalThread() func() {
	const perMonitorV2 = ^uintptr(3) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 (-4).
	runtime.LockOSThread()
	var old uintptr
	if dpiContext.Find() == nil {
		old, _, _ = dpiContext.Call(perMonitorV2)
	}

	return func() {
		if old != 0 {
			dpiContext.Call(old)
		}
		runtime.UnlockOSThread()
	}
}

// Reuse two synchronous callbacks: Win32 callback slots are never reclaimed.
func enumerate(proc *win.LazyProc, args ...uintptr) ([]uintptr, error) {
	enumMu.Lock()
	defer enumMu.Unlock()
	enumerated = nil
	if ok, _, err := proc.Call(args...); ok == 0 {
		return nil, err
	}

	return enumerated, nil
}

func (r winRect) pixels() image.Rectangle {
	return image.Rect(int(r.left), int(r.top), int(r.right), int(r.bottom))
}

func winDesktop() (desktop, error) {
	ids, err := enumerate(user.NewProc("EnumDisplayMonitors"), 0, 0, monitorCallback, 0)
	if err != nil {
		return desktop{}, err
	}
	var monitors []monitor
	for _, id := range ids {
		var info monitorInfo
		info.size = uint32(unsafe.Sizeof(info))
		ok, _, _ := user.NewProc("GetMonitorInfoW").Call(id, uintptr(unsafe.Pointer(&info)))
		if ok == 0 {
			continue
		}
		const primary = 1 // MONITORINFOF_PRIMARY
		monitors = append(monitors, monitor{
			id:     DisplayID(id),
			pixels: info.bounds.pixels(),
			scale:  effectiveScale(id),
			main:   info.flags&primary != 0,
		})
	}

	return newDesktop(monitors)
}

func effectiveScale(id uintptr) float64 {
	if monitorDPI.Find() == nil {
		var x, y uint32
		status, _, _ := monitorDPI.Call(
			id,
			0,
			uintptr(unsafe.Pointer(&x)),
			uintptr(unsafe.Pointer(&y)),
		)
		if status == 0 && x > 0 {
			return float64(x) / baselineDPI
		}
	}

	return 1
}

func displays() ([]Display, error) {
	defer physicalThread()()
	d, err := winDesktop()

	return d.displays(), err
}

func windows(opts WindowOptions) ([]Window, error) {
	defer physicalThread()()
	d, err := winDesktop()
	if err != nil {
		return nil, err
	}
	ids, err := enumerate(user.NewProc("EnumWindows"), windowCallback, 0)
	if err != nil {
		return nil, err
	}

	return d.list(ids, opts, winWindow), nil
}

func winBounds(hwnd uintptr) (image.Rectangle, image.Rectangle) {
	const extendedBounds = 9 // DWMWA_EXTENDED_FRAME_BOUNDS excludes invisible resize margins.
	var outer, frame winRect
	if ok, _, _ := getRect.Call(hwnd, uintptr(unsafe.Pointer(&outer))); ok == 0 {
		return image.Rectangle{}, image.Rectangle{}
	}
	status, _, _ := dwmAttribute.Call(
		hwnd,
		extendedBounds,
		uintptr(unsafe.Pointer(&frame)),
		unsafe.Sizeof(frame),
	)
	if status != 0 || frame.pixels().Empty() {
		frame = outer
	}

	return frame.pixels().Intersect(outer.pixels()), outer.pixels()
}

func winWindow(hwnd uintptr) nativeWindow {
	const (
		cloaked    = 14   // DWMWA_CLOAKED also catches inactive virtual desktops.
		titleLimit = 1024 // Bound allocations during whole-desktop enumeration.
	)
	var cloak uint32
	dwmAttribute.Call(hwnd, cloaked, uintptr(unsafe.Pointer(&cloak)), unsafe.Sizeof(cloak))
	shown, _, _ := visible.Call(hwnd)
	minimized, _, _ := iconic.Call(hwnd)
	var title [titleLimit]uint16
	getTitle.Call(hwnd, uintptr(unsafe.Pointer(&title[0])), titleLimit)
	bounds, _ := winBounds(hwnd)
	app, _ := processImage(hwnd)

	return nativeWindow{
		id:     WindowID(hwnd),
		owner:  app,
		title:  win.UTF16ToString(title[:]),
		pixels: bounds,
		hidden: shown == 0 || minimized != 0 || cloak != 0,
	}
}

func focus(w Window) error {
	if _, err := w.refresh(); err != nil {
		return err
	}
	defer physicalThread()()
	hwnd := uintptr(w.ID)
	if minimized, _, _ := iconic.Call(hwnd); minimized != 0 {
		const restore = 9 // SW_RESTORE
		user.NewProc("ShowWindowAsync").Call(hwnd, restore)
	}
	if ok, _, _ := foregroundWindow.Call(hwnd); ok != 0 {
		return nil
	}

	front, _, _ := foreground.Call()
	thread, _, _ := windowThread.Call(front, 0)
	current := uintptr(win.GetCurrentThreadId())
	const messageBytes = 48 // MSG on Win64; PeekMessage creates the caller's input queue.
	var message [messageBytes]byte
	user.NewProc("PeekMessageW").Call(uintptr(unsafe.Pointer(&message)), 0, 0, 0, 0)
	attach := user.NewProc("AttachThreadInput")
	if thread != 0 && thread != current {
		if ok, _, _ := attach.Call(current, thread, 1); ok != 0 {
			defer attach.Call(current, thread, 0)
		}
	}
	if ok, _, _ := foregroundWindow.Call(hwnd); ok == 0 {
		return ErrPermission
	}

	return nil
}
