package shell

import (
	"image"
	"image/color"
	"math"
	"sync"

	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/gfx/style"
)

func HasIcons(m menu.Menu) bool {
	for _, it := range m.Items {
		if it.Kind != menu.KindSeparator && it.Icon.Image != nil {
			return true
		}
	}
	return false
}

type templateIconKey struct {
	src  any
	tint style.Color
}

var (
	templateIconMu    sync.Mutex
	templateIconCache = make(map[templateIconKey]*image.NRGBA)
)

const maxTemplateIconCacheEntries = 256

func cacheableImageKey(src image.Image) (any, bool) {
	switch img := src.(type) {
	case *image.NRGBA:
		return img, true
	case *image.RGBA:
		return img, true
	case *image.Alpha:
		return img, true
	case *image.Gray:
		return img, true
	case *image.Paletted:
		return img, true
	case *image.NRGBA64:
		return img, true
	case *image.RGBA64:
		return img, true
	default:
		return nil, false
	}
}

// MenuIconImage returns the image to render for a menu item icon.
// Template icons preserve their source alpha mask while replacing RGB with the
// item's ink color (pal.DisabledInk when disabled, pal.Text otherwise) so
// monochrome templates adapt to light and dark themes.
func MenuIconImage(icon menu.Icon, disabled bool, pal Palette) image.Image {
	if icon.Image == nil || !icon.Template {
		return icon.Image
	}
	tint := pal.Text
	if disabled {
		tint = pal.DisabledInk
	}
	return TintTemplate(icon.Image, tint)
}

func TintTemplate(src image.Image, tint style.Color) image.Image {
	if src == nil {
		return nil
	}
	keyObj, cacheable := cacheableImageKey(src)
	key := templateIconKey{src: keyObj, tint: tint}
	if cacheable {
		templateIconMu.Lock()
		if cached, ok := templateIconCache[key]; ok {
			templateIconMu.Unlock()
			return cached
		}
		templateIconMu.Unlock()
	}

	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return src
	}
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	tintA := uint32(tint.A)
	for y := range h {
		for x := range w {
			_, _, _, a16 := src.At(b.Min.X+x, b.Min.Y+y).RGBA()
			srcA := a16 >> 8
			if srcA == 0 {
				continue
			}
			outA := uint8((srcA*tintA + 127) / 255)
			dst.SetNRGBA(x, y, color.NRGBA{R: tint.R, G: tint.G, B: tint.B, A: outA})
		}
	}

	if cacheable {
		templateIconMu.Lock()
		if len(templateIconCache) >= maxTemplateIconCacheEntries {
			clear(templateIconCache)
		}
		templateIconCache[key] = dst
		templateIconMu.Unlock()
	}
	return dst
}

var (
	menuVectorOnce      sync.Once
	menuChevronTmpl     *image.NRGBA
	menuThinChevronTmpl *image.NRGBA
	menuCheckmarkTmpl   *image.NRGBA
	menuHamburgerTmpl   *image.NRGBA
)

type strokeSeg struct {
	ax, ay, bx, by float64
}

func distToSegment(px, py, ax, ay, bx, by float64) float64 {
	dx, dy := bx-ax, by-ay
	l2 := dx*dx + dy*dy
	if l2 == 0 {
		return math.Hypot(px-ax, py-ay)
	}
	t := ((px-ax)*dx + (py-ay)*dy) / l2
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	return math.Hypot(px-(ax+t*dx), py-(ay+t*dy))
}

func rasterizeStrokeTemplate(size int, halfStroke float64, segs ...strokeSeg) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := range size {
		py := float64(y) + 0.5
		for x := range size {
			px := float64(x) + 0.5
			d := math.Inf(1)
			for _, s := range segs {
				if sd := distToSegment(px, py, s.ax, s.ay, s.bx, s.by); sd < d {
					d = sd
				}
			}
			cov := 0.5 + (halfStroke - d)
			if cov <= 0 {
				continue
			}
			if cov > 1 {
				cov = 1
			}
			a := uint8(math.Round(cov * 255))
			img.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: a})
		}
	}
	return img
}

func initMenuVectorTemplates() {
	menuVectorOnce.Do(func() {
		// 24x24 2x HiDPI rounded-cap templates matching macOS chevron.right,
		// GNOME Adwaita / WinUI thin chevron, and checkmark.
		menuChevronTmpl = rasterizeStrokeTemplate(24, 1.55,
			strokeSeg{8.5, 4.5, 16.0, 12.0},
			strokeSeg{16.0, 12.0, 8.5, 19.5},
		)
		menuThinChevronTmpl = rasterizeStrokeTemplate(24, 1.05,
			strokeSeg{9.5, 4.0, 15.5, 12.0},
			strokeSeg{15.5, 12.0, 9.5, 20.0},
		)
		menuCheckmarkTmpl = rasterizeStrokeTemplate(24, 1.75,
			strokeSeg{4.5, 12.5, 9.5, 18.0},
			strokeSeg{9.5, 18.0, 19.5, 6.5},
		)
		// 32x32 2x HiDPI rounded-cap 3-line menu template matching the
		// macOS line.3.horizontal SF Symbol: strokes span x 5..27 at
		// y 9, 16, 23 with a 3.2px (1.6 logical px) stroke width.
		menuHamburgerTmpl = rasterizeStrokeTemplate(32, 1.6,
			strokeSeg{5, 9, 27, 9},
			strokeSeg{5, 16, 27, 16},
			strokeSeg{5, 23, 27, 23},
		)
	})
}

