package gfx

import (
	"image"
	"image/color"
	"math"
	"runtime"
	"strconv"
	"sync"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/gfx/engine"
	"github.com/masterkeysrd/kite/internal/xdg"
	"github.com/masterkeysrd/kite/kitex"
)

const contextMenuBaseZIndex = 3000

type menuOverlayPalette struct {
	barBg              style.Color
	barBorder          style.Color
	popupBg            style.Color
	popupBorder        style.Border
	minWidth           float32
	popupPad           float32
	itemGap            float32
	rowPadV            float32
	rowPadLeft         float32
	rowPadRight        float32
	rowRadius          float32
	fontSize           float32
	iconSize           float32
	leftGap            float32
	sepMarginV         float32
	sepMarginH         float32
	chevronInk         style.Color
	thinChevron        bool
	checkBox           bool
	checkAccent        style.Color
	checkEmptyBorder   style.Color
	separateChevronCol bool
	shadow             style.BoxShadow
	text               style.Color
	hoverStyle         style.Style
	focusStyle         style.Style
	disabledInk        style.Color
	disabled           style.Style
	shortcutInk        style.Color
	dividerBg          style.Color
}

func menuOverlayTheme(scheme event.ColorScheme) menuOverlayPalette {
	return menuOverlayThemeFor(Theme{SystemScheme: scheme, Scheme: scheme}.Normalized(), false)
}

func menuOverlayThemeFor(th Theme, backdropActive bool) menuOverlayPalette {
	return menuOverlayThemeForPlatform(runtime.GOOS, xdg.CurrentDesktop(), th, backdropActive)
}

func menuOverlayThemeForOS(goos string, th Theme, backdropActive bool) menuOverlayPalette {
	return menuOverlayThemeForPlatform(goos, "", th, backdropActive)
}

