package gfx

import (
	"github.com/masterkeysrd/kite/gfx/backend"
)

// MacOSBackdropMaterial selects the concrete macOS backdrop material a native
// window uses for a semantic [Backdrop] role.
type MacOSBackdropMaterial = backend.MacOSBackdropMaterial

// Supported [MacOSBackdropMaterial] values.
const (
	// MacOSBackdropAuto picks the material that matches the window's
	// [Backdrop] role (for example Popover for [BackdropPanel]).
	MacOSBackdropAuto = backend.MacOSBackdropAuto
	// MacOSBackdropLiquidGlass requests the macOS 26+ liquid glass material.
	MacOSBackdropLiquidGlass = backend.MacOSBackdropLiquidGlass
	// MacOSBackdropLiquidGlassClear requests the macOS 26+ clear liquid glass
	// material, a more transparent variant of [MacOSBackdropLiquidGlass].
	MacOSBackdropLiquidGlassClear = backend.MacOSBackdropLiquidGlassClear
	// MacOSBackdropUnderWindowBackground requests the UnderWindowBackground
	// vibrancy used behind primary window content.
	MacOSBackdropUnderWindowBackground = backend.MacOSBackdropUnderWindowBackground
	// MacOSBackdropSidebar requests the Sidebar vibrancy used by source lists.
	MacOSBackdropSidebar = backend.MacOSBackdropSidebar
	// MacOSBackdropPopover requests the Popover vibrancy used by menus and
	// popovers.
	MacOSBackdropPopover = backend.MacOSBackdropPopover
	// MacOSBackdropHUDWindow requests the dark HUD window material.
	MacOSBackdropHUDWindow = backend.MacOSBackdropHUDWindow
)

// MacOSWindowConfig carries optional macOS-specific surface overrides for a
// [WindowConfig] or [PanelConfig]. Its zero value selects automatic behavior
// for every field. Other operating systems ignore it and report a warning in
// [App.ResolvedConfig].
type MacOSWindowConfig struct {
	// BackdropMaterial selects the concrete material used for the surface's
	// [Backdrop]. [MacOSBackdropAuto] picks the one that matches the role.
	BackdropMaterial MacOSBackdropMaterial
}

func (c MacOSWindowConfig) toPlatform() backend.MacOSWindowConfig {
	return backend.MacOSWindowConfig{BackdropMaterial: c.BackdropMaterial}
}

// WindowsBackdropMaterial selects the concrete DWM backdrop material a native
// window uses for a semantic [Backdrop] role.
type WindowsBackdropMaterial = backend.WindowsBackdropMaterial

// Supported [WindowsBackdropMaterial] values.
const (
	// WindowsBackdropAuto picks the material that matches the window's
	// [Backdrop] role (for example Mica for [BackdropWindow]).
	WindowsBackdropAuto = backend.WindowsBackdropAuto
	// WindowsBackdropMica requests the Windows 11 Mica material, tinted by
	// the desktop wallpaper.
	WindowsBackdropMica = backend.WindowsBackdropMica
	// WindowsBackdropMicaAlt requests the Windows 11 Mica Alt material, a
	// stronger wallpaper tint used for tabbed windows and sidebars.
	WindowsBackdropMicaAlt = backend.WindowsBackdropMicaAlt
	// WindowsBackdropAcrylic requests the Windows 11 Desktop Acrylic
	// material, a blur of whatever is behind the window.
	WindowsBackdropAcrylic = backend.WindowsBackdropAcrylic
)

// WindowsCornerPreference selects the Windows 11 window corner rounding
// behavior.
type WindowsCornerPreference = backend.WindowsCornerPreference

// Supported [WindowsCornerPreference] values.
const (
	// WindowsCornerAuto follows the OS default corner rounding.
	WindowsCornerAuto = backend.WindowsCornerAuto
	// WindowsCornerRound requests standard rounded corners.
	WindowsCornerRound = backend.WindowsCornerRound
	// WindowsCornerRoundSmall requests small rounded corners.
	WindowsCornerRoundSmall = backend.WindowsCornerRoundSmall
	// WindowsCornerDoNotRound keeps square corners.
	WindowsCornerDoNotRound = backend.WindowsCornerDoNotRound
)

