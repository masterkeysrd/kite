package main

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"sync"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/kitex"
)

const (
	mainWindowWidth  = 960
	mainWindowHeight = 680
	trayPanelWidth   = 360
	trayPanelHeight  = 260
	trayPanelMinH    = 200
	trayPanelMaxH    = 420
	maxLogEntries    = 24
)

// --- Procedural Icons --------------------------------------------------------

type trayBadgeState int

const (
	badgeIdle trayBadgeState = iota
	badgeActive
	badgeAlert
)

func (b trayBadgeState) String() string {
	switch b {
	case badgeActive:
		return "active"
	case badgeAlert:
		return "alert"
	default:
		return "idle"
	}
}

func (b trayBadgeState) Label() string {
	switch b {
	case badgeActive:
		return "Active"
	case badgeAlert:
		return "Alert"
	default:
		return "Idle"
	}
}

func (b trayBadgeState) Next() trayBadgeState {
	switch b {
	case badgeIdle:
		return badgeActive
	case badgeActive:
		return badgeAlert
	default:
		return badgeIdle
	}
}

// Pre-synthesized icon instances preserve pointer identity across renders so
// declarative hooks like gfx.UseTrayIcon only push OS updates when the state changes.
var (
	trayIcons = map[trayBadgeState]tray.Icon{
		badgeIdle:   synthesizeTrayIcon(badgeIdle),
		badgeActive: synthesizeTrayIcon(badgeActive),
		badgeAlert:  synthesizeTrayIcon(badgeAlert),
	}
	trayPreviewLight = map[trayBadgeState]image.Image{
		badgeIdle:   synthesizeTrayPreviewIcon(badgeIdle, color.NRGBA{R: 17, G: 24, B: 39, A: 255}),
		badgeActive: synthesizeTrayIcon(badgeActive).Image,
		badgeAlert:  synthesizeTrayIcon(badgeAlert).Image,
	}
	trayPreviewDark = map[trayBadgeState]image.Image{
		badgeIdle: synthesizeTrayPreviewIcon(
			badgeIdle,
			color.NRGBA{R: 232, G: 241, B: 243, A: 255},
		),
		badgeActive: synthesizeTrayIcon(badgeActive).Image,
		badgeAlert:  synthesizeTrayIcon(badgeAlert).Image,
	}
	actionIcons = map[string]image.Image{
		"kite":    synthesizeActionIcon("kite", true),
		"refresh": synthesizeActionIcon("refresh", false),
		"layers":  synthesizeActionIcon("layers", true),
		"badge":   synthesizeActionIcon("badge", false),
		"panel":   synthesizeActionIcon("panel", true),
		"bolt":    synthesizeActionIcon("bolt", false),
	}
)

func trayIconFor(state trayBadgeState) tray.Icon {
	if ic, ok := trayIcons[state]; ok {
		return ic
	}
	return trayIcons[badgeIdle]
}

func previewTrayIconFor(state trayBadgeState, pal palette) image.Image {
	if pal.Name == "dark" {
		if img, ok := trayPreviewDark[state]; ok {
			return img
		}
		return trayPreviewDark[badgeIdle]
	}
	if img, ok := trayPreviewLight[state]; ok {
		return img
	}
	return trayPreviewLight[badgeIdle]
}

func synthesizeTrayPreviewIcon(state trayBadgeState, kiteRGB color.NRGBA) image.Image {
	const size = 22
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	cx, cy := 10.5, 9.5
	rx, ry := 7.0, 8.0
	for y := range size {
		for x := range size {
			px, py := float64(x)+0.5, float64(y)+0.5
			dx := math.Abs(px-cx) / rx
			dy := math.Abs(py-cy) / ry
			alpha := smoothCoverage((dx + dy - 1.0) * 5.2)
			if alpha > 0 {
				onVert := math.Abs(px-cx) < 0.7 && py >= cy-4.0 && py <= cy+4.5
				onHoriz := math.Abs(py-cy) < 0.7 && px >= cx-3.8 && px <= cx+3.8
				if onVert || onHoriz {
					alpha *= 0.25
				}
			}
			tailDist := pointToSegmentDist(px, py, cx, cy+ry-0.8, cx+2.4, cy+ry+2.4) - 0.85
			if tailCov := smoothCoverage(tailDist); tailCov > alpha {
				alpha = tailCov
			}
			if alpha > 0 {
				blendPixel(img, x, y, kiteRGB.R, kiteRGB.G, kiteRGB.B, alpha)
			}
		}
	}
	return img
}

