package gfx

import (
	"github.com/masterkeysrd/kite/internal/gfx/platform"
)

// MacOSBackdropMaterial selects the concrete macOS backdrop material a native
// window uses for a semantic [Backdrop] role.
type MacOSBackdropMaterial = platform.MacOSBackdropMaterial

// Supported [MacOSBackdropMaterial] values.
const (
	MacOSBackdropAuto                  = platform.MacOSBackdropAuto
	MacOSBackdropLiquidGlass           = platform.MacOSBackdropLiquidGlass
	MacOSBackdropLiquidGlassClear      = platform.MacOSBackdropLiquidGlassClear
	MacOSBackdropUnderWindowBackground = platform.MacOSBackdropUnderWindowBackground
	MacOSBackdropSidebar               = platform.MacOSBackdropSidebar
	MacOSBackdropPopover               = platform.MacOSBackdropPopover
	MacOSBackdropHUDWindow             = platform.MacOSBackdropHUDWindow
)

// MacOSGPUDriver selects the preferred GPU driver for macOS windows.
type MacOSGPUDriver = platform.MacOSGPUDriver

// Supported [MacOSGPUDriver] values.
const (
	MacOSGPUAuto   = platform.MacOSGPUAuto
	MacOSGPUMetal  = platform.MacOSGPUMetal
	MacOSGPUVulkan = platform.MacOSGPUVulkan
)

// MacOSWindowConfig carries optional macOS-specific window overrides. Its zero
// value selects automatic behavior for every field.
type MacOSWindowConfig = platform.MacOSWindowConfig

// WindowsBackdropMaterial selects the concrete DWM backdrop material a native
// window uses for a semantic [Backdrop] role.
type WindowsBackdropMaterial = platform.WindowsBackdropMaterial

// Supported [WindowsBackdropMaterial] values.
const (
	WindowsBackdropAuto    = platform.WindowsBackdropAuto
	WindowsBackdropMica    = platform.WindowsBackdropMica
	WindowsBackdropMicaAlt = platform.WindowsBackdropMicaAlt
	WindowsBackdropAcrylic = platform.WindowsBackdropAcrylic
)

// WindowsCornerPreference selects the Win11 window corner rounding behavior.
type WindowsCornerPreference = platform.WindowsCornerPreference

// Supported [WindowsCornerPreference] values.
const (
	WindowsCornerAuto       = platform.WindowsCornerAuto
	WindowsCornerRound      = platform.WindowsCornerRound
	WindowsCornerRoundSmall = platform.WindowsCornerRoundSmall
	WindowsCornerDoNotRound = platform.WindowsCornerDoNotRound
)

// WindowsWindowConfig carries optional Windows-specific window overrides. Its
// zero value selects automatic behavior for every field.
type WindowsWindowConfig = platform.WindowsWindowConfig

// LinuxDisplayBackend selects the Linux display server backend a window opens on.
type LinuxDisplayBackend = platform.LinuxDisplayBackend

// Supported [LinuxDisplayBackend] values.
const (
	LinuxBackendAuto    = platform.LinuxBackendAuto
	LinuxBackendWayland = platform.LinuxBackendWayland
	LinuxBackendX11     = platform.LinuxBackendX11
)

// LinuxWaylandDecoration selects the Wayland server-side or client-side
// decoration tier.
type LinuxWaylandDecoration = platform.LinuxWaylandDecoration

// Supported [LinuxWaylandDecoration] values.
const (
	LinuxDecorAuto     = platform.LinuxDecorAuto
	LinuxDecorSSD      = platform.LinuxDecorSSD
	LinuxDecorLibdecor = platform.LinuxDecorLibdecor
	LinuxDecorBuiltin  = platform.LinuxDecorBuiltin
	LinuxDecorNone     = platform.LinuxDecorNone
)

// LinuxBackdropMode selects the Linux translucent backdrop strategy.
type LinuxBackdropMode = platform.LinuxBackdropMode

// Supported [LinuxBackdropMode] values.
const (
	LinuxBackdropAuto = platform.LinuxBackdropAuto
	LinuxBackdropBlur = platform.LinuxBackdropBlur
	LinuxBackdropNone = platform.LinuxBackdropNone
)

// LinuxWindowConfig carries optional Linux-specific window overrides. Its zero
// value selects automatic behavior for every field.
type LinuxWindowConfig = platform.LinuxWindowConfig
