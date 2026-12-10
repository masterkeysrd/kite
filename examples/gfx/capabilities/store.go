package main

import (
	"context"
	"fmt"
	"slices"
	"sync"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/kitex"
)

const (
	mainWindowWidth  = 1180
	mainWindowHeight = 760
	trayPanelWidth   = 360
	trayPanelHeight  = 260
	trayPanelMinH    = 200
	trayPanelMaxH    = 420
	maxLogEntries    = 24
)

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
	tabAll       sectionTab = "all"
	tabWindow    sectionTab = "window"
	tabMenus     sectionTab = "menus"
	tabTray      sectionTab = "tray"
	tabClipboard sectionTab = "clipboard"
	tabOpen      sectionTab = "open"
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
			Badge:         badgeIdle,
			PanelNotes:    []string{"Menu shortcuts & OS roles ready"},
			PanelBackdrop: gfx.BackdropPanel,
			BgOpacity:     bgOpacityAuto,
			ActiveTab:     tabAll,
			LastMenuEvent: "Ready — trigger any menu item, context action, or tray control.",
			Events:        []string{"App: initialized Kite desktop capabilities."},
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

func (s *capabilitiesStore) setBgOpacity(op bgOpacity) {
	s.update(func(snap *capabilitiesSnapshot) {
		snap.BgOpacity = op
		msg := "MainWindow: background opacity -> " + op.logLabel()
		snap.LastMenuEvent = msg
		s.appendLogLocked(snap, msg)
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
		a.BgOpacity == b.BgOpacity &&
		a.ActiveTab == b.ActiveTab &&
		a.LastMenuEvent == b.LastMenuEvent &&
		slices.Equal(a.PanelNotes, b.PanelNotes) &&
		slices.Equal(a.Events, b.Events)
}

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