func synthesizeTrayIcon(state trayBadgeState) tray.Icon {
	const size = 22
	img := image.NewRGBA(image.Rect(0, 0, size, size))

	kiteRGB := color.NRGBA{R: 0, G: 0, B: 0, A: 255}
	template := state == badgeIdle
	if !template {
		kiteRGB = color.NRGBA{R: 17, G: 111, B: 115, A: 255}
	}

	cx, cy := 10.5, 9.5
	rx, ry := 7.0, 8.0
	for y := range size {
		for x := range size {
			px, py := float64(x)+0.5, float64(y)+0.5

			// Kite diamond body.
			dx := math.Abs(px-cx) / rx
			dy := math.Abs(py-cy) / ry
			distDiamond := (dx + dy - 1.0) * 5.2
			alpha := smoothCoverage(distDiamond)

			// Crisp inner spar cutout on template/idle icon for contrast.
			if alpha > 0 {
				onVert := math.Abs(px-cx) < 0.7 && py >= cy-4.0 && py <= cy+4.5
				onHoriz := math.Abs(py-cy) < 0.7 && px >= cx-3.8 && px <= cx+3.8
				if onVert || onHoriz {
					alpha *= 0.25
				}
			}

			// Small kite tail notch below the bottom vertex.
			tailDist := pointToSegmentDist(px, py, cx, cy+ry-0.8, cx+2.4, cy+ry+2.4) - 0.85
			if tailCov := smoothCoverage(tailDist); tailCov > alpha {
				alpha = tailCov
			}

			if alpha > 0 {
				blendPixel(img, x, y, kiteRGB.R, kiteRGB.G, kiteRGB.B, alpha)
			}
		}
	}

	if state != badgeIdle {
		dotColor := color.NRGBA{R: 21, G: 156, B: 108, A: 255}
		if state == badgeAlert {
			dotColor = color.NRGBA{R: 224, G: 72, B: 62, A: 255}
		}
		dx, dy := 16.5, 16.5
		for y := range size {
			for x := range size {
				px, py := float64(x)+0.5, float64(y)+0.5
				d := math.Hypot(px-dx, py-dy)
				if ringCov := smoothCoverage(d - 4.5); ringCov > 0 {
					blendPixel(img, x, y, 255, 255, 255, ringCov)
				}
				if dotCov := smoothCoverage(d - 3.2); dotCov > 0 {
					blendPixel(img, x, y, dotColor.R, dotColor.G, dotColor.B, dotCov)
				}
			}
		}
	}

	return tray.Icon{
		Image:    img,
		Template: template,
	}
}