func menuOverlayThemeForPlatform(goos, desktop string, th Theme, backdropActive bool) menuOverlayPalette {
	dark := th.Scheme == ColorSchemeDark
	isKDE := goos == "linux" && xdg.IsKDE(desktop)

	var minWidth, cornerRadius, popupPad, itemGap, rowPadV, rowPadLeft, rowPadRight, rowRadius float32
	var fontSize, iconSize, leftGap, sepMarginV, sepMarginH float32
	switch {
	case goos == "darwin":
		minWidth = 220
		cornerRadius = 13
		popupPad = 5
		itemGap = 0
		rowPadV, rowPadLeft, rowPadRight = 4, 6, 10
		rowRadius = 8
		fontSize = 13
		iconSize = 14
		leftGap = 5
		sepMarginV, sepMarginH = 4, 10
	case goos == "windows":
		// WinUI 3 MenuFlyout (Windows 11 Fluent 2) geometry.
		minWidth = 220
		cornerRadius = 8
		popupPad = 4
		itemGap = 2
		rowPadV, rowPadLeft, rowPadRight = 6, 10, 11
		rowRadius = 4
		fontSize = 14
		iconSize = 16
		leftGap = 10
		sepMarginV, sepMarginH = 4, 0
	case isKDE:
		// KDE Plasma 6 Breeze QMenu geometry.
		minWidth = 220
		cornerRadius = 6
		popupPad = 4
		itemGap = 1
		rowPadV, rowPadLeft, rowPadRight = 4, 8, 10
		rowRadius = 4
		fontSize = 13
		iconSize = 16
		leftGap = 8
		sepMarginV, sepMarginH = 4, 4
	default:
		// GNOME Adwaita GtkPopoverMenu (and generic Linux/WASM) geometry.
		minWidth = 260
		cornerRadius = 12
		popupPad = 6
		itemGap = 2
		rowPadV, rowPadLeft, rowPadRight = 5, 8, 10
		rowRadius = 6
		fontSize = 13.5
		iconSize = 16
		leftGap = 8
		sepMarginV, sepMarginH = 4, 0
	}

	var barBg, barBorder, popupBg, popupBorderColor, text, shortcutInk, disabledInk, dividerBg style.Color
	var shadow style.BoxShadow
	if dark {
		switch {
		case goos == "windows":
			barBg = style.Hex("#1f1f22")
			barBorder = style.RGBA(255, 255, 255, 26)
			popupBg = style.Hex("#2c2c2c")
			popupBorderColor = style.RGBA(255, 255, 255, 31)
			text = style.White
			shortcutInk = style.RGBA(255, 255, 255, 155) // WinUI TextFillColorSecondary (~61%)
			disabledInk = style.RGBA(255, 255, 255, 92)  // WinUI TextFillColorDisabled (~36%)
			dividerBg = style.RGBA(255, 255, 255, 21)    // WinUI DividerStrokeColorDefault (~8.4%)
		case isKDE:
			barBg = style.Hex("#232629")
			barBorder = style.RGBA(255, 255, 255, 26)
			popupBg = style.Hex("#1b1e20")
			popupBorderColor = style.RGBA(255, 255, 255, 41)
			text = style.Hex("#eff0f1")
			shortcutInk = style.Hex("#9da5ad")
			disabledInk = style.Hex("#6e767d")
			dividerBg = style.RGBA(255, 255, 255, 30)
		case goos == "darwin":
			barBg = style.Hex("#1f1f22")
			barBorder = style.RGBA(255, 255, 255, 26)
			popupBg = style.Hex("#262629")
			popupBorderColor = style.RGBA(255, 255, 255, 31)
			text = style.Hex("#f3f4f6")
			shortcutInk = style.Hex("#9ca3af")
			disabledInk = style.Hex("#6b7280")
			dividerBg = style.RGBA(255, 255, 255, 26)
		default:
			// GNOME Adwaita Dark
			barBg = style.Hex("#242424")
			barBorder = style.RGBA(255, 255, 255, 22)
			popupBg = style.Hex("#363636")
			popupBorderColor = style.RGBA(255, 255, 255, 31)
			text = style.White
			shortcutInk = style.RGBA(255, 255, 255, 140)
			disabledInk = style.RGBA(255, 255, 255, 97)
			dividerBg = style.RGBA(255, 255, 255, 26)
		}
		shadow = style.BoxShadow{OffsetY: 8, Blur: 22, Color: style.RGBA(0, 0, 0, 140)}
		if backdropActive {
			barBg = style.Transparent
			switch {
			case goos == "darwin":
				// Subtle dark tint matching macOS NSMenu over NSGlassEffectView.
				popupBg = style.RGBA(28, 28, 32, 28)
			case goos == "windows":
				// Windows 11 DWMSBT_TRANSIENTWINDOW (Desktop Acrylic) provides its own
				// tint and luminosity layer; keep the client surface clear so Acrylic shines.
				popupBg = style.Transparent
			case isKDE:
				// KDE Breeze QMenu surfaces are opaque rather than blurred.
				popupBg = style.Hex("#1b1e20")
			default:
				popupBg = style.RGBA(48, 48, 48, 178)
			}
			popupBorderColor = style.RGBA(255, 255, 255, 41)
		}
	} else {
		switch {
		case goos == "windows":
			barBg = style.Hex("#f3f3f3")
			barBorder = style.RGBA(0, 0, 0, 20)
			popupBg = style.Hex("#f7f7f7")
			popupBorderColor = style.RGBA(0, 0, 0, 20) // WinUI CardStrokeColorDefault
			text = style.RGBA(0, 0, 0, 228)            // WinUI TextFillColorPrimary (~89.5%)
			shortcutInk = style.RGBA(0, 0, 0, 155)     // WinUI TextFillColorSecondary (~61%)
			disabledInk = style.RGBA(0, 0, 0, 92)      // WinUI TextFillColorDisabled (~36%)
			dividerBg = style.RGBA(0, 0, 0, 18)        // WinUI DividerStrokeColorDefault
			shadow = style.BoxShadow{OffsetY: 8, Blur: 16, Color: style.RGBA(0, 0, 0, 36)}
		case isKDE:
			barBg = style.Hex("#eff0f1")
			barBorder = style.RGBA(0, 0, 0, 24)
			popupBg = style.Hex("#fcfcfc")
			popupBorderColor = style.RGBA(0, 0, 0, 41)
			text = style.Hex("#232629")
			shortcutInk = style.Hex("#6e767d")
			disabledInk = style.Hex("#95a5a6")
			dividerBg = style.RGBA(0, 0, 0, 26)
			shadow = style.BoxShadow{OffsetY: 8, Blur: 20, Color: style.RGBA(0, 0, 0, 48)}
		case goos == "darwin":
			barBg = style.Hex("#f6f6f7")
			barBorder = style.RGBA(0, 0, 0, 20)
			popupBg = style.White
			popupBorderColor = style.RGBA(0, 0, 0, 26)
			text = style.Hex("#111827")
			shortcutInk = style.Hex("#6b7280")
			disabledInk = style.Hex("#9ca3af")
			dividerBg = style.RGBA(0, 0, 0, 20)
			shadow = style.BoxShadow{OffsetY: 8, Blur: 22, Color: style.RGBA(0, 0, 0, 48)}
		default:
			// GNOME Adwaita Light
			barBg = style.Hex("#fafafa")
			barBorder = style.RGBA(0, 0, 0, 20)
			popupBg = style.White
			popupBorderColor = style.RGBA(0, 0, 0, 28)
			text = style.RGBA(0, 0, 0, 217)
			shortcutInk = style.RGBA(0, 0, 0, 128)
			disabledInk = style.RGBA(0, 0, 0, 90)
			dividerBg = style.RGBA(0, 0, 0, 23)
			shadow = style.BoxShadow{OffsetY: 8, Blur: 22, Color: style.RGBA(0, 0, 0, 44)}
		}
		if backdropActive {
			barBg = style.Transparent
			switch {
			case goos == "darwin":
				popupBg = style.RGBA(255, 255, 255, 24)
			case goos == "windows":
				popupBg = style.Transparent
			case isKDE:
				popupBg = style.Hex("#fcfcfc")
			default:
				popupBg = style.RGBA(255, 255, 255, 195)
			}
			popupBorderColor = style.RGBA(0, 0, 0, 26)
		}
	}

	chevronInk := text
	var thinChevron, checkBox, separateChevronCol bool
	var checkAccent, checkEmptyBorder style.Color
	var hoverStyle, focusStyle style.Style
	switch {
	case goos == "darwin":
		accent := style.ColorFromStd(th.Accent)
		if !th.HasAccent() {
			accent = style.Hex("#007aff")
		}
		hoverStyle = style.S().Background(accent).Color(style.White)
		focusStyle = style.S().Background(accent).Color(style.White)
	case goos == "windows":
		chevronInk = shortcutInk
		thinChevron = true
		if dark {
			// WinUI 3 SubtleFillColorSecondary / Tertiary
			hoverStyle = style.S().Background(style.RGBA(255, 255, 255, 16))
			focusStyle = style.S().Background(style.RGBA(255, 255, 255, 24))
		} else {
			hoverStyle = style.S().Background(style.RGBA(0, 0, 0, 10))
			focusStyle = style.S().Background(style.RGBA(0, 0, 0, 16))
		}
	case isKDE:
		// KDE Breeze translucent accent fill + 1px accent outline + checkbox indicator.
		accent := style.ColorFromStd(th.Accent)
		if !th.HasAccent() {
			accent = style.Hex("#3daee9")
		}
		checkBox = true
		separateChevronCol = true
		checkAccent = accent
		if dark {
			checkEmptyBorder = style.RGBA(255, 255, 255, 64)
		} else {
			checkEmptyBorder = style.RGBA(0, 0, 0, 72)
		}
		fillA := uint8(46)
		focusA := uint8(68)
		if dark {
			fillA = 58
			focusA = 84
		}
		hoverStyle = style.S().
			Background(style.RGBA(accent.R, accent.G, accent.B, fillA)).
			Border(style.BorderRounded(1, accent, rowRadius))
		focusStyle = style.S().
			Background(style.RGBA(accent.R, accent.G, accent.B, focusA)).
			Border(style.BorderRounded(1, accent, rowRadius))
	default:
		// GNOME Adwaita subtle neutral hover pill and thin muted submenu chevron.
		chevronInk = shortcutInk
		thinChevron = true
		if dark {
			hoverStyle = style.S().Background(style.RGBA(255, 255, 255, 20))
			focusStyle = style.S().Background(style.RGBA(255, 255, 255, 33))
		} else {
			hoverStyle = style.S().Background(style.RGBA(0, 0, 0, 15))
			focusStyle = style.S().Background(style.RGBA(0, 0, 0, 26))
		}
	}

	popupBorder := style.BorderRounded(1, popupBorderColor, cornerRadius)
	if backdropActive && (goos == "darwin" || goos == "windows") {
		// macOS NSGlassEffectView and Windows 11 DWMWCP_ROUND already render the
		// OS's native rounded hairline rim; avoid drawing a duplicate inner stroke.
		popupBorder = style.BorderRounded(0, style.Transparent, cornerRadius)
	}

	return menuOverlayPalette{
		barBg:              barBg,
		barBorder:          barBorder,
		popupBg:            popupBg,
		popupBorder:        popupBorder,
		minWidth:           minWidth,
		popupPad:           popupPad,
		itemGap:            itemGap,
		rowPadV:            rowPadV,
		rowPadLeft:         rowPadLeft,
		rowPadRight:        rowPadRight,
		rowRadius:          rowRadius,
		fontSize:           fontSize,
		iconSize:           iconSize,
		leftGap:            leftGap,
		sepMarginV:         sepMarginV,
		sepMarginH:         sepMarginH,
		chevronInk:         chevronInk,
		thinChevron:        thinChevron,
		checkBox:           checkBox,
		checkAccent:        checkAccent,
		checkEmptyBorder:   checkEmptyBorder,
		separateChevronCol: separateChevronCol,
		shadow:             shadow,
		text:               text,
		hoverStyle:         hoverStyle,
		focusStyle:         focusStyle,
		disabledInk:        disabledInk,
		disabled: style.S().
			Color(disabledInk).
			Background(style.Transparent).
			Border(style.BorderRounded(1, style.Transparent, rowRadius)).
			Cursor(style.CursorDefault),
		shortcutInk: shortcutInk,
		dividerBg:   dividerBg,
	}
}

