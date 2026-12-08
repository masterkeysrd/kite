//go:build darwin

package appkit

import (
	"sync"
	"sync/atomic"

	"github.com/ebitengine/purego/objc"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
)

var (
	menuTargetClass objc.Class
	menuTargetInst  objc.ID
)

var (
	callbackMu          sync.Mutex
	nextCallbackTag     atomic.Int64
	menuCallbacks       = map[int]func(){}
	statusItemCallbacks = map[int]func(){}

	mainQueueMu sync.Mutex
	mainQueue   []func()
)

func init() {
	nextCallbackTag.Store(1)
}

func registerMenuTarget() error {
	if menuTargetInst != 0 {
		return nil
	}
	methods := []objc.MethodDef{
		{
			Cmd: selMenuItemClicked,
			Fn: func(_ objc.ID, _ objc.SEL, sender objc.ID) {
				if sender == 0 {
					return
				}
				tag := MenuItemFromID(sender).Tag()
				callbackMu.Lock()
				fn := menuCallbacks[tag]
				callbackMu.Unlock()
				if fn != nil {
					fn()
				}
			},
		},
		{
			Cmd: selStatusItemClicked,
			Fn: func(_ objc.ID, _ objc.SEL, sender objc.ID) {
				if sender == 0 {
					return
				}
				tag := int(foundation.Send0(sender, selTag))
				callbackMu.Lock()
				fn := statusItemCallbacks[tag]
				callbackMu.Unlock()
				if fn != nil {
					fn()
				}
			},
		},
		{
			Cmd: selRunMainQueue,
			Fn: func(_ objc.ID, _ objc.SEL, _ objc.ID) {
				DrainMainQueue()
			},
		},
	}

	var err error
	menuTargetClass, err = objc.RegisterClass(
		"KiteMenuTarget",
		objc.GetClass("NSObject"),
		nil,
		nil,
		methods,
	)
	if err != nil {
		return err
	}
	menuTargetInst = foundation.Send0(objc.ID(menuTargetClass), selNew)
	return nil
}

// DispatchMain schedules fn to run on the macOS main thread. If already on
// the main thread, fn runs synchronously.
func DispatchMain(fn func()) {
	if fn == nil {
		return
	}
	if foundation.IsMainThread() {
		fn()
		return
	}
	mainQueueMu.Lock()
	mainQueue = append(mainQueue, fn)
	mainQueueMu.Unlock()

	if EnsureInitialized() != nil || menuTargetInst == 0 {
		return
	}
	foundation.Send3(
		menuTargetInst,
		selPerformSelectorOnMainThreadWithObjectWaitUntilDone,
		uintptr(selRunMainQueue),
		0,
		0,
	)
}

// DrainMainQueue runs all pending closures queued via DispatchMain on the
// current (main) thread.
func DrainMainQueue() {
	for {
		mainQueueMu.Lock()
		if len(mainQueue) == 0 {
			mainQueueMu.Unlock()
			return
		}
		batch := mainQueue
		mainQueue = nil
		mainQueueMu.Unlock()

		for _, fn := range batch {
			fn()
		}
	}
}

func allocTag() int {
	return int(nextCallbackTag.Add(1))
}

func registerMenuCallback(fn func()) int {
	tag := allocTag()
	callbackMu.Lock()
	menuCallbacks[tag] = fn
	callbackMu.Unlock()
	return tag
}

func unregisterMenuCallbacks(tags []int) {
	if len(tags) == 0 {
		return
	}
	callbackMu.Lock()
	for _, tag := range tags {
		delete(menuCallbacks, tag)
	}
	callbackMu.Unlock()
}

func registerStatusItemCallback(fn func()) int {
	tag := allocTag()
	callbackMu.Lock()
	statusItemCallbacks[tag] = fn
	callbackMu.Unlock()
	return tag
}

func unregisterStatusItemCallback(tag int) {
	if tag == 0 {
		return
	}
	callbackMu.Lock()
	delete(statusItemCallbacks, tag)
	callbackMu.Unlock()
}

func (m MenuItem) SetTargetID(target objc.ID) {
	foundation.Send1(m.id, selSetTarget, uintptr(target))
}

func (m Menu) PopUp(item MenuItem, location foundation.Point, view View) bool {
	if m.id == 0 {
		return false
	}
	return msgPopUpMenu(m.id, selPopUpMenuPositioningItemAtLocationInView, item.id, location, view.id)
}

func SeparatorMenuItem() MenuItem {
	if EnsureInitialized() != nil {
		return MenuItem{}
	}
	return MenuItem{foundation.Send0(clsNSMenuItem, selSeparatorItem)}
}