func synthesizeActionIcon(kind string, template bool) image.Image {
	const size = 16
	img := image.NewRGBA(image.Rect(0, 0, size, size))

	ink := color.NRGBA{R: 17, G: 111, B: 115, A: 255}
	accent := color.NRGBA{R: 241, G: 174, B: 88, A: 255}
	if template {
		ink = color.NRGBA{R: 0, G: 0, B: 0, A: 255}
		accent = ink
	}

	for y := range size {
		for x := range size {
			px, py := float64(x)+0.5, float64(y)+0.5
			switch kind {
			case "kite":
				d := (math.Abs(px-8)/5.5 + math.Abs(py-8)/5.5 - 1.0) * 4.0
				if cov := smoothCoverage(d); cov > 0 {
					blendPixel(img, x, y, ink.R, ink.G, ink.B, cov)
				}
			case "refresh":
				r := math.Hypot(px-8, py-8)
				ring := math.Abs(r-4.8) - 1.1
				angle := math.Atan2(py-8, px-8)
				if angle > -0.4 && angle < 0.7 {
					ring = 1.0
				}
				if cov := smoothCoverage(ring); cov > 0 {
					blendPixel(img, x, y, ink.R, ink.G, ink.B, cov)
				}
				if cov := smoothCoverage(math.Hypot(px-12.5, py-5.2) - 1.7); cov > 0 {
					blendPixel(img, x, y, accent.R, accent.G, accent.B, cov)
				}
			case "layers":
				top := math.Abs(py-4.5) - 1.1
				mid := math.Abs(py-8.0) - 1.1
				bot := math.Abs(py-11.5) - 1.1
				if px >= 3 && px <= 13 {
					cov := max(smoothCoverage(top), max(smoothCoverage(mid), smoothCoverage(bot)))
					if cov > 0 {
						blendPixel(img, x, y, ink.R, ink.G, ink.B, cov)
					}
				}
			case "badge":
				if cov := smoothCoverage(math.Hypot(px-7.5, py-8.5) - 4.6); cov > 0 {
					blendPixel(img, x, y, ink.R, ink.G, ink.B, cov)
				}
				if cov := smoothCoverage(math.Hypot(px-12.0, py-4.0) - 2.4); cov > 0 {
					blendPixel(img, x, y, accent.R, accent.G, accent.B, cov)
				}
			case "panel":
				inBox := px >= 2.5 && px <= 13.5 && py >= 2.5 && py <= 13.5
				border := min(min(px-2.5, 13.5-px), min(py-2.5, 13.5-py))
				if inBox && (border < 1.5 || py < 6.0) {
					blendPixel(img, x, y, ink.R, ink.G, ink.B, 0.95)
				}
			default: // "bolt"
				d := math.Abs((px-8)+(py-8)*0.45) - 1.6
				if py >= 2.5 && py <= 13.5 {
					if cov := smoothCoverage(d); cov > 0 {
						blendPixel(img, x, y, accent.R, accent.G, accent.B, cov)
					}
				}
			}
		}
	}
	return img
}

func smoothCoverage(sd float64) float64 {
	if sd >= 0.75 {
		return 0
	}
	if sd <= -0.75 {
		return 1
	}
	return 0.5 - sd/1.5
}

func pointToSegmentDist(px, py, ax, ay, bx, by float64) float64 {
	abx, aby := bx-ax, by-ay
	apx, apy := px-ax, py-ay
	denom := abx*abx + aby*aby
	if denom == 0 {
		return math.Hypot(apx, apy)
	}
	t := math.Max(0, math.Min(1, (apx*abx+apy*aby)/denom))
	return math.Hypot(px-(ax+t*abx), py-(ay+t*aby))
}

func blendPixel(img *image.RGBA, x, y int, r, g, b uint8, alpha float64) {
	if alpha <= 0 {
		return
	}
	if alpha > 1 {
		alpha = 1
	}
	cur := img.RGBAAt(x, y)
	srcA := alpha
	dstA := float64(cur.A) / 255.0
	outA := srcA + dstA*(1-srcA)
	if outA <= 0 {
		return
	}
	srcR := float64(r) * srcA
	srcG := float64(g) * srcA
	srcB := float64(b) * srcA
	outR := srcR + float64(cur.R)*(1-srcA)
	outG := srcG + float64(cur.G)*(1-srcA)
	outB := srcB + float64(cur.B)*(1-srcA)
	img.SetRGBA(x, y, color.RGBA{
		R: uint8(math.Round(min(255, outR))),
		G: uint8(math.Round(min(255, outG))),
		B: uint8(math.Round(min(255, outB))),
		A: uint8(math.Round(min(255, outA*255.0))),
	})
}