type menuRowEntry struct {
	item menu.Item
	btn  *element.ButtonElement
}

type menuPopupLevel struct {
	overlay    *element.ViewElement
	entries    []menuRowEntry
	focused    int
	openSubIdx int
	anchorX    float32
	anchorY    float32
}

type contextMenuSession struct {
	eng      *Engine
	doc      dom.Document
	levels   []*menuPopupLevel
	keySub   event.Subscription
	clickSub event.Subscription
	closed   bool
}

// AttachContextMenuFallback registers Kite's built-in overlay popup renderer as
// the context menu fallback handler on eng.
//
// [Window], [TrayPanel], and [App] attach this fallback automatically; call
// AttachContextMenuFallback directly only when building a [Headless] or [Custom]
// host that should render context menus with Kite's overlay UI.
func AttachContextMenuFallback(eng *Engine) {
	if eng == nil {
		return
	}
	var active *contextMenuSession
	engine.ConfigureMenuHost(eng, func(h *engine.MenuHost) {
		h.OnContextMenuFallback = func(m menu.Menu, x, y float32) {
			if active != nil {
				active.closeUIOnly()
				active = nil
			}
			if len(m.Items) == 0 {
				eng.CloseContextMenu()
				return
			}
			active = openContextMenuSession(eng, m, x, y)
		}
		h.OnContextMenuClose = func() {
			if active != nil {
				active.closeUIOnly()
				active = nil
			}
		}
	})
}

func openContextMenuSession(eng *Engine, m menu.Menu, x, y float32) *contextMenuSession {
	doc := eng.Document()
	s := &contextMenuSession{
		eng: eng,
		doc: doc,
	}
	s.pushLevel(m, max(0, x), max(0, y))
	s.keySub = doc.AddEventListener(event.EventKeyDown, s.handleKeyDown, event.Capture())
	s.clickSub = doc.AddEventListener(event.EventMouseDown, s.handleMouseDown, event.Capture())
	return s
}

func (s *contextMenuSession) pushLevel(m menu.Menu, x, y float32) {
	levelIdx := len(s.levels)
	pal := menuOverlayThemeFor(s.eng.Theme(), s.eng.BackdropActive())
	popupStyle := style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		MinWidth(style.Px(pal.minWidth)).
		Padding(4).
		MarginLeft(max(0, x)).
		MarginTop(max(0, y)).
		Background(pal.popupBg).
		Color(pal.text).
		Border(pal.popupBorder).
		BoxShadow(pal.shadow)

	popup := element.NewView(s.doc)
	popup.SetStyle(popupStyle)
	popup.SetRole("menu")
	if levelIdx == 0 {
		popup.SetID("kite-context-menu")
	} else {
		popup.SetID("kite-context-submenu-" + strconv.Itoa(levelIdx))
	}

	level := &menuPopupLevel{
		overlay:    popup,
		focused:    -1,
		openSubIdx: -1,
		anchorX:    x,
		anchorY:    y,
	}

	hasIcons := menuHasIcons(m)
	hasChecks := menuHasChecks(m)
	hasSubmenus := menuHasSubmenus(m)
	shortcutColW := menuShortcutColumnWidth(m)
	rightColW := menuRightColumnWidth(m)
	for _, rawItem := range m.Items {
		it := rawItem
		if it.Kind == menu.KindSeparator {
			sep := element.NewView(s.doc)
			sep.SetStyle(style.S().
				Height(style.Px(1)).
				Margin(pal.sepMarginV, pal.sepMarginH).
				Background(pal.dividerBg))
			sep.SetRole("separator")
			popup.AppendChild(sep)
			continue
		}

		entryIdx := len(level.entries)
		row := buildMenuItemButton(s.doc, it, pal, hasChecks, hasIcons, hasSubmenus, shortcutColW, rightColW)
		row.OnEvent(event.EventClick, func(e event.Event) {
			if it.Disabled {
				return
			}
			if it.Kind == menu.KindSubmenu {
				s.openSubmenu(levelIdx, entryIdx, row, it.Submenu)
				return
			}
			cb := it.OnClick
			s.close()
			if cb != nil {
				cb()
			}
		})
		row.OnEvent(event.EventMouseEnter, func(event.Event) {
			level.focused = entryIdx
			row.Focus()
			if it.Kind == menu.KindSubmenu && !it.Disabled {
				s.openSubmenu(levelIdx, entryIdx, row, it.Submenu)
			} else {
				s.popTo(levelIdx)
			}
		})

		level.entries = append(level.entries, menuRowEntry{item: it, btn: row})
		popup.AppendChild(row)
	}

	s.levels = append(s.levels, level)
	s.doc.ShowOverlay(popup, contextMenuBaseZIndex+levelIdx)
	s.doc.AppendChild(popup)

	first := level.firstEnabled(0, 1)
	level.focused = first
	var autofocus dom.Element
	if first >= 0 {
		autofocus = level.entries[first].btn
	}
	s.doc.PushScope(&dom.FocusScope{Root: popup, Autofocus: autofocus})
	if first >= 0 {
		level.entries[first].btn.Focus()
	}
}

func menuHasIcons(m menu.Menu) bool {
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

// resolveMenuIconImage returns the image to render for a menu item icon.
// Template icons preserve their source alpha mask while replacing RGB with the
// item's ink color (pal.disabledInk when disabled, pal.text otherwise) so
// monochrome templates adapt to light and dark themes.
func resolveMenuIconImage(icon menu.Icon, disabled bool, pal menuOverlayPalette) image.Image {
	if icon.Image == nil || !icon.Template {
		return icon.Image
	}
	tint := pal.text
	if disabled {
		tint = pal.disabledInk
	}
	return tintTemplateImage(icon.Image, tint)
}

func tintTemplateImage(src image.Image, tint style.Color) image.Image {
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
		// The toolbar ink is intentionally translucent
		// (rgba(29,29,31,210) light / rgba(245,245,247,215) dark);
		// tintTemplateImage multiplies source alpha by the tint alpha,
		// so bake the full alpha into the template to avoid
		// double-multiplication.
		ta := uint32(210)
		if runtime.GOOS == "darwin" {
			for y := range 32 {
				for x := range 32 {
					c := menuHamburgerTmpl.NRGBAAt(x, y)
					c.A = uint8((uint32(c.A)*ta + 127) / 255)
					menuHamburgerTmpl.SetNRGBA(x, y, c)
				}
			}
		}
	})
}

