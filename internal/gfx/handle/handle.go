package handle

// Surface is the native drawing target of one platform window. The set of
// kinds is closed: only this package implements it.
type Surface interface {
	isSurface()
}

// MetalLayer is a CAMetalLayer, used by Metal and by Vulkan on macOS.
type MetalLayer struct {
	// Layer is the CAMetalLayer pointer.
	Layer uintptr
}

// HWND is a Win32 window.
type HWND struct {
	// Window is the HWND value.
	Window uintptr
}

// Wayland is a wl_surface together with the wl_display it belongs to.
type Wayland struct {
	// Display is the wl_display pointer.
	Display uintptr
	// Surface is the wl_surface pointer.
	Surface uintptr
}

// Xlib is an X11 window together with its Xlib display connection.
type Xlib struct {
	// Display is the Xlib Display pointer.
	Display uintptr
	// Window is the X11 window XID.
	Window uintptr
}

func (MetalLayer) isSurface() {}
func (HWND) isSurface()       {}
func (Wayland) isSurface()    {}
func (Xlib) isSurface()       {}
