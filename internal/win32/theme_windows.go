//go:build windows

package win32

import (
	"image/color"
	"unsafe"

	"github.com/masterkeysrd/kite/core/theme"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	dwmapi = windows.NewLazySystemDLL("dwmapi.dll")

	procDwmGetColorizationColor      = dwmapi.NewProc("DwmGetColorizationColor")
	procDwmExtendFrameIntoClientArea = dwmapi.NewProc("DwmExtendFrameIntoClientArea")
	procDwmSetWindowAttribute        = dwmapi.NewProc("DwmSetWindowAttribute")

	procSystemParametersInfoW = user32.NewProc("SystemParametersInfoW")

	procGetSystemPowerStatus = kernel32.NewProc("GetSystemPowerStatus")
)

const (
	dwmwaSystemBackdropType = 38

	spiGetHighContrast        = 0x0042
	spiGetClientAreaAnimation = 0x1042

	hcfHighContrastOn = 0x0001
)

type dwmMargins struct {
	cxLeftWidth    int32
	cxRightWidth   int32
	cyTopHeight    int32
	cyBottomHeight int32
}

type highContrastW struct {
	cbSize            uint32
	dwFlags           uint32
	lpszDefaultScheme *uint16
}

const (
	_ = uint(16 - unsafe.Sizeof(dwmMargins{}))
	_ = uint(unsafe.Sizeof(dwmMargins{}) - 16)
	_ = uint((16*is64BitDM + 12*(1-is64BitDM)) - unsafe.Sizeof(highContrastW{}))
	_ = uint(unsafe.Sizeof(highContrastW{}) - (16*is64BitDM + 12*(1-is64BitDM)))
)

// ReadAccentColor returns the current Windows DWM accent color in sRGB RGBA8,
// or a zero color.RGBA if unavailable.
func ReadAccentColor() color.RGBA {
	if procDwmGetColorizationColor.Find() != nil {
		return color.RGBA{}
	}
	var colorization uint32
	var opaqueBlend int32
	hr, _, _ := procDwmGetColorizationColor.Call(
		uintptr(unsafe.Pointer(&colorization)),
		uintptr(unsafe.Pointer(&opaqueBlend)),
	)
	if !HRESULT(hr).Succeeded() {
		return color.RGBA{}
	}
	return ParseDwmColorization(colorization)
}

// ReadReducedMotion reports whether Windows client-area animations are disabled.
func ReadReducedMotion() bool {
	if procSystemParametersInfoW.Find() != nil {
		return false
	}
	var enabled int32 = 1
	r, _, _ := procSystemParametersInfoW.Call(
		spiGetClientAreaAnimation,
		0,
		uintptr(unsafe.Pointer(&enabled)),
		0,
	)
	if r == 0 {
		return false
	}
	return enabled == 0
}

// ReadHighContrast reports whether Windows high-contrast mode is active.
func ReadHighContrast() bool {
	if procSystemParametersInfoW.Find() != nil {
		return false
	}
	var hc highContrastW
	hc.cbSize = uint32(unsafe.Sizeof(hc))
	r, _, _ := procSystemParametersInfoW.Call(
		spiGetHighContrast,
		uintptr(hc.cbSize),
		uintptr(unsafe.Pointer(&hc)),
		0,
	)
	if r == 0 {
		return false
	}
	return hc.dwFlags&hcfHighContrastOn != 0
}

// ReadTransparencyEnabled reports whether Windows Transparency Effects are
// enabled (HKCU\Software\Microsoft\Windows\CurrentVersion\Themes\Personalize\EnableTransparency).
// Windows disables Mica/Acrylic when this is 0 (for example in software VMs or
// when the user disables Transparency Effects in Settings) even though
// DwmSetWindowAttribute still returns S_OK.
func ReadTransparencyEnabled() bool {
	k, err := registry.OpenKey(
		registry.CURRENT_USER,
		`Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`,
		registry.QUERY_VALUE,
	)
	if err != nil {
		return ParseTransparencyEnabled(0, false)
	}
	defer k.Close()
	val, _, err := k.GetIntegerValue("EnableTransparency")
	if err != nil {
		return ParseTransparencyEnabled(0, false)
	}
	return ParseTransparencyEnabled(uint32(val), true)
}