func menuChevronIcon(disabled bool, pal menuOverlayPalette) image.Image {
	initMenuVectorTemplates()
	tint := pal.chevronInk
	if disabled {
		tint = pal.disabledInk
	}
	tmpl := menuChevronTmpl
	if pal.thinChevron {
		tmpl = menuThinChevronTmpl
	}
	return tintTemplateImage(tmpl, tint)
}

func menuCheckSlotStyle(checkable, checked, disabled bool, pal menuOverlayPalette) style.Style {
	size := float32(12)
	if pal.checkBox {
		size = 16
	}
	s := style.S().
		Display(style.DisplayFlex).
		AlignItems(style.AlignCenter).
		JustifyContent(style.JustifyCenter).
		Width(style.Px(size)).
		Height(style.Px(size))
	if pal.checkBox && checkable {
		if checked {
			borderCol := pal.checkAccent
			fillCol := style.RGBA(pal.checkAccent.R, pal.checkAccent.G, pal.checkAccent.B, 64)
			if disabled {
				borderCol = pal.disabledInk
				fillCol = style.Transparent
			}
			s = s.Background(fillCol).Border(style.BorderRounded(1, borderCol, 4))
		} else {
			borderCol := pal.checkEmptyBorder
			if disabled {
				borderCol = pal.disabledInk
			}
			s = s.Border(style.BorderRounded(1, borderCol, 4))
		}
	}
	return s
}

func menuCheckIcon(disabled bool, pal menuOverlayPalette) image.Image {
	initMenuVectorTemplates()
	tint := pal.text
	if disabled {
		tint = pal.disabledInk
	}
	return tintTemplateImage(menuCheckmarkTmpl, tint)
}

// menuHamburgerIcon returns the line.3.horizontal SF Symbols-style hamburger
// template tinted with the theme's toolbar icon ink for the given scheme.
func menuHamburgerIcon(dark bool) image.Image {
	initMenuVectorTemplates()
	return tintTemplateImage(menuHamburgerTmpl, menuToolbarInk(dark))
}

func menuHasChecks(m menu.Menu) bool {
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

func menuHasSubmenus(m menu.Menu) bool {
	for _, it := range m.Items {
		if it.Kind == menu.KindSubmenu {
			return true
		}
	}
	return false
}

func menuShortcutColumnWidth(m menu.Menu) float32 {
	var maxW float32
	for _, it := range m.Items {
		if it.Kind == menu.KindSeparator || it.Kind == menu.KindSubmenu || it.Shortcut == "" {
			continue
		}
		if formatted := menu.FormatShortcut(it.Shortcut, runtime.GOOS); formatted != "" {
			maxW = max(maxW, estimateShortcutWidth(formatted))
		}
	}
	return maxW
}

// menuRightColumnWidth returns the reserved right-column width (in logical px)
// for a menu's shortcuts and submenu chevrons so all shortcuts left-align in
// their own column and long titles never intrude into it. Returns 0 when no
// item in m has a shortcut or submenu.
func menuRightColumnWidth(m menu.Menu) float32 {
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
			if formatted := menu.FormatShortcut(it.Shortcut, runtime.GOOS); formatted != "" {
				maxW = max(maxW, estimateShortcutWidth(formatted))
			}
		}
	}
	return maxW
}

func buildMenuItemButton(doc dom.Document, it menu.Item, pal menuOverlayPalette, reserveCheck, reserveIcon, hasSubmenus bool, shortcutColW, rightColW float32) *element.ButtonElement {
	row := element.NewButton(doc)
	row.SetRole("menuitem")
	row.SetDisabled(it.Disabled)
	if it.ID != "" {
		row.SetID("kite-ctx-item-" + it.ID)
	}

	hover := pal.hoverStyle
	focus := pal.focusStyle
	disabled := pal.disabled
	rowPadL := pal.rowPadRight
	if reserveCheck {
		rowPadL = pal.rowPadLeft
	}
	rowStyle := style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexRow).
		AlignItems(style.AlignCenter).
		JustifyContent(style.JustifyBetween).
		Gap(20).
		Width(style.Pct(100)).
		Padding(pal.rowPadV, pal.rowPadRight, pal.rowPadV, rowPadL).
		FontSize(pal.fontSize).
		Color(pal.text).
		Border(style.BorderRounded(1, style.Transparent, pal.rowRadius)).
		Cursor(style.CursorPointer).
		Focus(&focus).
		Disabled(&disabled)
	if !it.Disabled {
		rowStyle = rowStyle.Hover(&hover)
	} else {
		rowStyle = rowStyle.Color(pal.disabledInk).Cursor(style.CursorDefault)
	}
	row.SetStyle(rowStyle)

	left := element.NewView(doc)
	left.SetStyle(style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexRow).
		AlignItems(style.AlignCenter).
		Flex(1, 0, style.Auto).
		Gap(pal.leftGap))

	if reserveCheck {
		check := element.NewView(doc)
		check.SetStyle(menuCheckSlotStyle(it.IsCheckable(), it.Checked, it.Disabled, pal))
		if it.Checked {
			row.SetAttribute("aria-checked", "true")
			chkImg := element.NewImage(doc, menuCheckIcon(it.Disabled, pal))
			chkImg.SetStyle(style.S().Width(style.Px(11)).Height(style.Px(11)))
			check.AppendChild(chkImg)
		} else if it.IsCheckable() {
			row.SetAttribute("aria-checked", "false")
		}
		left.AppendChild(check)
	}

	if reserveIcon {
		if iconImg := resolveMenuIconImage(it.Icon, it.Disabled, pal); iconImg != nil {
			img := element.NewImage(doc, iconImg)
			img.SetStyle(style.S().Width(style.Px(pal.iconSize)).Height(style.Px(pal.iconSize)))
			left.AppendChild(img)
		} else {
			spacer := element.NewView(doc)
			spacer.SetStyle(style.S().Width(style.Px(pal.iconSize)).Height(style.Px(pal.iconSize)))
			left.AppendChild(spacer)
		}
	}

	label := element.NewText(doc, it.Label)
	label.SetStyle(style.S().WhiteSpace(style.WhiteSpaceNoWrap))
	left.AppendChild(label)
	row.AppendChild(left)

	if pal.separateChevronCol && (shortcutColW > 0 || hasSubmenus) {
		right := element.NewView(doc)
		right.SetStyle(style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexRow).
			AlignItems(style.AlignCenter).
			Gap(10))
		if shortcutColW > 0 {
			scSlot := element.NewView(doc)
			scSlot.SetStyle(style.S().
				Display(style.DisplayFlex).
				FlexDirection(style.FlexRow).
				AlignItems(style.AlignCenter).
				JustifyContent(style.JustifyEnd).
				MinWidth(style.Px(shortcutColW)).
				WhiteSpace(style.WhiteSpaceNoWrap))
			if it.Kind != menu.KindSubmenu && it.Shortcut != "" {
				if formatted := menu.FormatShortcut(it.Shortcut, runtime.GOOS); formatted != "" {
					sc := element.NewText(doc, formatted)
					sc.SetStyle(style.S().Color(pal.shortcutInk).FontSize(12))
					scSlot.AppendChild(sc)
				}
			}
			right.AppendChild(scSlot)
		}
		if hasSubmenus {
			chevSlot := element.NewView(doc)
			chevSlot.SetStyle(style.S().
				Display(style.DisplayFlex).
				AlignItems(style.AlignCenter).
				JustifyContent(style.JustifyEnd).
				Width(style.Px(14)))
			if it.Kind == menu.KindSubmenu {
				arrow := element.NewImage(doc, menuChevronIcon(it.Disabled, pal))
				arrow.SetStyle(style.S().Width(style.Px(11)).Height(style.Px(11)))
				chevSlot.AppendChild(arrow)
			}
			right.AppendChild(chevSlot)
		}
		row.AppendChild(right)
	} else if rightColW > 0 {
		right := element.NewView(doc)
		rightStyle := style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexRow).
			AlignItems(style.AlignCenter).
			MinWidth(style.Px(rightColW)).
			WhiteSpace(style.WhiteSpaceNoWrap)
		if it.Kind == menu.KindSubmenu {
			rightStyle = rightStyle.JustifyContent(style.JustifyEnd)
			arrow := element.NewImage(doc, menuChevronIcon(it.Disabled, pal))
			arrow.SetStyle(style.S().Width(style.Px(11)).Height(style.Px(11)))
			right.AppendChild(arrow)
		} else if it.Shortcut != "" {
			rightStyle = rightStyle.JustifyContent(style.JustifyStart)
			if formatted := menu.FormatShortcut(it.Shortcut, runtime.GOOS); formatted != "" {
				sc := element.NewText(doc, formatted)
				sc.SetStyle(style.S().Color(pal.shortcutInk).FontSize(12))
				right.AppendChild(sc)
			}
		}
		right.SetStyle(rightStyle)
		row.AppendChild(right)
	}

	return row
}

