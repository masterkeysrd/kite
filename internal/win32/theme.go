package win32

import (
	"image/color"

	"github.com/masterkeysrd/kite/core/theme"
)

const (
	dwmsbtNone            int32 = 1 // DWMSBT_NONE
	dwmsbtMainWindow      int32 = 2 // DWMSBT_MAINWINDOW (Mica)
	dwmsbtTransientWindow int32 = 3 // DWMSBT_TRANSIENTWINDOW (Acrylic)
	dwmsbtTabbedWindow    int32 = 4 // DWMSBT_TABBEDWINDOW (Mica Alt)
)

// ParseDwmColorization converts a Windows DWM 0xAARRGGBB colorization DWORD
// into an opaque sRGB color.RGBA. A zero value indicates no accent color and
// returns a zero color.RGBA.
func ParseDwmColorization(argb uint32) color.RGBA {
	if argb == 0 {
		return color.RGBA{}
	}
	return color.RGBA{
		R: uint8((argb >> 16) & 0xFF),
		G: uint8((argb >> 8) & 0xFF),
		B: uint8(argb & 0xFF),
		A: 0xFF,
	}
}

// ParseTransparencyEnabled translates the Windows Personalize EnableTransparency
// registry DWORD into a boolean. When the value is missing (ok == false), it
// defaults to true (Windows default).
func ParseTransparencyEnabled(val uint32, ok bool) bool {
	if !ok {
		return true
	}
	return val != 0
}

// ParseReducedTransparency reports whether Windows should be treated as
// requesting reduced transparency: transparency effects disabled by the user
// (EnableTransparency == 0) or Energy Saver active (Windows disables Mica and
// Acrylic backdrops to save power).
func ParseReducedTransparency(transparencyEnabled, energySaver bool) bool {
	return !transparencyEnabled || energySaver
}

// BackdropMaterialDwmValue maps a WindowsWindowConfig.BackdropMaterial override
// (backend.WindowsBackdropMaterial, mirrored as a raw uint8 to keep this
// package port-neutral of the gfx platform contract) onto a
// DWM_SYSTEMBACKDROP_TYPE value. A zero (Auto) override returns (0, false).
func BackdropMaterialDwmValue(material uint8) (int32, bool) {
	switch material {
	case 1: // Mica
		return dwmsbtMainWindow, true
	case 2: // MicaAlt
		return dwmsbtTabbedWindow, true
	case 3: // Acrylic
		return dwmsbtTransientWindow, true
	default:
		return 0, false
	}
}

// BackdropDwmValue maps a semantic theme.Backdrop to the Windows 11
// DWM_SYSTEMBACKDROP_TYPE value and reports whether a translucent backdrop
// should be enabled.
func BackdropDwmValue(b theme.Backdrop) (int32, bool) {
	switch b {
	case theme.BackdropWindow, theme.BackdropSidebar:
		return dwmsbtMainWindow, true
	case theme.BackdropPanel:
		return dwmsbtTransientWindow, true
	default:
		return dwmsbtNone, false
	}
}

// ResolveBackdropDwmValue combines the semantic theme.Backdrop mapping with an
// optional WindowsWindowConfig.BackdropMaterial override (see
// [BackdropMaterialDwmValue]). A non-zero override wins over the semantic
// mapping, but theme.BackdropOpaque and theme.BackdropTransparent always
// resolve to (dwmsbtNone, false): neither has a material, so clearing the
// backdrop actually clears it.
func ResolveBackdropDwmValue(b theme.Backdrop, materialOverride uint8) (int32, bool) {
	val, enabled := BackdropDwmValue(b)
	if b == theme.BackdropOpaque || b == theme.BackdropTransparent {
		return dwmsbtNone, false
	}
	if ov, ok := BackdropMaterialDwmValue(materialOverride); ok {
		return ov, true
	}
	return val, enabled
}