// ShortcutModToAppKit converts Kite [key.Mod] flags into AppKit [ModifierFlags].
func ShortcutModToAppKit(mod key.Mod) ModifierFlags {
	var mask ModifierFlags
	if mod&key.ModShift != 0 {
		mask |= ModifierShift
	}
	if mod&key.ModCtrl != 0 {
		mask |= ModifierControl
	}
	if mod&key.ModAlt != 0 {
		mask |= ModifierOption
	}
	if mod&(key.ModSuper|key.ModMeta) != 0 {
		mask |= ModifierCommand
	}
	return mask
}

// DarwinShortcut parses a portable shortcut string for macOS, returning the
// AppKit keyEquivalent string and modifier mask.
func DarwinShortcut(shortcut string) (keyEquivalent string, mask ModifierFlags, ok bool) {
	spec, parsed := menu.ParseShortcut(shortcut, "darwin")
	if !parsed {
		return "", 0, false
	}
	return spec.KeyEquivalent, ShortcutModToAppKit(spec.Mod), true
}

func roleSelector(role menu.Role) objc.SEL {
	switch role {
	case menu.RoleAbout:
		return selOrderFrontStandardAboutPanel
	case menu.RoleQuit:
		return selTerminate
	case menu.RoleClose:
		return selPerformClose
	case menu.RoleMinimize:
		return selPerformMiniaturize
	case menu.RoleZoom:
		return selPerformZoom
	case menu.RoleCut:
		return selCut
	case menu.RoleCopy:
		return selCopy
	case menu.RolePaste:
		return selPaste
	case menu.RoleSelectAll:
		return selSelectAll
	case menu.RoleUndo:
		return selUndo
	case menu.RoleRedo:
		return selRedo
	default:
		return 0
	}
}

// BuildNSMenu recursively builds a retained NSMenu from m. Callers own the
// returned Menu (calling Release when no longer needed) and must invoke the
// returned cleanup function to unregister callback tags when the menu is
// discarded or replaced.
func BuildNSMenu(m menu.Menu, wrapAction func(func())) (Menu, func()) {
	if EnsureInitialized() != nil {
		return Menu{}, func() {}
	}
	var tags []int
	nsMenu := buildNSMenuRecursive(m.Title, m, wrapAction, &tags)
	var once sync.Once
	cleanup := func() {
		once.Do(func() {
			unregisterMenuCallbacks(tags)
		})
	}
	return nsMenu, cleanup
}

func buildNSMenuRecursive(title string, m menu.Menu, wrapAction func(func()), tags *[]int) Menu {
	nsMenu := NewMenu(title)
	nsMenu.SetAutoenablesItems(false)

	for _, it := range m.Items {
		switch it.Kind {
		case menu.KindSeparator:
			nsMenu.AddMenuItem(SeparatorMenuItem())

		case menu.KindSubmenu:
			subTitle := it.Submenu.Title
			if subTitle == "" {
				subTitle = it.Label
			}
			subMenu := buildNSMenuRecursive(subTitle, it.Submenu, wrapAction, tags)
			item := nsMenu.AddItem(it.Label, 0, "")
			item.SetSubmenu(subMenu)
			subMenu.Release()
			item.SetEnabled(!it.Disabled)
			applyMenuItemIcon(item, it.Icon)

		default:
			keyEquiv, modMask, hasShortcut := DarwinShortcut(it.Shortcut)
			item := nsMenu.AddItem(it.Label, 0, keyEquiv)
			if hasShortcut {
				item.SetKeyEquivalentModifierMask(modMask)
			} else {
				item.SetKeyEquivalent("")
				item.SetKeyEquivalentModifierMask(0)
			}

			if it.OnClick != nil {
				fn := it.OnClick
				if wrapAction != nil {
					orig := fn
					fn = func() { wrapAction(orig) }
				}
				tag := registerMenuCallback(fn)
				*tags = append(*tags, tag)
				item.SetTargetID(menuTargetInst)
				item.SetAction(MenuAction(selMenuItemClicked))
				item.SetTag(tag)
			} else if sel := roleSelector(it.Role); sel != 0 {
				item.SetAction(MenuAction(sel))
			}

			item.SetEnabled(!it.Disabled)
			if it.Checked {
				item.SetState(ControlStateOn)
			} else {
				item.SetState(ControlStateOff)
			}
			applyMenuItemIcon(item, it.Icon)
		}
	}

	return nsMenu
}

func applyMenuItemIcon(item MenuItem, icon menu.Icon) {
	if icon.IsZero() {
		return
	}
	img := NewImageFromGoImage(icon.Image, 16, 16, icon.Template)
	if img.IsNil() {
		return
	}
	item.SetImage(img)
	img.Release()
}