func (s *contextMenuSession) openSubmenu(parentLevelIdx, entryIdx int, row *element.ButtonElement, sub menu.Menu) {
	if parentLevelIdx < 0 || parentLevelIdx >= len(s.levels) {
		return
	}
	parent := s.levels[parentLevelIdx]
	if parent.openSubIdx == entryIdx && len(s.levels) > parentLevelIdx+1 {
		return
	}
	s.popTo(parentLevelIdx)
	if len(sub.Items) == 0 {
		return
	}
	parent.openSubIdx = entryIdx

	x := parent.anchorX + 180
	y := parent.anchorY + float32(entryIdx)*28
	if rect, ok := row.GetBoundingClientRect(); ok && rect.Size.Width > 0 {
		x = rect.Origin.X + rect.Size.Width - 2
		y = rect.Origin.Y
	}
	s.pushLevel(sub, x, y)
}

func (s *contextMenuSession) popTo(levelIdx int) {
	for len(s.levels)-1 > levelIdx {
		s.popTopLevel()
	}
	if levelIdx >= 0 && levelIdx < len(s.levels) {
		s.levels[levelIdx].openSubIdx = -1
	}
}

func (s *contextMenuSession) popTopLevel() {
	if len(s.levels) == 0 {
		return
	}
	top := s.levels[len(s.levels)-1]
	s.levels = s.levels[:len(s.levels)-1]
	s.doc.HideOverlay(top.overlay)
	if parent := top.overlay.Parent(); parent != nil {
		parent.RemoveChild(top.overlay)
	}
	s.doc.PopScope()
	if len(s.levels) > 0 {
		parent := s.levels[len(s.levels)-1]
		parent.openSubIdx = -1
		if parent.focused >= 0 && parent.focused < len(parent.entries) {
			parent.entries[parent.focused].btn.Focus()
		}
	}
}

func (s *contextMenuSession) closeUIOnly() {
	if s.closed {
		return
	}
	s.closed = true
	if s.keySub != nil {
		s.keySub.Cancel()
		s.keySub = nil
	}
	if s.clickSub != nil {
		s.clickSub.Cancel()
		s.clickSub = nil
	}
	for len(s.levels) > 0 {
		s.popTopLevel()
	}
	s.eng.RequestFrame()
}

func (s *contextMenuSession) close() {
	s.closeUIOnly()
	s.eng.CloseContextMenu()
}

func (s *contextMenuSession) handleMouseDown(e event.Event) {
	if s.closed {
		return
	}
	target, ok := e.Target().(dom.Node)
	if !ok {
		s.close()
		return
	}
	for _, lvl := range s.levels {
		if withinNode(lvl.overlay, target) {
			return
		}
	}
	s.close()
}

func (s *contextMenuSession) handleKeyDown(e event.Event) {
	if s.closed || len(s.levels) == 0 {
		return
	}
	ke, ok := e.(*event.KeyEvent)
	if !ok {
		return
	}
	topIdx := len(s.levels) - 1
	top := s.levels[topIdx]
	handled := true

	switch {
	case ke.MatchString("escape"):
		s.close()
	case ke.MatchString("down"):
		next := top.firstEnabled(top.focused+1, 1)
		top.moveFocus(next)
	case ke.MatchString("up"):
		start := top.focused - 1
		if top.focused < 0 {
			start = len(top.entries) - 1
		}
		prev := top.firstEnabled(start, -1)
		top.moveFocus(prev)
	case ke.MatchString("home"):
		top.moveFocus(top.firstEnabled(0, 1))
	case ke.MatchString("end"):
		top.moveFocus(top.firstEnabled(len(top.entries)-1, -1))
	case ke.MatchString("right"):
		if top.focused >= 0 && top.focused < len(top.entries) {
			entry := top.entries[top.focused]
			if entry.item.Kind == menu.KindSubmenu && !entry.item.Disabled {
				s.openSubmenu(topIdx, top.focused, entry.btn, entry.item.Submenu)
			}
		}
	case ke.MatchString("left"):
		if len(s.levels) > 1 {
			s.popTopLevel()
		}
	case ke.MatchString("enter"), ke.MatchString(" "):
		if top.focused >= 0 && top.focused < len(top.entries) {
			entry := top.entries[top.focused]
			if !entry.item.Disabled {
				switch entry.item.Kind {
				case menu.KindSubmenu:
					s.openSubmenu(topIdx, top.focused, entry.btn, entry.item.Submenu)
				case menu.KindAction:
					cb := entry.item.OnClick
					s.close()
					if cb != nil {
						cb()
					}
				}
			}
		}
	default:
		handled = false
	}

	if handled {
		ke.PreventDefault()
		ke.StopPropagation()
	}
}