type systemPowerStatus struct {
	ACLineStatus        uint8
	BatteryFlag         uint8
	BatteryLifePercent  uint8
	SystemStatusFlag    uint8
	BatteryLifeTime     uint32
	BatteryFullLifeTime uint32
}

const (
	_ = uint(12 - unsafe.Sizeof(systemPowerStatus{}))
	_ = uint(unsafe.Sizeof(systemPowerStatus{}) - 12)

	// systemStatusFlagEnergySaver marks GetSystemPowerStatus.SystemStatusFlag
	// as 1 when Energy Saver (or battery saver) is active.
	systemStatusFlagEnergySaver = 1
)

// ReadEnergySaverActive reports whether Windows Energy Saver / battery saver
// mode is active via kernel32 GetSystemPowerStatus.
func ReadEnergySaverActive() bool {
	if procGetSystemPowerStatus.Find() != nil {
		return false
	}
	var sps systemPowerStatus
	r, _, _ := procGetSystemPowerStatus.Call(uintptr(unsafe.Pointer(&sps)))
	if r == 0 {
		return false
	}
	return sps.SystemStatusFlag == systemStatusFlagEnergySaver
}

// ReadReducedTransparency reports whether Windows should be treated as
// requesting reduced transparency: transparency effects disabled or Energy
// Saver active.
func ReadReducedTransparency() bool {
	return ParseReducedTransparency(ReadTransparencyEnabled(), ReadEnergySaverActive())
}

// ApplyWindowBackdropOverride configures the DWM system backdrop on hwnd. A
// non-zero materialOverride (see [BackdropMaterialDwmValue]) wins over the
// semantic b mapping; Auto (0) uses the existing BackdropDwmValue(b) mapping.
// A theme.BackdropOpaque or theme.BackdropTransparent backdrop always clears
// the backdrop regardless of any material override (see [ResolveBackdropDwmValue]).
func ApplyWindowBackdropOverride(hwnd uintptr, b theme.Backdrop, materialOverride uint8) bool {
	val, enabled := ResolveBackdropDwmValue(b, materialOverride)
	return applyBackdropDwmValue(hwnd, val, enabled)
}

// ApplyWindowBackdrop configures a Windows 11 DWM system backdrop material
// (Mica, Acrylic, or Mica Alt) on hwnd. It returns true only when Windows
// transparency effects are enabled, a translucent backdrop is requested, and
// both DwmExtendFrameIntoClientArea and DwmSetWindowAttribute succeed with S_OK.
func ApplyWindowBackdrop(hwnd uintptr, b theme.Backdrop) bool {
	val, enabled := BackdropDwmValue(b)
	return applyBackdropDwmValue(hwnd, val, enabled)
}

func applyBackdropDwmValue(hwnd uintptr, val int32, enabled bool) bool {
	if hwnd == 0 {
		return false
	}
	if enabled && !ReadTransparencyEnabled() {
		val = dwmsbtNone
		enabled = false
	}
	if !enabled {
		if procDwmSetWindowAttribute.Find() == nil {
			_, _, _ = procDwmSetWindowAttribute.Call(
				hwnd,
				dwmwaSystemBackdropType,
				uintptr(unsafe.Pointer(&val)),
				unsafe.Sizeof(val),
			)
		}
		if procDwmExtendFrameIntoClientArea.Find() == nil {
			zero := dwmMargins{}
			_, _, _ = procDwmExtendFrameIntoClientArea.Call(
				hwnd,
				uintptr(unsafe.Pointer(&zero)),
			)
		}
		return false
	}
	if procDwmExtendFrameIntoClientArea.Find() != nil || procDwmSetWindowAttribute.Find() != nil {
		return false
	}
	margins := dwmMargins{
		cxLeftWidth:    -1,
		cxRightWidth:   -1,
		cyTopHeight:    -1,
		cyBottomHeight: -1,
	}
	hrExtend, _, _ := procDwmExtendFrameIntoClientArea.Call(
		hwnd,
		uintptr(unsafe.Pointer(&margins)),
	)
	if int32(hrExtend) != 0 {
		return false
	}
	hrAttr, _, _ := procDwmSetWindowAttribute.Call(
		hwnd,
		dwmwaSystemBackdropType,
		uintptr(unsafe.Pointer(&val)),
		unsafe.Sizeof(val),
	)
	return int32(hrAttr) == 0
}