func ChevronIcon(disabled bool, pal Palette) image.Image {
	initMenuVectorTemplates()
	tint := pal.ChevronInk
	if disabled {
		tint = pal.DisabledInk
	}
	tmpl := menuChevronTmpl
	if pal.ThinChevron {
		tmpl = menuThinChevronTmpl
	}
	return TintTemplate(tmpl, tint)
}

func CheckSlotStyle(checkable, checked, disabled bool, pal Palette) style.Style {
	size := float32(12)
	if pal.CheckBox {
		size = 16
	}
	s := style.S().
		Display(style.DisplayFlex).
		AlignItems(style.AlignCenter).
		JustifyContent(style.JustifyCenter).
		Width(style.Px(size)).
		Height(style.Px(size))
	if pal.CheckBox && checkable {
		if checked {
			borderCol := pal.CheckAccent
			fillCol := style.RGBA(pal.CheckAccent.R, pal.CheckAccent.G, pal.CheckAccent.B, 64)
			if disabled {
				borderCol = pal.DisabledInk
				fillCol = style.Transparent
			}
			s = s.Background(fillCol).Border(style.BorderRounded(1, borderCol, 4))
		} else {
			borderCol := pal.CheckEmptyBorder
			if disabled {
				borderCol = pal.DisabledInk
			}
			s = s.Border(style.BorderRounded(1, borderCol, 4))
		}
	}
	return s
}

func CheckIcon(disabled bool, pal Palette) image.Image {
	initMenuVectorTemplates()
	tint := pal.Text
	if disabled {
		tint = pal.DisabledInk
	}
	return TintTemplate(menuCheckmarkTmpl, tint)
}

func HasChecks(m menu.Menu) bool {
	for _, it := range m.Items {
		if it.Kind != menu.KindSeparator && it.IsCheckable() {
			return true
		}
	}
	return false
}

func estimateShortcutWidth(s string) float32 {
	var est float32
	for _, r := range s {
		switch r {
		case '⌘', '⇧', '⌥', '⌃':
			est += 10.5
		case 'i', 'l', 'I', 'j', 't', 'r', 'f', '!', '.', ',', ':', ';', '|', ' ':
			est += 3.6
		case 'c', 's', 'z', 'v', 'x', 'k', '1', '-', '/':
			est += 5.6
		case 'M', 'W':
			est += 9.5
		default:
			if r >= 'A' && r <= 'Z' {
				est += 7.2
			} else {
				est += 6.4
			}
		}
	}
	return est + 2
}

func HasSubmenus(m menu.Menu) bool {
	for _, it := range m.Items {
		if it.Kind == menu.KindSubmenu {
			return true
		}
	}
	return false
}

// ShortcutFontSize is the font size, in logical px, renderers draw menu
// shortcut labels at. Column widths are measured at this size.
const ShortcutFontSize float32 = 12

// shortcutWidth returns the width reserved for one formatted shortcut: the
// text measured with the real font when measure is set, never less than the
// built-in estimate, rounded up to whole pixels so every row of a level
// reserves the same width and no row's text is wider than its slot.
func shortcutWidth(s string, measure func(string, float32) float32) float32 {
	w := estimateShortcutWidth(s)
	if measure != nil {
		w = max(w, measure(s, ShortcutFontSize))
	}
	return float32(math.Ceil(float64(w)))
}

// ShortcutColumnWidth returns the width of the shortcut column of m: the
// widest formatted shortcut, measured with measure when it is not nil.
// Returns 0 when no item has a shortcut.
func ShortcutColumnWidth(m menu.Menu, shortcutOS string, measure func(string, float32) float32) float32 {
	var maxW float32
	for _, it := range m.Items {
		if it.Kind == menu.KindSeparator || it.Kind == menu.KindSubmenu || it.Shortcut == "" {
			continue
		}
		if formatted := menu.FormatShortcut(it.Shortcut, shortcutOS); formatted != "" {
			maxW = max(maxW, shortcutWidth(formatted, measure))
		}
	}
	return maxW
}

// RightColumnWidth returns the reserved right-column width (in logical px)
// for a menu's shortcuts and submenu chevrons so all shortcuts left-align in
// their own column and long titles never intrude into it. Shortcuts are
// measured with measure when it is not nil. Returns 0 when no item in m has a
// shortcut or submenu.
func RightColumnWidth(m menu.Menu, shortcutOS string, measure func(string, float32) float32) float32 {
	var maxW float32
	for _, it := range m.Items {
		if it.Kind == menu.KindSeparator {
			continue
		}
		if it.Kind == menu.KindSubmenu {
			maxW = max(maxW, 12)
			continue
		}
		if it.Shortcut != "" {
			if formatted := menu.FormatShortcut(it.Shortcut, shortcutOS); formatted != "" {
				maxW = max(maxW, shortcutWidth(formatted, measure))
			}
		}
	}
	return maxW
}