func (l *menuPopupLevel) firstEnabled(start, step int) int {
	n := len(l.entries)
	if n == 0 {
		return -1
	}
	if start < 0 {
		if step < 0 {
			start = n - 1
		} else {
			start = 0
		}
	}
	for k := range n {
		idx := ((start+step*k)%n + n) % n
		if !l.entries[idx].item.Disabled {
			return idx
		}
	}
	return -1
}

func (l *menuPopupLevel) moveFocus(idx int) {
	if idx >= 0 && idx < len(l.entries) {
		l.focused = idx
		l.entries[idx].btn.Focus()
	}
}

func withinNode(root dom.Element, n dom.Node) bool {
	return root != nil && n != nil && (dom.Node(root) == n || root.Contains(n))
}

// MenuBarProps configures the declarative in-window [MenuBar] component.
type MenuBarProps struct {
	ID    string
	Menu  menu.Menu
	Style style.Style
}

type refCallback func(kitex.HostNode)

func (fn refCallback) SetHostRef(n kitex.HostNode) { fn(n) }

type menuBarInteractionState struct {
	mouseDownHandled bool
	mouseDownAt      time.Time
	lastDismissIdx   int
	lastDismissAt    time.Time
}

// MenuBar renders an in-viewport horizontal menu bar with dropdown overlays for
// top-level submenus (useful on Linux, Web, and headless environments).
var MenuBar = kitex.FC("MenuBar", func(props MenuBarProps) kitex.Node {
	openIdx, setOpenIdx := kitex.UseState(-1)
	floatingActive, setFloatingActive := kitex.UseState(false)
	getDoc := UseDocument()
	hosted := UseAppMenuHosted()
	engineMenu := useEngineAppMenu()
	barRef := kitex.UseRef[*element.ViewElement](nil)
	btnRefs := kitex.UseRef[*map[int]*element.ButtonElement](nil)
	if btnRefs.Current == nil {
		m := make(map[int]*element.ButtonElement)
		btnRefs.Current = &m
	}
	interactRef := kitex.UseRef[*menuBarInteractionState](nil)
	if interactRef.Current == nil {
		interactRef.Current = &menuBarInteractionState{lastDismissIdx: -1}
	}
	effectiveMenu := props.Menu
	if effectiveMenu.IsEmpty() {
		effectiveMenu = engineMenu
	}
	// Rules of Hooks: every hook above and below runs unconditionally on every
	// render, even while the bar is hidden.
	suppressedByButton := false
	if eng := boundEngine(getDoc()); eng != nil {
		suppressedByButton = !engine.AppMenuCustom(eng) && engine.InWindowAppMenuSuppressed(eng)
	}
	// Hide while the OS global menu bar hosts the AppMenu (macOS NSMenu, KDE
	// Global Menu), while an AppMenu-hosting MenuButton is mounted, or when no
	// menu is available: the framework coordinates exactly one active
	// presentation.
	hidden := hosted || suppressedByButton || effectiveMenu.IsEmpty()

	openSubmenuItem := func(idx int, it menu.Item) {
		if it.Disabled || it.Kind != menu.KindSubmenu {
			return
		}
		doc := getDoc()
		floatingEntry, hasFloating := lookupFloatingDropdown(doc)
		if hasFloating {
			anchor := (*btnRefs.Current)[idx]
			if anchor != nil {
				if ar, okA := anchor.GetBoundingClientRect(); okA {
					y := ar.Origin.Y + ar.Size.Height + 5
					if barRef.Current != nil {
						if br, okB := barRef.Current.GetBoundingClientRect(); okB {
							y = br.Origin.Y + br.Size.Height + 2
						}
					}
					dismissIdx := idx
					if floatingEntry.open(it.Submenu, ar.Origin.X, y, func() {
						interactRef.Current.mouseDownHandled = false
						interactRef.Current.lastDismissIdx = dismissIdx
						interactRef.Current.lastDismissAt = time.Now()
						setOpenIdx(-1)
						setFloatingActive(false)
					}) {
						setFloatingActive(true)
						setOpenIdx(idx)
						return
					}
				}
			}
			setFloatingActive(false)
		}
		setOpenIdx(idx)
	}

	kitex.UseEffectCleanup(func() func() {
		if hidden || openIdx() < 0 {
			return nil
		}
		doc := getDoc()
		if doc == nil {
			return nil
		}
		keySub := doc.AddEventListener(event.EventKeyDown, func(ev event.Event) {
			if ke, ok := ev.(*event.KeyEvent); ok && ke.MatchString("escape") {
				setOpenIdx(-1)
				setFloatingActive(false)
				if fe, ok := lookupFloatingDropdown(doc); ok && fe.close != nil {
					fe.close()
				}
				ke.PreventDefault()
				ke.StopPropagation()
			}
		}, event.Capture())
		clickSub := doc.AddEventListener(event.EventMouseDown, func(ev event.Event) {
			target, _ := ev.Target().(dom.Node)
			if !withinNode(barRef.Current, target) {
				setOpenIdx(-1)
				setFloatingActive(false)
				if fe, ok := lookupFloatingDropdown(doc); ok && fe.close != nil {
					fe.close()
				}
			}
		}, event.Capture())

		var hoverSubs []event.Subscription
		for i, rawItem := range effectiveMenu.Items {
			idx := i
			it := rawItem
			if it.Kind != menu.KindSubmenu || it.Disabled {
				continue
			}
			btn := (*btnRefs.Current)[idx]
			if btn == nil {
				continue
			}
			hoverSubs = append(hoverSubs, btn.AddEventListener(event.EventMouseEnter, func(event.Event) {
				if openIdx() < 0 || openIdx() == idx {
					return
				}
				openSubmenuItem(idx, it)
			}))
		}

		return func() {
			keySub.Cancel()
			clickSub.Cancel()
			for _, sub := range hoverSubs {
				sub.Cancel()
			}
		}
	}, hidden, openIdx(), len(effectiveMenu.Items))

	th := UseTheme()
	backdropActive := UseBackdropActive()
	pal := menuOverlayThemeFor(th, backdropActive)

	if hidden {
		return kitex.Empty()
	}

	barStyle := style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexRow).
		AlignItems(style.AlignCenter).
		Gap(4).
		Width(style.Pct(100)).
		Padding(2, 6).
		Background(pal.barBg).
		Color(pal.text).
		Border(style.Border{
			Widths: style.Edges{Bottom: 1},
			Color:  pal.barBorder,
		}).
		Merge(props.Style)

	items := make([]kitex.Node, 0, len(effectiveMenu.Items))
	for i, rawItem := range effectiveMenu.Items {
		idx := i
		it := rawItem
		if it.Kind == menu.KindSeparator {
			items = append(items, View(ViewProps{
				Role:  "separator",
				Style: style.S().Width(style.Px(1)).Height(style.Px(16)).Background(pal.dividerBg).Margin(0, 3),
			}))
			continue
		}

		hover := pal.hoverStyle
		// Resting buttons carry a 1px transparent border so KDE Breeze's
		// 1px accent hover/focus border only swaps color, never grows the
		// button by 2px and shifts window content downward. Padding is
		// reduced by the same 1px per axis to keep the resting visual
		// height identical to the borderless 5/11 geometry.
		btnStyle := style.S().
			Padding(4, 10).
			Color(pal.text).
			FontSize(13).
			Border(style.BorderRounded(1, style.Transparent, pal.rowRadius)).
			Hover(&hover)
		if openIdx() == idx {
			btnStyle = btnStyle.Merge(pal.focusStyle)
		}

		floatingEntry, hasFloating := lookupFloatingDropdown(getDoc())

		var dropdown kitex.Node
		if !floatingActive() && it.Kind == menu.KindSubmenu && openIdx() == idx {
			if anchor := (*btnRefs.Current)[idx]; anchor != nil {
				offsetY := float32(3)
				if barRef.Current != nil {
					if br, okB := barRef.Current.GetBoundingClientRect(); okB {
						if ar, okA := anchor.GetBoundingClientRect(); okA {
							if d := (br.Origin.Y + br.Size.Height) - (ar.Origin.Y + ar.Size.Height); d > 0 {
								offsetY = d
							}
						}
					}
				}
				dropdown = Overlay(
					OverlayProps{
						Config: element.OverlayConfig{
							Anchor:    anchor,
							Placement: geom.PlacementBottom,
							Flip:      true,
							ZIndex:    contextMenuBaseZIndex,
						},
					},
					menuBarDropdown.Props(menuBarDropdownProps{
						Menu:      it.Submenu,
						Palette:   pal,
						ZIndex:    contextMenuBaseZIndex,
						MarginTop: offsetY + 2,
						OnClose:   func() { setOpenIdx(-1) },
					}),
				)
			}
		}

		activateItem := func() {
			if it.Disabled {
				return
			}
			if it.Kind == menu.KindSubmenu {
				if openIdx() == idx {
					setOpenIdx(-1)
					setFloatingActive(false)
					if hasFloating && floatingEntry.close != nil {
						floatingEntry.close()
					}
					return
				}
				st := interactRef.Current
				if hasFloating && st.lastDismissIdx == idx && time.Since(st.lastDismissAt) < 120*time.Millisecond {
					st.lastDismissIdx = -1
					return
				}
				openSubmenuItem(idx, it)
				return
			}
			setOpenIdx(-1)
			setFloatingActive(false)
			if it.OnClick != nil {
				it.OnClick()
			}
		}

		var itemID string
		if it.ID != "" {
			itemID = "kite-menubar-item-" + it.ID
		}
		items = append(items, View(
			ViewProps{Style: style.S().Display(style.DisplayInlineBlock)},
			Button(
				ButtonProps{
					ID:       itemID,
					Role:     "menuitem",
					Disabled: it.Disabled,
					Ref: refCallback(func(n kitex.HostNode) {
						if btn, ok := n.(*element.ButtonElement); ok {
							(*btnRefs.Current)[idx] = btn
						} else if n == nil {
							delete(*btnRefs.Current, idx)
						}
					}),
					Style: btnStyle,
					OnMouseDown: func(ev *event.MouseEvent) {
						if ev.Button != event.ButtonLeft || it.Disabled || it.Kind != menu.KindSubmenu || !hasFloating {
							return
						}
						interactRef.Current.mouseDownHandled = true
						interactRef.Current.mouseDownAt = time.Now()
						activateItem()
					},
					OnPress: func() {
						if interactRef.Current.mouseDownHandled {
							recent := time.Since(interactRef.Current.mouseDownAt) < 500*time.Millisecond
							interactRef.Current.mouseDownHandled = false
							if recent {
								return
							}
						}
						activateItem()
					},
				},
				kitex.Text(it.Label),
			),
			dropdown,
		))
	}

	return View(ViewProps{
		ID:    props.ID,
		Role:  "menubar",
		Ref:   barRef,
		Style: barStyle,
	}, items...)
})