// WindowsWindowConfig carries optional Windows-specific surface overrides for
// a [WindowConfig] or [PanelConfig]. Its zero value selects automatic behavior
// for every field. Other operating systems ignore it and report a warning in
// [App.ResolvedConfig].
type WindowsWindowConfig struct {
	// BackdropMaterial selects the DWM material used for the surface's
	// [Backdrop]. [WindowsBackdropAuto] picks the one that matches the role.
	BackdropMaterial WindowsBackdropMaterial
	// CornerPreference selects the Windows 11 corner rounding.
	CornerPreference WindowsCornerPreference
}

func (c WindowsWindowConfig) toPlatform() backend.WindowsWindowConfig {
	return backend.WindowsWindowConfig{
		BackdropMaterial: c.BackdropMaterial,
		CornerPreference: c.CornerPreference,
	}
}

// LinuxDisplayBackend selects the Linux display server backend a window opens on.
type LinuxDisplayBackend = backend.LinuxDisplayBackend

// Supported [LinuxDisplayBackend] values.
const (
	// LinuxBackendAuto uses KITE_GFX_BACKEND when set, otherwise Wayland
	// when a Wayland session is available and X11 as a fallback.
	LinuxBackendAuto = backend.LinuxBackendAuto
	// LinuxBackendWayland forces the Wayland backend.
	LinuxBackendWayland = backend.LinuxBackendWayland
	// LinuxBackendX11 forces the X11 backend, including under XWayland.
	LinuxBackendX11 = backend.LinuxBackendX11
)

// LinuxWaylandDecoration selects the Wayland server-side or client-side
// decoration tier. A tier the session cannot provide falls back to the
// [LinuxDecorAuto] order.
type LinuxWaylandDecoration = backend.LinuxWaylandDecoration

// Supported [LinuxWaylandDecoration] values.
const (
	// LinuxDecorAuto uses KITE_WAYLAND_DECOR when set, otherwise prefers
	// compositor decorations, then libdecor, then Kite's built-in ones.
	LinuxDecorAuto = backend.LinuxDecorAuto
	// LinuxDecorSSD requests compositor server-side decorations.
	LinuxDecorSSD = backend.LinuxDecorSSD
	// LinuxDecorLibdecor requests client-side decorations drawn by the
	// libdecor library.
	LinuxDecorLibdecor = backend.LinuxDecorLibdecor
	// LinuxDecorBuiltin requests Kite's built-in client-side decorations.
	LinuxDecorBuiltin = backend.LinuxDecorBuiltin
	// LinuxDecorNone draws no decorations, leaving a frameless window.
	LinuxDecorNone = backend.LinuxDecorNone
)

// LinuxBackdropMode selects the Linux translucent backdrop strategy.
type LinuxBackdropMode = backend.LinuxBackdropMode

// Supported [LinuxBackdropMode] values.
const (
	// LinuxBackdropAuto blurs the backdrop when the compositor supports it
	// (ext-background-effect-v1 or KDE blur).
	LinuxBackdropAuto = backend.LinuxBackdropAuto
	// LinuxBackdropBlur requests a blurred backdrop where the compositor
	// supports it. It currently behaves like [LinuxBackdropAuto].
	LinuxBackdropBlur = backend.LinuxBackdropBlur
	// LinuxBackdropNone disables translucent backdrops.
	LinuxBackdropNone = backend.LinuxBackdropNone
)

// LinuxWindowConfig carries optional Linux-specific surface overrides for a
// [WindowConfig] or [PanelConfig]. Its zero value selects automatic behavior
// for every field. Other operating systems ignore it and report a warning in
// [App.ResolvedConfig]. Values set here take precedence over [LinuxAppConfig].
type LinuxWindowConfig struct {
	// DisplayBackend selects Wayland or X11 for this surface.
	DisplayBackend LinuxDisplayBackend
	// WaylandDecoration selects the Wayland decoration tier.
	WaylandDecoration LinuxWaylandDecoration
	// BackdropMode selects the translucent backdrop strategy.
	BackdropMode LinuxBackdropMode
}

func (c LinuxWindowConfig) toPlatform() backend.LinuxWindowConfig {
	return backend.LinuxWindowConfig{
		DisplayBackend:    c.DisplayBackend,
		WaylandDecoration: c.WaylandDecoration,
		BackdropMode:      c.BackdropMode,
	}
}
