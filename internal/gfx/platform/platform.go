package platform

import (
	"errors"

	"github.com/masterkeysrd/kite/internal/gfx/platform/contract"
)

var ErrUnsupportedPlatform = errors.New(
	"gfx/platform: native windowing not yet implemented on this OS",
)

type WindowOptions = contract.WindowOptions
type WindowRole = contract.WindowRole
type TitleBarStyle = contract.TitleBarStyle
type ResizeEdge = contract.ResizeEdge
type Handler = contract.Handler
type Window = contract.Window
type WindowControlsTarget = contract.WindowControlsTarget
type TitleBarTarget = contract.TitleBarTarget
type AppOptions = contract.AppOptions
type App = contract.App
type OpacityTarget = contract.OpacityTarget

type MacOSBackdropMaterial = contract.MacOSBackdropMaterial
type MacOSGPUDriver = contract.MacOSGPUDriver
type MacOSWindowConfig = contract.MacOSWindowConfig
type WindowsBackdropMaterial = contract.WindowsBackdropMaterial
type WindowsCornerPreference = contract.WindowsCornerPreference
type WindowsWindowConfig = contract.WindowsWindowConfig
type LinuxDisplayBackend = contract.LinuxDisplayBackend
type LinuxWaylandDecoration = contract.LinuxWaylandDecoration
type LinuxBackdropMode = contract.LinuxBackdropMode
type LinuxWindowConfig = contract.LinuxWindowConfig

const (
	WindowRoleNormal = contract.WindowRoleNormal
	WindowRolePanel  = contract.WindowRolePanel

	TitleBarNative = contract.TitleBarNative
	TitleBarCustom = contract.TitleBarCustom

	ResizeEdgeNone        = contract.ResizeEdgeNone
	ResizeEdgeTop         = contract.ResizeEdgeTop
	ResizeEdgeBottom      = contract.ResizeEdgeBottom
	ResizeEdgeLeft        = contract.ResizeEdgeLeft
	ResizeEdgeRight       = contract.ResizeEdgeRight
	ResizeEdgeTopLeft     = contract.ResizeEdgeTopLeft
	ResizeEdgeTopRight    = contract.ResizeEdgeTopRight
	ResizeEdgeBottomLeft  = contract.ResizeEdgeBottomLeft
	ResizeEdgeBottomRight = contract.ResizeEdgeBottomRight

	MacOSBackdropAuto                   = contract.MacOSBackdropAuto
	MacOSBackdropLiquidGlass            = contract.MacOSBackdropLiquidGlass
	MacOSBackdropLiquidGlassClear       = contract.MacOSBackdropLiquidGlassClear
	MacOSBackdropUnderWindowBackground  = contract.MacOSBackdropUnderWindowBackground
	MacOSBackdropSidebar                = contract.MacOSBackdropSidebar
	MacOSBackdropPopover                = contract.MacOSBackdropPopover
	MacOSBackdropHUDWindow              = contract.MacOSBackdropHUDWindow
	MacOSGPUAuto                        = contract.MacOSGPUAuto
	MacOSGPUMetal                       = contract.MacOSGPUMetal
	MacOSGPUVulkan                      = contract.MacOSGPUVulkan
	WindowsBackdropAuto                 = contract.WindowsBackdropAuto
	WindowsBackdropMica                 = contract.WindowsBackdropMica
	WindowsBackdropMicaAlt              = contract.WindowsBackdropMicaAlt
	WindowsBackdropAcrylic              = contract.WindowsBackdropAcrylic
	WindowsCornerAuto                   = contract.WindowsCornerAuto
	WindowsCornerRound                  = contract.WindowsCornerRound
	WindowsCornerRoundSmall             = contract.WindowsCornerRoundSmall
	WindowsCornerDoNotRound             = contract.WindowsCornerDoNotRound
	LinuxBackendAuto                    = contract.LinuxBackendAuto
	LinuxBackendWayland                 = contract.LinuxBackendWayland
	LinuxBackendX11                     = contract.LinuxBackendX11
	LinuxDecorAuto                      = contract.LinuxDecorAuto
	LinuxDecorSSD                       = contract.LinuxDecorSSD
	LinuxDecorLibdecor                  = contract.LinuxDecorLibdecor
	LinuxDecorBuiltin                   = contract.LinuxDecorBuiltin
	LinuxDecorNone                      = contract.LinuxDecorNone
	LinuxBackdropAuto                   = contract.LinuxBackdropAuto
	LinuxBackdropBlur                   = contract.LinuxBackdropBlur
	LinuxBackdropNone                   = contract.LinuxBackdropNone
)

func DefaultWindowOptions() WindowOptions {
	return contract.DefaultWindowOptions()
}

func OpenWindow(opts WindowOptions) (Window, error) {
	return openWindow(opts)
}

func OpenApp(opts AppOptions) (App, error) {
	return openApp(opts)
}