type menuBarDropdownProps struct {
	Menu       menu.Menu
	Palette    menuOverlayPalette
	ZIndex     int
	MarginTop  float32
	MarginLeft float32
	OnClose    func()
}

var menuBarDropdown kitex.Component[menuBarDropdownProps]

func init() {
	menuBarDropdown = kitex.FC("MenuBarDropdown", renderMenuBarDropdownComponent)
}

func renderMenuBarDropdownComponent(p menuBarDropdownProps) kitex.Node {
	openSubIdx, setOpenSubIdx := kitex.UseState(-1)
	rowRefs := kitex.UseRef[*map[int]*element.ButtonElement](nil)
	if rowRefs.Current == nil {
		m := make(map[int]*element.ButtonElement)
		rowRefs.Current = &m
	}

	kitex.UseEffectCleanup(func() func() {
		var subs []event.Subscription
		for i, rawItem := range p.Menu.Items {
			idx := i
			it := rawItem
			btn := (*rowRefs.Current)[idx]
			if btn == nil {
				continue
			}
			subs = append(subs, btn.AddEventListener(event.EventMouseEnter, func(event.Event) {
				if it.Kind == menu.KindSubmenu && !it.Disabled {
					setOpenSubIdx(idx)
				} else {
					setOpenSubIdx(-1)
				}
			}))
		}
		return func() {
			for _, sub := range subs {
				sub.Cancel()
			}
		}
	}, len(p.Menu.Items))

	pal := p.Palette
	panelStyle := style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		MinWidth(style.Px(pal.minWidth)).
		Padding(4).
		MarginTop(p.MarginTop).
		MarginLeft(p.MarginLeft).
		Background(pal.popupBg).
		Color(pal.text).
		Border(pal.popupBorder).
		BoxShadow(pal.shadow)

	hasIcons := menuHasIcons(p.Menu)
	hasChecks := menuHasChecks(p.Menu)
	hasSubmenus := menuHasSubmenus(p.Menu)
	shortcutColW := menuShortcutColumnWidth(p.Menu)
	rightColW := menuRightColumnWidth(p.Menu)
	children := make([]kitex.Node, 0, len(p.Menu.Items))
	for i, rawItem := range p.Menu.Items {
		idx := i
		it := rawItem
		if it.Kind == menu.KindSeparator {
			children = append(children, View(ViewProps{
				Role:  "separator",
				Style: style.S().Height(style.Px(1)).Margin(pal.sepMarginV, pal.sepMarginH).Background(pal.dividerBg),
			}))
			continue
		}
		hover := pal.hoverStyle
		disabled := pal.disabled
		rowPadL := pal.rowPadRight
		if hasChecks {
			rowPadL = pal.rowPadLeft
		}
		rowStyle := style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexRow).
			AlignItems(style.AlignCenter).
			JustifyContent(style.JustifyBetween).
			Gap(20).
			Width(style.Pct(100)).
			Padding(pal.rowPadV, pal.rowPadRight, pal.rowPadV, rowPadL).
			FontSize(pal.fontSize).
			Color(pal.text).
			Border(style.BorderRounded(1, style.Transparent, pal.rowRadius)).
			Disabled(&disabled)
		if !it.Disabled {
			rowStyle = rowStyle.Hover(&hover)
		}
		if openSubIdx() == idx {
			rowStyle = rowStyle.Merge(pal.focusStyle)
		}

		var rowID string
		if it.ID != "" {
			rowID = "kite-menubar-item-" + it.ID
		}

		leftChildren := make([]kitex.Node, 0, 3)
		if hasChecks {
			var checkContent = kitex.Empty()
			if it.Checked {
				checkContent = Image(ImageProps{
					Source: menuCheckIcon(it.Disabled, pal),
					Style:  style.S().Width(style.Px(11)).Height(style.Px(11)),
				})
			}
			leftChildren = append(leftChildren, View(ViewProps{
				Style: menuCheckSlotStyle(it.IsCheckable(), it.Checked, it.Disabled, pal),
			}, checkContent))
		}
		if hasIcons {
			if iconImg := resolveMenuIconImage(it.Icon, it.Disabled, pal); iconImg != nil {
				leftChildren = append(leftChildren, Image(ImageProps{
					Source: iconImg,
					Style:  style.S().Width(style.Px(pal.iconSize)).Height(style.Px(pal.iconSize)),
				}))
			} else {
				leftChildren = append(leftChildren, View(ViewProps{
					Style: style.S().Width(style.Px(pal.iconSize)).Height(style.Px(pal.iconSize)),
				}))
			}
		}
		leftChildren = append(leftChildren, Text(TextProps{
			Style: style.S().WhiteSpace(style.WhiteSpaceNoWrap),
		}, kitex.Text(it.Label)))
		leftNode := View(ViewProps{
			Style: style.S().
				Display(style.DisplayFlex).
				FlexDirection(style.FlexRow).
				AlignItems(style.AlignCenter).
				Flex(1, 0, style.Auto).
				Gap(pal.leftGap),
		}, leftChildren...)

		rightNode := renderMenuRightColumn(it, pal, hasSubmenus, shortcutColW, rightColW)

		var subOverlay kitex.Node
		if it.Kind == menu.KindSubmenu && openSubIdx() == idx {
			if anchor := (*rowRefs.Current)[idx]; anchor != nil {
				subOverlay = Overlay(
					OverlayProps{
						Config: element.OverlayConfig{
							Anchor:    anchor,
							Placement: geom.PlacementRight,
							Flip:      true,
							ZIndex:    p.ZIndex + 1,
						},
					},
					menuBarDropdown.Props(menuBarDropdownProps{
						Menu:       it.Submenu,
						Palette:    pal,
						ZIndex:     p.ZIndex + 1,
						MarginLeft: -4,
						OnClose:    p.OnClose,
					}),
				)
			}
		}

		children = append(children, View(
			ViewProps{Style: style.S().Width(style.Pct(100))},
			Button(
				ButtonProps{
					ID:       rowID,
					Role:     "menuitem",
					Disabled: it.Disabled,
					Ref: refCallback(func(n kitex.HostNode) {
						if btn, ok := n.(*element.ButtonElement); ok {
							(*rowRefs.Current)[idx] = btn
						} else if n == nil {
							delete(*rowRefs.Current, idx)
						}
					}),
					Style: rowStyle,
					OnPress: func() {
						if it.Disabled {
							return
						}
						if it.Kind == menu.KindSubmenu {
							setOpenSubIdx(idx)
							return
						}
						if p.OnClose != nil {
							p.OnClose()
						}
						if it.OnClick != nil {
							it.OnClick()
						}
					},
				},
				leftNode,
				rightNode,
			),
			subOverlay,
		))
	}

	return View(ViewProps{Role: "menu", Style: panelStyle}, children...)
}

