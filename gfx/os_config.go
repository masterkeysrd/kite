package gfx

import (
	"github.com/masterkeysrd/kite/internal/gfx/platform"
)

// MacOSBackdropMaterial selects the concrete macOS backdrop material a native
// window uses for a semantic [Backdrop] role.
type MacOSBackdropMaterial = platform.MacOSBackdropMaterial

// Supported [MacOSBackdropMaterial] values.
const (
	// MacOSBackdropAuto picks the material that matches the window's
	// [Backdrop] role (for example Popover for [BackdropPanel]).
	MacOSBackdropAuto = platform.MacOSBackdropAuto
	// MacOSBackdropLiquidGlass requests the macOS 26+ liquid glass material.
	MacOSBackdropLiquidGlass = platform.MacOSBackdropLiquidGlass
	// MacOSBackdropLiquidGlassClear requests the macOS 26+ clear liquid glass
	// material, a more transparent variant of [MacOSBackdropLiquidGlass].
	MacOSBackdropLiquidGlassClear = platform.MacOSBackdropLiquidGlassClear
	// MacOSBackdropUnderWindowBackground requests the UnderWindowBackground
	// vibrancy used behind primary window content.
	MacOSBackdropUnderWindowBackground = platform.MacOSBackdropUnderWindowBackground
	// MacOSBackdropSidebar requests the Sidebar vibrancy used by source lists.
	MacOSBackdropSidebar = platform.MacOSBackdropSidebar
	// MacOSBackdropPopover requests the Popover vibrancy used by menus and
	// popovers.
	MacOSBackdropPopover = platform.MacOSBackdropPopover
	// MacOSBackdropHUDWindow requests the dark HUD window material.
	MacOSBackdropHUDWindow = platform.MacOSBackdropHUDWindow
)

// MacOSGPUDriver selects the preferred GPU driver for macOS windows. All
// windows share one driver, chosen when the first window opens; this
// preference only applies when [RendererConfig] Driver is [GPUDriverAuto].
type MacOSGPUDriver = platform.MacOSGPUDriver

// Supported [MacOSGPUDriver] values.
const (
	// MacOSGPUAuto uses Metal.
	MacOSGPUAuto = platform.MacOSGPUAuto
	// MacOSGPUMetal prefers the Metal driver.
	MacOSGPUMetal = platform.MacOSGPUMetal
	// MacOSGPUVulkan prefers the Vulkan driver.
	MacOSGPUVulkan = platform.MacOSGPUVulkan
)

// MacOSWindowConfig carries optional macOS-specific window overrides. Its zero
// value selects automatic behavior for every field. Other operating systems
// ignore it.
type MacOSWindowConfig = platform.MacOSWindowConfig

// WindowsBackdropMaterial selects the concrete DWM backdrop material a native
// window uses for a semantic [Backdrop] role.
type WindowsBackdropMaterial = platform.WindowsBackdropMaterial

// Supported [WindowsBackdropMaterial] values.
const (
	// WindowsBackdropAuto picks the material that matches the window's
	// [Backdrop] role (for example Mica for [BackdropWindow]).
	WindowsBackdropAuto = platform.WindowsBackdropAuto
	// WindowsBackdropMica requests the Windows 11 Mica material, tinted by
	// the desktop wallpaper.
	WindowsBackdropMica = platform.WindowsBackdropMica
	// WindowsBackdropMicaAlt requests the Windows 11 Mica Alt material, a
	// stronger wallpaper tint used for tabbed windows and sidebars.
	WindowsBackdropMicaAlt = platform.WindowsBackdropMicaAlt
	// WindowsBackdropAcrylic requests the Windows 11 Desktop Acrylic
	// material, a blur of whatever is behind the window.
	WindowsBackdropAcrylic = platform.WindowsBackdropAcrylic
)

// WindowsCornerPreference selects the Windows 11 window corner rounding
// behavior.
type WindowsCornerPreference = platform.WindowsCornerPreference

// Supported [WindowsCornerPreference] values.
const (
	// WindowsCornerAuto follows the OS default corner rounding.
	WindowsCornerAuto = platform.WindowsCornerAuto
	// WindowsCornerRound requests standard rounded corners.
	WindowsCornerRound = platform.WindowsCornerRound
	// WindowsCornerRoundSmall requests small rounded corners.
	WindowsCornerRoundSmall = platform.WindowsCornerRoundSmall
	// WindowsCornerDoNotRound keeps square corners.
	WindowsCornerDoNotRound = platform.WindowsCornerDoNotRound
)

// WindowsWindowConfig carries optional Windows-specific window overrides. Its
// zero value selects automatic behavior for every field. Other operating
// systems ignore it.
type WindowsWindowConfig = platform.WindowsWindowConfig

// LinuxDisplayBackend selects the Linux display server backend a window opens on.
type LinuxDisplayBackend = platform.LinuxDisplayBackend

// Supported [LinuxDisplayBackend] values.
const (
	// LinuxBackendAuto uses KITE_GFX_BACKEND when set, otherwise Wayland
	// when a Wayland session is available and X11 as a fallback.
	LinuxBackendAuto = platform.LinuxBackendAuto
	// LinuxBackendWayland forces the Wayland backend.
	LinuxBackendWayland = platform.LinuxBackendWayland
	// LinuxBackendX11 forces the X11 backend, including under XWayland.
	LinuxBackendX11 = platform.LinuxBackendX11
)

// LinuxWaylandDecoration selects the Wayland server-side or client-side
// decoration tier. A tier the session cannot provide falls back to the
// [LinuxDecorAuto] order.
type LinuxWaylandDecoration = platform.LinuxWaylandDecoration

// Supported [LinuxWaylandDecoration] values.
const (
	// LinuxDecorAuto uses KITE_WAYLAND_DECOR when set, otherwise prefers
	// compositor decorations, then libdecor, then Kite's built-in ones.
	LinuxDecorAuto = platform.LinuxDecorAuto
	// LinuxDecorSSD requests compositor server-side decorations.
	LinuxDecorSSD = platform.LinuxDecorSSD
	// LinuxDecorLibdecor requests client-side decorations drawn by the
	// libdecor library.
	LinuxDecorLibdecor = platform.LinuxDecorLibdecor
	// LinuxDecorBuiltin requests Kite's built-in client-side decorations.
	LinuxDecorBuiltin = platform.LinuxDecorBuiltin
	// LinuxDecorNone draws no decorations, leaving a frameless window.
	LinuxDecorNone = platform.LinuxDecorNone
)

// LinuxBackdropMode selects the Linux translucent backdrop strategy.
type LinuxBackdropMode = platform.LinuxBackdropMode

// Supported [LinuxBackdropMode] values.
const (
	// LinuxBackdropAuto blurs the backdrop when the compositor supports it
	// (ext-background-effect-v1 or KDE blur).
	LinuxBackdropAuto = platform.LinuxBackdropAuto
	// LinuxBackdropBlur requests a blurred backdrop where the compositor
	// supports it. It currently behaves like [LinuxBackdropAuto].
	LinuxBackdropBlur = platform.LinuxBackdropBlur
	// LinuxBackdropNone disables translucent backdrops.
	LinuxBackdropNone = platform.LinuxBackdropNone
)

// LinuxWindowConfig carries optional Linux-specific window overrides. Its zero
// value selects automatic behavior for every field. Other operating systems
// ignore it.
type LinuxWindowConfig = platform.LinuxWindowConfig