// --- Shared Capabilities State -----------------------------------------------

var (
	trayTitles = []string{"Kite", "Kite: Ready", "Kite (2)", "Kite: Busy"}
	trayTips   = []string{
		"Kite Capabilities — Click to toggle panel",
		"Kite Capabilities — Live tray telemetry active",
		"Kite Capabilities — Right-click for quick actions",
	}
)

type sectionTab string

const (
	tabAll        sectionTab = "all"
	tabMenus      sectionTab = "menus"
	tabTray       sectionTab = "tray"
	tabAppearance sectionTab = "appearance"
	tabClipboard  sectionTab = "clipboard"
	tabOpen       sectionTab = "open"
)

type capabilitiesSnapshot struct {
	Badge           trayBadgeState
	TitleIdx        int
	TooltipIdx      int
	CustomTitleBar  bool
	AppMenuHosted   bool
	AppMenuPref     gfx.AppMenuPreference
	ContextMenuPref gfx.ContextMenuPreference
	Pinned          bool
	PanelVisible    bool
	PanelOpens      int
	PanelNotes      []string
	PanelBackdrop   gfx.Backdrop
	SurfaceOpacity  surfaceOpacity
	BgOpacity       bgOpacity
	ActiveTab       sectionTab
	LastMenuEvent   string
	Events          []string
}

func (s capabilitiesSnapshot) TrayTitle() string {
	return trayTitles[s.TitleIdx%len(trayTitles)]
}

func (s capabilitiesSnapshot) TrayTooltip() string {
	return trayTips[s.TooltipIdx%len(trayTips)]
}

func (s capabilitiesSnapshot) TrayIcon() tray.Icon {
	return trayIconFor(s.Badge)
}

type capabilitiesStore struct {
	mu   sync.Mutex
	snap capabilitiesSnapshot
	subs map[int]func(capabilitiesSnapshot)
	next int
	// setAppMenuCustomPref, when set, drives the host's AppMenu preference
	// (gfx.AppMenuCustom suppression) so in-window menu toggles suppress the
	// OS global bar instead of clearing the registered AppMenu.
	setAppMenuCustomPref func(bool)
	// document, when set, exposes the mounted document so callbacks outside
	// the render phase can reach the hosting engine.
	document func() dom.Document
}

// doc returns the document bound to the store, or nil when unset.
func (s *capabilitiesStore) doc() dom.Document {
	if s == nil || s.document == nil {
		return nil
	}
	return s.document()
}

func newCapabilitiesStore() *capabilitiesStore {
	return &capabilitiesStore{
		snap: capabilitiesSnapshot{
			Badge:          badgeIdle,
			PanelNotes:     []string{"Menu shortcuts & OS roles ready"},
			PanelBackdrop:  gfx.BackdropPanel,
			SurfaceOpacity: surfaceBalanced,
			BgOpacity:      bgOpacityAuto,
			ActiveTab:      tabAll,
			LastMenuEvent:  "Ready — trigger any menu item, context action, or tray control.",
			Events:         []string{"Initialized Kite desktop capabilities."},
		},
		subs: make(map[int]func(capabilitiesSnapshot)),
	}
}

func (s *capabilitiesStore) snapshot() capabilitiesSnapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.snap
	out.PanelNotes = slices.Clone(s.snap.PanelNotes)
	out.Events = slices.Clone(s.snap.Events)
	return out
}

func (s *capabilitiesStore) subscribe(fn func(capabilitiesSnapshot)) func() {
	s.mu.Lock()
	id := s.next
	s.next++
	s.subs[id] = fn
	s.mu.Unlock()
	return func() {
		s.mu.Lock()
		delete(s.subs, id)
		s.mu.Unlock()
	}
}