func renderMenuRightColumn(it menu.Item, pal menuOverlayPalette, hasSubmenus bool, shortcutColW, rightColW float32) kitex.Node {
	if pal.separateChevronCol && (shortcutColW > 0 || hasSubmenus) {
		var cols []kitex.Node
		if shortcutColW > 0 {
			var scContent = kitex.Empty()
			if it.Kind != menu.KindSubmenu && it.Shortcut != "" {
				if formatted := menu.FormatShortcut(it.Shortcut, runtime.GOOS); formatted != "" {
					scContent = Text(TextProps{Style: style.S().Color(pal.shortcutInk).FontSize(12)}, kitex.Text(formatted))
				}
			}
			cols = append(cols, View(ViewProps{
				Style: style.S().
					Display(style.DisplayFlex).
					FlexDirection(style.FlexRow).
					AlignItems(style.AlignCenter).
					JustifyContent(style.JustifyEnd).
					MinWidth(style.Px(shortcutColW)).
					WhiteSpace(style.WhiteSpaceNoWrap),
			}, scContent))
		}
		if hasSubmenus {
			var chevContent = kitex.Empty()
			if it.Kind == menu.KindSubmenu {
				chevContent = Image(ImageProps{
					Source: menuChevronIcon(it.Disabled, pal),
					Style:  style.S().Width(style.Px(11)).Height(style.Px(11)),
				})
			}
			cols = append(cols, View(ViewProps{
				Style: style.S().
					Display(style.DisplayFlex).
					AlignItems(style.AlignCenter).
					JustifyContent(style.JustifyEnd).
					Width(style.Px(14)),
			}, chevContent))
		}
		return View(ViewProps{
			Style: style.S().
				Display(style.DisplayFlex).
				FlexDirection(style.FlexRow).
				AlignItems(style.AlignCenter).
				Gap(10),
		}, cols...)
	}
	if rightColW <= 0 {
		return nil
	}
	rightStyle := style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexRow).
		AlignItems(style.AlignCenter).
		MinWidth(style.Px(rightColW)).
		WhiteSpace(style.WhiteSpaceNoWrap)
	var rightContent = kitex.Empty()
	if it.Kind == menu.KindSubmenu {
		rightStyle = rightStyle.JustifyContent(style.JustifyEnd)
		rightContent = Image(ImageProps{
			Source: menuChevronIcon(it.Disabled, pal),
			Style:  style.S().Width(style.Px(11)).Height(style.Px(11)),
		})
	} else if it.Shortcut != "" {
		rightStyle = rightStyle.JustifyContent(style.JustifyStart)
		if formatted := menu.FormatShortcut(it.Shortcut, runtime.GOOS); formatted != "" {
			rightContent = Text(TextProps{Style: style.S().Color(pal.shortcutInk).FontSize(12)}, kitex.Text(formatted))
		}
	}
	return View(ViewProps{Style: rightStyle}, rightContent)
}
