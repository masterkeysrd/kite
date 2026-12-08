//go:build darwin

package appkit

import (
	"image"
	"image/color"
	"math"

	"github.com/masterkeysrd/kite/internal/darwin/foundation"
)

// EdgeInsets matches AppKit's NSEdgeInsets layout (top, left, bottom, right).
type EdgeInsets struct {
	Top    float64
	Left   float64
	Bottom float64
	Right  float64
}

const (
	VisualEffectMaterialPopover               = 6
	VisualEffectMaterialSidebar               = 7
	VisualEffectMaterialUnderWindowBackground = 21

	VisualEffectBlendingModeBehindWindow = 0

	VisualEffectStateFollowsWindowActiveState = 0
	VisualEffectStateActive                   = 1

	GlassEffectStyleRegular = 0
	GlassEffectStyleClear   = 1

	ImageResizingModeStretch = 1

	ViewWidthSizable  uint = 2
	ViewHeightSizable uint = 16
)

func AppearanceNamed(name string) Appearance {
	if name == "" || EnsureInitialized() != nil || clsNSAppearance == 0 {
		return Appearance{}
	}
	return Appearance{foundation.Send1(clsNSAppearance, selAppearanceNamed, uintptr(foundation.NewString(name).ID()))}
}

func (w Window) SetAppearance(name string) {
	if w.id == 0 {
		return
	}
	if name == "" {
		foundation.Send1(w.id, selSetAppearance, 0)
		return
	}
	pool := foundation.NewAutoreleasePool()
	defer pool.Drain()
	appearance := AppearanceNamed(name)
	foundation.Send1(w.id, selSetAppearance, uintptr(appearance.id))
}

func (a Application) EffectiveAppearanceName() string {
	if a.id == 0 {
		return ""
	}
	pool := foundation.NewAutoreleasePool()
	defer pool.Drain()
	appearance := Appearance{foundation.Send0(a.id, selEffectiveAppearance)}
	if appearance.IsNil() {
		return ""
	}
	return appearance.Name()
}

func NewVisualEffectView(frame foundation.Rect) VisualEffectView {
	if EnsureInitialized() != nil || clsNSVisualEffectView == 0 {
		return VisualEffectView{}
	}
	allocated := foundation.Send0(clsNSVisualEffectView, selAlloc)
	return VisualEffectView{msgInitView(allocated, selInitWithFrame, frame)}
}

func (v VisualEffectView) View() View {
	return View{v.id}
}

// GlassEffectAvailable reports whether macOS 26+ NSGlassEffectView is available
// in the running AppKit framework.
func GlassEffectAvailable() bool {
	return EnsureInitialized() == nil && clsNSGlassEffectView != 0
}

// NewGlassEffectView allocates an NSGlassEffectView (macOS 26+) sized to frame.
// Returns a nil GlassEffectView on earlier macOS versions.
func NewGlassEffectView(frame foundation.Rect) GlassEffectView {
	if EnsureInitialized() != nil || clsNSGlassEffectView == 0 {
		return GlassEffectView{}
	}
	allocated := foundation.Send0(clsNSGlassEffectView, selAlloc)
	return GlassEffectView{msgInitView(allocated, selInitWithFrame, frame)}
}

func (v GlassEffectView) View() View {
	return View{v.id}
}

// SetCornerRadius masks the visual effect view to a rounded rectangle using
// NSVisualEffectView.maskImage (a 9-slice stretchable image). Unlike setting
// layer.cornerRadius + layer.masksToBounds directly on NSVisualEffectView,
// maskImage preserves behind-window vibrancy blur on borderless NSWindows.
func (v VisualEffectView) SetCornerRadius(radius float64) {
	if v.id == 0 {
		return
	}
	if radius <= 0 {
		v.SetMaskImage(Image{})
		return
	}
	mask := roundedRectMaskImage(radius)
	if mask.IsNil() {
		return
	}
	defer mask.Release()
	v.SetMaskImage(mask)
}

func (i Image) SetCapInsets(insets EdgeInsets) {
	if i.id == 0 {
		return
	}
	msgSetCapInsets(i.id, selSetCapInsets, insets)
}

func roundedRectMaskImage(radius float64) Image {
	logical := math.Ceil(radius)*2 + 1
	px := int(logical)
	if px < 4 {
		px = 4
	}
	img := image.NewRGBA(image.Rect(0, 0, px, px))
	half := float64(px) / 2.0
	inner := half - radius
	for y := range px {
		dy := math.Abs(float64(y)+0.5-half) - inner
		for x := range px {
			dx := math.Abs(float64(x)+0.5-half) - inner
			qx := math.Max(dx, 0)
			qy := math.Max(dy, 0)
			sd := math.Hypot(qx, qy) + math.Min(math.Max(dx, dy), 0) - radius
			cov := 0.5 - sd
			if cov <= 0 {
				continue
			}
			if cov > 1 {
				cov = 1
			}
			a := uint8(math.Round(cov * 255))
			img.SetRGBA(x, y, color.RGBA{R: a, G: a, B: a, A: a})
		}
	}
	nsImg := NewImageFromGoImage(img, logical, logical, false)
	if nsImg.IsNil() {
		return Image{}
	}
	inset := math.Ceil(radius)
	nsImg.SetCapInsets(EdgeInsets{Top: inset, Left: inset, Bottom: inset, Right: inset})
	nsImg.SetResizingMode(ImageResizingModeStretch)
	return nsImg
}

func ControlAccentColor() color.RGBA {
	if EnsureInitialized() != nil || clsNSColor == 0 || clsNSColorSpace == 0 {
		return color.RGBA{}
	}
	pool := foundation.NewAutoreleasePool()
	defer pool.Drain()

	if uint8(foundation.Send1(clsNSColor, selRespondsToSelector, uintptr(selControlAccentColor))) == 0 {
		return color.RGBA{}
	}
	accent := Color{foundation.Send0(clsNSColor, selControlAccentColor)}
	if accent.IsNil() {
		return color.RGBA{}
	}
	srgb := ColorSpace{foundation.Send0(clsNSColorSpace, selSRGBColorSpace)}
	if srgb.IsNil() {
		return color.RGBA{}
	}
	converted := accent.ColorUsingColorSpace(srgb)
	if converted.IsNil() {
		return color.RGBA{}
	}
	return color.RGBA{
		R: colorComponentToByte(converted.RedComponent()),
		G: colorComponentToByte(converted.GreenComponent()),
		B: colorComponentToByte(converted.BlueComponent()),
		A: 255,
	}
}

func colorComponentToByte(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 255
	}
	return uint8(math.Round(v * 255))
}