func (s *capabilitiesStore) update(fn func(*capabilitiesSnapshot)) capabilitiesSnapshot {
	s.mu.Lock()
	fn(&s.snap)
	out := s.snap
	out.PanelNotes = slices.Clone(s.snap.PanelNotes)
	out.Events = slices.Clone(s.snap.Events)
	subs := make([]func(capabilitiesSnapshot), 0, len(s.subs))
	for _, sub := range s.subs {
		subs = append(subs, sub)
	}
	s.mu.Unlock()

	for _, sub := range subs {
		sub(out)
	}
	return out
}

func (s *capabilitiesStore) appendLogLocked(snap *capabilitiesSnapshot, msg string) {
	snap.Events = append(snap.Events, msg)
	if len(snap.Events) > maxLogEntries {
		snap.Events = snap.Events[len(snap.Events)-maxLogEntries:]
	}
}

func (s *capabilitiesStore) log(msg string) {
	s.update(func(snap *capabilitiesSnapshot) {
		snap.LastMenuEvent = msg
		s.appendLogLocked(snap, msg)
	})
}

func (s *capabilitiesStore) clearLog() {
	s.update(func(snap *capabilitiesSnapshot) {
		snap.Events = nil
		snap.LastMenuEvent = "Event log cleared."
	})
}

func (s *capabilitiesStore) setBadge(b trayBadgeState, source string) {
	s.update(func(snap *capabilitiesSnapshot) {
		snap.Badge = b
		msg := fmt.Sprintf("%s: tray badge -> %s (template=%v)", source, b.Label(), b == badgeIdle)
		snap.LastMenuEvent = msg
		s.appendLogLocked(snap, msg)
	})
}

func (s *capabilitiesStore) cycleIcon(source string) {
	s.update(func(snap *capabilitiesSnapshot) {
		snap.Badge = snap.Badge.Next()
		msg := fmt.Sprintf(
			"%s: tray icon -> %s (template=%v)",
			source, snap.Badge.Label(), snap.Badge == badgeIdle,
		)
		snap.LastMenuEvent = msg
		s.appendLogLocked(snap, msg)
	})
}

func (s *capabilitiesStore) cycleTitle(source string) {
	s.update(func(snap *capabilitiesSnapshot) {
		snap.TitleIdx = (snap.TitleIdx + 1) % len(trayTitles)
		msg := fmt.Sprintf("%s: tray title -> %q", source, snap.TrayTitle())
		snap.LastMenuEvent = msg
		s.appendLogLocked(snap, msg)
	})
}

func (s *capabilitiesStore) cycleTooltip(source string) {
	s.update(func(snap *capabilitiesSnapshot) {
		snap.TooltipIdx = (snap.TooltipIdx + 1) % len(trayTips)
		msg := fmt.Sprintf("%s: tray tooltip updated", source)
		snap.LastMenuEvent = msg
		s.appendLogLocked(snap, msg)
	})
}

func (s *capabilitiesStore) toggleInWindowBar(source string) {
	custom := s.snapshot().AppMenuPref != gfx.AppMenuCustom
	if s.setAppMenuCustomPref != nil {
		s.setAppMenuCustomPref(!custom)
	} else if doc := s.doc(); doc != nil {
		if eng, ok := dom.HostAs[*gfx.Engine](doc); ok {
			pref := gfx.AppMenuCustom
			if !custom {
				pref = gfx.AppMenuNative
			}
			gfx.SetAppMenuPreference(eng, pref)
		}
	}
	s.update(func(snap *capabilitiesSnapshot) {
		if custom {
			snap.AppMenuPref = gfx.AppMenuNative
		} else {
			snap.AppMenuPref = gfx.AppMenuCustom
		}
		msg := fmt.Sprintf("%s: In-Window MenuBar = %v", source, !custom)
		snap.LastMenuEvent = msg
		s.appendLogLocked(snap, msg)
	})
}

func (s *capabilitiesStore) setPinned(pinned bool, source string) {
	s.update(func(snap *capabilitiesSnapshot) {
		snap.Pinned = pinned
		msg := fmt.Sprintf("%s: tray panel pinned = %v", source, pinned)
		snap.LastMenuEvent = msg
		s.appendLogLocked(snap, msg)
	})
}

