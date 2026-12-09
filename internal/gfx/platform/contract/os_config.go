package contract

// MacOSBackdropMaterial selects the concrete macOS backdrop material a native
// window uses for a semantic [theme.Backdrop] role. The zero value
// [MacOSBackdropAuto] lets the platform choose the idiomatic material for the
// running macOS version (gracefully falling back on macOS < 26).
type MacOSBackdropMaterial uint8

const (
	// MacOSBackdropAuto selects the platform default material.
	MacOSBackdropAuto MacOSBackdropMaterial = iota
	// MacOSBackdropLiquidGlass requests the macOS 26+ liquid glass material.
	MacOSBackdropLiquidGlass
	// MacOSBackdropLiquidGlassClear requests the macOS 26+ clear liquid glass material.
	MacOSBackdropLiquidGlassClear
	// MacOSBackdropUnderWindowBackground requests UnderWindowBackground vibrancy.
	MacOSBackdropUnderWindowBackground
	// MacOSBackdropSidebar requests Sidebar vibrancy.
	MacOSBackdropSidebar
	// MacOSBackdropPopover requests Popover vibrancy.
	MacOSBackdropPopover
	// MacOSBackdropHUDWindow requests the HUD window material.
	MacOSBackdropHUDWindow
)

// MacOSGPUDriver selects the preferred GPU driver for macOS windows. The zero
// value [MacOSGPUAuto] uses the platform default (Metal), with Vulkan available
// via runtime override.
type MacOSGPUDriver uint8

const (
	// MacOSGPUAuto selects the platform default driver.
	MacOSGPUAuto MacOSGPUDriver = iota
	// MacOSGPUMetal forces the Metal driver.
	MacOSGPUMetal
	// MacOSGPUVulkan forces the Vulkan driver.
	MacOSGPUVulkan
)

// MacOSWindowConfig carries optional macOS-specific window overrides. Its zero
// value selects automatic behavior for every field.
type MacOSWindowConfig struct {
	BackdropMaterial MacOSBackdropMaterial
	GPUDriver        MacOSGPUDriver
}

// WindowsBackdropMaterial selects the concrete DWM backdrop material a native
// window uses for a semantic [theme.Backdrop] role. The zero value
// [WindowsBackdropAuto] lets the platform choose the idiomatic material.
type WindowsBackdropMaterial uint8

const (
	// WindowsBackdropAuto selects the platform default material.
	WindowsBackdropAuto WindowsBackdropMaterial = iota
	// WindowsBackdropMica requests the Win11 Mica material.
	WindowsBackdropMica
	// WindowsBackdropMicaAlt requests the Win11 Mica Alt material.
	WindowsBackdropMicaAlt
	// WindowsBackdropAcrylic requests the Win11 Desktop Acrylic material.
	WindowsBackdropAcrylic
)

// WindowsCornerPreference selects the Win11 window corner rounding behavior.
// The zero value [WindowsCornerAuto] follows the OS default.
type WindowsCornerPreference uint8

const (
	// WindowsCornerAuto follows the OS default corner rounding.
	WindowsCornerAuto WindowsCornerPreference = iota
	// WindowsCornerRound requests standard rounded corners.
	WindowsCornerRound
	// WindowsCornerRoundSmall requests small rounded corners.
	WindowsCornerRoundSmall
	// WindowsCornerDoNotRound disables corner rounding.
	WindowsCornerDoNotRound
)

// WindowsWindowConfig carries optional Windows-specific window overrides. Its
// zero value selects automatic behavior for every field.
type WindowsWindowConfig struct {
	BackdropMaterial WindowsBackdropMaterial
	CornerPreference WindowsCornerPreference
}

// LinuxDisplayBackend selects the Linux display server backend a window opens
// on. The zero value [LinuxBackendAuto] auto-detects (Wayland preferred with
// X11 fallback).
type LinuxDisplayBackend uint8

const (
	// LinuxBackendAuto auto-detects the display backend.
	LinuxBackendAuto LinuxDisplayBackend = iota
	// LinuxBackendWayland forces the Wayland backend.
	LinuxBackendWayland
	// LinuxBackendX11 forces the X11 backend.
	LinuxBackendX11
)

// LinuxWaylandDecoration selects the Wayland server-side or client-side
// decoration tier. The zero value [LinuxDecorAuto] walks the platform default
// chain (xdg-decoration -> libdecor -> builtin CSD -> none).
type LinuxWaylandDecoration uint8

const (
	// LinuxDecorAuto selects the platform default decoration tier.
	LinuxDecorAuto LinuxWaylandDecoration = iota
	// LinuxDecorSSD requests compositor server-side decorations.
	LinuxDecorSSD
	// LinuxDecorLibdecor requests the libdecor client-side decoration library.
	LinuxDecorLibdecor
	// LinuxDecorBuiltin requests Kite's built-in client-side decorations.
	LinuxDecorBuiltin
	// LinuxDecorNone disables decorations (frameless windows).
	LinuxDecorNone
)

// LinuxBackdropMode selects the Linux translucent backdrop strategy. The zero
// value [LinuxBackdropAuto] uses the platform default (ext-background-effect-v1
// / KDE blur where available).
type LinuxBackdropMode uint8

const (
	// LinuxBackdropAuto selects the platform default backdrop strategy.
	LinuxBackdropAuto LinuxBackdropMode = iota
	// LinuxBackdropBlur requests a blurred backdrop where supported.
	LinuxBackdropBlur
	// LinuxBackdropNone disables translucent backdrops.
	LinuxBackdropNone
)

// LinuxWindowConfig carries optional Linux-specific window overrides. Its zero
// value selects automatic behavior for every field.
type LinuxWindowConfig struct {
	DisplayBackend    LinuxDisplayBackend
	WaylandDecoration LinuxWaylandDecoration
	BackdropMode      LinuxBackdropMode
}