func (s *capabilitiesStore) setPanelVisible(visible bool) {
	s.update(func(snap *capabilitiesSnapshot) {
		if snap.PanelVisible == visible {
			return
		}
		snap.PanelVisible = visible
		if visible {
			snap.PanelOpens++
			s.appendLogLocked(snap, fmt.Sprintf("Tray Panel: opened (#%d)", snap.PanelOpens))
		} else {
			s.appendLogLocked(snap, "Tray Panel: hidden (work paused)")
		}
	})
}

func (s *capabilitiesStore) addPanelNote() {
	s.update(func(snap *capabilitiesSnapshot) {
		idx := len(snap.PanelNotes) + 1
		snap.PanelNotes = append(snap.PanelNotes, fmt.Sprintf("Auto-height status item #%d", idx))
		s.appendLogLocked(snap, fmt.Sprintf("Tray Panel: added row #%d", idx))
	})
}

func (s *capabilitiesStore) removePanelNote() {
	s.update(func(snap *capabilitiesSnapshot) {
		if len(snap.PanelNotes) == 0 {
			return
		}
		snap.PanelNotes = snap.PanelNotes[:len(snap.PanelNotes)-1]
		s.appendLogLocked(snap, fmt.Sprintf(
			"Tray Panel: removed row (remaining=%d)", len(snap.PanelNotes),
		))
	})
}

func useCapabilitiesStore(store *capabilitiesStore) capabilitiesSnapshot {
	snap, setSnap := kitex.UseState(store.snapshot())
	kitex.UseEffectCleanup(func() func() {
		if cur := store.snapshot(); !snapshotsEqual(cur, snap()) {
			setSnap(cur)
		}
		return store.subscribe(func(next capabilitiesSnapshot) {
			setSnap(next)
		})
	}, store)
	return snap()
}

func snapshotsEqual(a, b capabilitiesSnapshot) bool {
	return a.Badge == b.Badge &&
		a.TitleIdx == b.TitleIdx &&
		a.TooltipIdx == b.TooltipIdx &&
		a.CustomTitleBar == b.CustomTitleBar &&
		a.AppMenuHosted == b.AppMenuHosted &&
		a.AppMenuPref == b.AppMenuPref &&
		a.ContextMenuPref == b.ContextMenuPref &&
		a.Pinned == b.Pinned &&
		a.PanelVisible == b.PanelVisible &&
		a.PanelOpens == b.PanelOpens &&
		a.PanelBackdrop == b.PanelBackdrop &&
		a.SurfaceOpacity == b.SurfaceOpacity &&
		a.BgOpacity == b.BgOpacity &&
		a.ActiveTab == b.ActiveTab &&
		a.LastMenuEvent == b.LastMenuEvent &&
		slices.Equal(a.PanelNotes, b.PanelNotes) &&
		slices.Equal(a.Events, b.Events)
}

// --- Host Action Contracts ---------------------------------------------------

type contextMenuHost interface {
	ShowContextMenu(m menu.Menu, x, y float32)
}

type openAction func(context.Context, string) error

type hostActions struct {
	ShowMainWindow           func()
	HideMainWindow           func()
	TogglePanel              func()
	HidePanel                func()
	SetPanelPinned           func(bool)
	SetContextMenuPreference func(gfx.ContextMenuPreference) gfx.ContextMenuPreference
	SetAppMenuPreference     func(gfx.AppMenuPreference)
	ShowCustomTitleBarWindow func()
	SetColorSchemePreference func(gfx.Preference)
	SetMainOpacity           func(float32)
	SetMainBackdrop          func(gfx.Backdrop) bool
	SetPanelBackdrop         func(gfx.Backdrop) bool
	UpdateTray               func(capabilitiesSnapshot)
	Quit                     func()
	OpenURL                  openAction
	OpenPath                 openAction
	RevealPath               openAction
}
