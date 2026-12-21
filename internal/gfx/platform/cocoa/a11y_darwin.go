//go:build darwin

package cocoa

import (
	"sync"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/masterkeysrd/kite/core/a11y"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
)

const appKitPath = "/System/Library/Frameworks/AppKit.framework/AppKit"

var (
	selIsAccessibilityElement   = objc.RegisterName("isAccessibilityElement")
	selAccessibilityParent      = objc.RegisterName("accessibilityParent")
	selAccessibilityChildren    = objc.RegisterName("accessibilityChildren")
	selAccessibilityRole        = objc.RegisterName("accessibilityRole")
	selAccessibilitySubrole     = objc.RegisterName("accessibilitySubrole")
	selAccessibilityRoleDesc    = objc.RegisterName("accessibilityRoleDescription")
	selAccessibilityLabel       = objc.RegisterName("accessibilityLabel")
	selAccessibilityTitle       = objc.RegisterName("accessibilityTitle")
	selAccessibilityHelp        = objc.RegisterName("accessibilityHelp")
	selAccessibilityValue       = objc.RegisterName("accessibilityValue")
	selAccessibilityFrame       = objc.RegisterName("accessibilityFrame")
	selAccessibilityHitTest     = objc.RegisterName("accessibilityHitTest:")
	selIsAccessibilityEnabled   = objc.RegisterName("isAccessibilityEnabled")
	selIsAccessibilityFocused   = objc.RegisterName("isAccessibilityFocused")
	selIsAccessibilitySelected  = objc.RegisterName("isAccessibilitySelected")
	selIsAccessibilityExpanded  = objc.RegisterName("isAccessibilityExpanded")
	selAccessibilityMinValue    = objc.RegisterName("accessibilityMinValue")
	selAccessibilityMaxValue    = objc.RegisterName("accessibilityMaxValue")
	selAccessibilityPerformPres = objc.RegisterName("accessibilityPerformPress")
	selSetAccessibilityFocused  = objc.RegisterName("setAccessibilityFocused:")
	selAccessibilityWindow      = objc.RegisterName("accessibilityWindow")
	selAccessibilityTopLevel    = objc.RegisterName("accessibilityTopLevelUIElement")
	selAccessibilityFocusedUI   = objc.RegisterName("accessibilityFocusedUIElement")

	selViewWindow        = objc.RegisterName("window")
	selNumberWithDouble  = objc.RegisterName("numberWithDouble:")
	selNumberWithInteger = objc.RegisterName("numberWithInteger:")
	selDictionary        = objc.RegisterName("dictionary")
	selSetObjectForKey   = objc.RegisterName("setObject:forKey:")
)

// axRef ties one KiteAXElement object to the node it shows.
type axRef struct {
	window *Window
	id     a11y.NodeID
}

// axRefs maps each live KiteAXElement object to its node. Only the main
// thread touches it.
var axRefs = map[objc.ID]*axRef{}

// axState is the accessibility snapshot one window exposes: the tree, an
// index into its nodes and one retained element object per node.
type axState struct {
	tree    a11y.Tree
	index   map[a11y.NodeID]int
	objects map[a11y.NodeID]objc.ID
}

// axClass is the KiteAXElement class, registered on first use.
var (
	axClassOnce sync.Once
	axClass     objc.Class
	axClassErr  error
)

// axNotifier holds the AppKit C functions that post notifications, bound on
// first use. A failed load leaves them nil and notifications are dropped.
var (
	axNotifierOnce  sync.Once
	axPostSimple    func(element objc.ID, name objc.ID)
	axPostWithInfo  func(element objc.ID, name objc.ID, info objc.ID)
	msgNumberDouble func(objc.ID, objc.SEL, float64) objc.ID
)

// UpdateAccessibility replaces the tree the window exposes through
// NSAccessibility and announces a changed focus. It runs on the main thread.
func (w *Window) UpdateAccessibility(tree a11y.Tree) {
	if w.disposed.Load() || w.view.IsNil() {
		return
	}

	defer foundation.NewAutoreleasePool().Drain()

	previous := w.ax.tree.Focused

	if !w.ax.replace(w, tree) {
		return
	}

	if tree.Focused != previous {
		w.postFocusChanged()
	}
}

// AnnounceAccessibility has VoiceOver speak msg without moving focus. It runs
// on the main thread.
func (w *Window) AnnounceAccessibility(msg a11y.Announcement) {
	if w.disposed.Load() || w.view.IsNil() || msg.Text == "" {
		return
	}

	defer foundation.NewAutoreleasePool().Drain()

	loadAXNotifier()

	if axPostWithInfo == nil {
		return
	}

	priority := foundation.Send1(
		objc.ID(objc.GetClass("NSNumber")),
		selNumberWithInteger,
		uintptr(axAnnouncementPriority(msg)),
	)

	info := foundation.Send0(objc.ID(objc.GetClass("NSMutableDictionary")), selDictionary)
	setDictionaryValue(info, axKeyAnnouncement, foundation.NewString(msg.Text).ID())
	setDictionaryValue(info, axKeyPriority, priority)

	// VoiceOver listens for announcements on the window or NSApplication,
	// not on a custom NSView.
	target := foundation.Send0(w.view.ID(), selViewWindow)
	if target == 0 {
		target = w.view.ID()
	}

	axPostWithInfo(target, foundation.NewString(axNotificationAnnouncement).ID(), info)
}

// releaseAccessibility lets go of every element object the window holds.
func (w *Window) releaseAccessibility() {
	for _, object := range w.ax.objects {
		delete(axRefs, object)
		foundation.Release(object)
	}

	w.ax = axState{}
}

// postFocusChanged tells assistive technology the focused element changed.
func (w *Window) postFocusChanged() {
	loadAXNotifier()

	if axPostSimple == nil {
		return
	}

	target := w.view.ID()
	if object := w.ax.objects[w.ax.tree.Focused]; object != 0 {
		target = object
	}

	axPostSimple(target, foundation.NewString(axNotificationFocusChanged).ID())
}

// setDictionaryValue stores value under key in the NSMutableDictionary dict.
func setDictionaryValue(dict objc.ID, key string, value objc.ID) {
	foundation.Send2(
		dict,
		selSetObjectForKey,
		uintptr(value),
		uintptr(foundation.NewString(key).ID()),
	)
}

// loadAXNotifier binds the AppKit notification functions once.
func loadAXNotifier() {
	axNotifierOnce.Do(func() {
		foundation.RegisterMsgSend(&msgNumberDouble)

		handle, err := purego.Dlopen(appKitPath, purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			return
		}

		purego.RegisterLibFunc(&axPostSimple, handle, "NSAccessibilityPostNotification")
		purego.RegisterLibFunc(
			&axPostWithInfo,
			handle,
			"NSAccessibilityPostNotificationWithUserInfo",
		)
	})
}

// replace swaps in tree, creating objects for new nodes and releasing the
// objects of removed ones. It reports false when the element class is not
// available.
func (s *axState) replace(w *Window, tree a11y.Tree) bool {
	class, err := axElementClass()
	if err != nil {
		return false
	}

	if s.objects == nil {
		s.objects = map[a11y.NodeID]objc.ID{}
	}

	index := make(map[a11y.NodeID]int, len(tree.Nodes))

	for i := range tree.Nodes {
		id := tree.Nodes[i].ID
		index[id] = i

		if s.objects[id] == 0 {
			s.objects[id] = newAXElement(class, w, id)
		}
	}

	for id, object := range s.objects {
		if _, kept := index[id]; kept {
			continue
		}

		delete(axRefs, object)
		foundation.Release(object)
		delete(s.objects, id)
	}

	s.tree = tree
	s.index = index

	return true
}

// node returns the node with id in the current tree, or nil.
func (s *axState) node(id a11y.NodeID) *a11y.Node {
	i, ok := s.index[id]
	if !ok {
		return nil
	}

	return &s.tree.Nodes[i]
}

// newAXElement returns a retained KiteAXElement object for the node id.
func newAXElement(class objc.Class, w *Window, id a11y.NodeID) objc.ID {
	object := foundation.Send0(foundation.Send0(objc.ID(class), selAlloc), selInit)
	if object == 0 {
		return 0
	}

	axRefs[object] = &axRef{window: w, id: id}

	return object
}

// axElementClass registers the KiteAXElement class on first use.
func axElementClass() (objc.Class, error) {
	axClassOnce.Do(func() {
		axClass, axClassErr = objc.RegisterClass(
			"KiteAXElement",
			objc.GetClass("NSAccessibilityElement"),
			nil,
			nil,
			axElementMethods(),
		)
	})

	return axClass, axClassErr
}

// axRead runs read on the window and node behind self and returns its result,
// or the zero value for an object that is not (or no longer) a node.
func axRead[T any](self objc.ID, read func(*Window, *a11y.Node) T) T {
	var zero T

	ref := axRefs[self]
	if ref == nil {
		return zero
	}

	node := ref.window.ax.node(ref.id)
	if node == nil {
		return zero
	}

	return read(ref.window, node)
}

// axElementMethods lists the NSAccessibility methods KiteAXElement overrides.
func axElementMethods() []objc.MethodDef {
	return []objc.MethodDef{
		{Cmd: selIsAccessibilityElement, Fn: func(objc.ID, objc.SEL) bool { return true }},
		{Cmd: selAccessibilityParent, Fn: axParent},
		{Cmd: selAccessibilityChildren, Fn: axChildren},
		{Cmd: selAccessibilityRole, Fn: axRoleString},
		{Cmd: selAccessibilitySubrole, Fn: axSubroleString},
		{Cmd: selAccessibilityRoleDesc, Fn: axRoleDescription},
		{Cmd: selAccessibilityLabel, Fn: axLabel},
		{Cmd: selAccessibilityTitle, Fn: axLabel},
		{Cmd: selAccessibilityHelp, Fn: axHelpString},
		{Cmd: selAccessibilityValue, Fn: axValueObject},
		{Cmd: selAccessibilityFrame, Fn: axFrame},
		{Cmd: selIsAccessibilityEnabled, Fn: axEnabledFlag},
		{Cmd: selIsAccessibilityFocused, Fn: axFocusedFlag},
		{Cmd: selIsAccessibilitySelected, Fn: axSelectedFlag},
		{Cmd: selIsAccessibilityExpanded, Fn: axExpandedFlag},
		{Cmd: selAccessibilityMinValue, Fn: axMinValue},
		{Cmd: selAccessibilityMaxValue, Fn: axMaxValue},
		{Cmd: selAccessibilityPerformPres, Fn: axPerformPress},
		{Cmd: selSetAccessibilityFocused, Fn: axSetFocused},
		{Cmd: selAccessibilityWindow, Fn: axWindow},
		{Cmd: selAccessibilityTopLevel, Fn: axWindow},
	}
}

// axParent answers the parent element, or the window's view for the root.
func axParent(self objc.ID, _ objc.SEL) objc.ID {
	return axRead(self, func(w *Window, node *a11y.Node) objc.ID {
		if parent := w.ax.objects[node.ParentID]; parent != 0 && node.ParentID != 0 {
			return parent
		}

		return w.view.ID()
	})
}

// axChildren answers an autoreleased NSArray of the child elements.
func axChildren(self objc.ID, _ objc.SEL) objc.ID {
	return axRead(self, func(w *Window, node *a11y.Node) objc.ID {
		return w.axObjectArray(node.Children)
	})
}

// axObjectArray returns an autoreleased NSArray of the objects of ids.
func (w *Window) axObjectArray(ids []a11y.NodeID) objc.ID {
	array := foundation.Send0(objc.ID(objc.GetClass("NSMutableArray")), selMutableArray)

	for _, id := range ids {
		if object := w.ax.objects[id]; object != 0 {
			foundation.Send1(array, selAddObject, uintptr(object))
		}
	}

	return array
}

// axRoleString answers the NSAccessibilityRole.
func axRoleString(self objc.ID, _ objc.SEL) objc.ID {
	return axRead(self, func(_ *Window, node *a11y.Node) objc.ID {
		return axString(axRoleOf(node))
	})
}

// axSubroleString answers the NSAccessibilitySubrole, or nil.
func axSubroleString(self objc.ID, _ objc.SEL) objc.ID {
	return axRead(self, func(_ *Window, node *a11y.Node) objc.ID {
		return axString(axSubroleOf(node))
	})
}

// axRoleDescription answers the author's role description, or nil.
func axRoleDescription(self objc.ID, _ objc.SEL) objc.ID {
	return axRead(self, func(_ *Window, node *a11y.Node) objc.ID {
		return axString(node.RoleDescription)
	})
}

// axLabel answers the accessible name, or nil.
func axLabel(self objc.ID, _ objc.SEL) objc.ID {
	return axRead(self, func(_ *Window, node *a11y.Node) objc.ID {
		return axString(node.Name)
	})
}

// axHelpString answers the accessible description, or nil.
func axHelpString(self objc.ID, _ objc.SEL) objc.ID {
	return axRead(self, func(_ *Window, node *a11y.Node) objc.ID {
		return axString(axHelp(node))
	})
}

// axValueObject answers the value as an NSNumber or NSString, or nil.
func axValueObject(self objc.ID, _ objc.SEL) objc.ID {
	return axRead(self, func(_ *Window, node *a11y.Node) objc.ID {
		value := axValueOf(node)

		switch value.Kind {
		case axValueNumber:
			return axNumber(value.Number)
		case axValueText:
			return axString(value.Text)
		default:
			return 0
		}
	})
}

// axFrame answers the node's rectangle in screen coordinates.
func axFrame(self objc.ID, _ objc.SEL) foundation.Rect {
	return axRead(self, func(w *Window, node *a11y.Node) foundation.Rect {
		return w.axScreenFrame(node)
	})
}

// axScreenFrame converts the node's top-left viewport bounds to the
// bottom-left screen coordinates AppKit expects.
func (w *Window) axScreenFrame(node *a11y.Node) foundation.Rect {
	var viewHeight float64
	if !w.view.IsNil() {
		viewHeight = w.view.Bounds().Size.Height
	}

	x, y, width, height := axViewFrame(node.Bounds, viewHeight)
	rect := foundation.Rect{
		Origin: foundation.Point{X: x, Y: y},
		Size:   foundation.Size{Width: width, Height: height},
	}

	if w.view.IsNil() {
		return rect
	}

	rect = w.view.ConvertRectToWindow(rect)
	if w.native.IsNil() {
		return rect
	}

	return w.native.ConvertRectToScreen(rect)
}

// axEnabledFlag answers whether the node accepts interaction.
func axEnabledFlag(self objc.ID, _ objc.SEL) bool {
	return axRead(self, func(_ *Window, node *a11y.Node) bool { return axEnabled(node) })
}

// axFocusedFlag answers whether the node holds keyboard focus.
func axFocusedFlag(self objc.ID, _ objc.SEL) bool {
	return axRead(self, func(w *Window, node *a11y.Node) bool {
		return axFocused(node) || w.ax.tree.Focused == node.ID
	})
}

// axSelectedFlag answers whether the node is selected.
func axSelectedFlag(self objc.ID, _ objc.SEL) bool {
	return axRead(self, func(_ *Window, node *a11y.Node) bool { return axSelected(node) })
}

// axExpandedFlag answers whether the node is expanded.
func axExpandedFlag(self objc.ID, _ objc.SEL) bool {
	return axRead(self, func(_ *Window, node *a11y.Node) bool { return axExpanded(node) })
}

// axMinValue answers the range minimum as an NSNumber, or nil.
func axMinValue(self objc.ID, _ objc.SEL) objc.ID {
	return axRead(self, func(_ *Window, node *a11y.Node) objc.ID {
		if !node.HasValueMin {
			return 0
		}

		return axNumber(node.ValueMin)
	})
}

// axMaxValue answers the range maximum as an NSNumber, or nil.
func axMaxValue(self objc.ID, _ objc.SEL) objc.ID {
	return axRead(self, func(_ *Window, node *a11y.Node) objc.ID {
		if !node.HasValueMax {
			return 0
		}

		return axNumber(node.ValueMax)
	})
}

// axPerformPress asks the engine to activate the node.
func axPerformPress(self objc.ID, _ objc.SEL) bool {
	return axRead(self, func(w *Window, node *a11y.Node) bool {
		return w.axRequest(node, a11y.ActionKindPress)
	})
}

// axSetFocused asks the engine to move focus to the node.
func axSetFocused(self objc.ID, _ objc.SEL, focused bool) {
	if !focused {
		return
	}

	axRead(self, func(w *Window, node *a11y.Node) bool {
		return w.axRequest(node, a11y.ActionKindFocus)
	})
}

// axWindow answers the native window the element belongs to.
func axWindow(self objc.ID, _ objc.SEL) objc.ID {
	return axRead(self, func(w *Window, _ *a11y.Node) objc.ID {
		return foundation.Send0(w.view.ID(), selViewWindow)
	})
}

// axRequest posts action for node to the window inbox and reports whether the
// node can take it.
func (w *Window) axRequest(node *a11y.Node, action a11y.ActionKind) bool {
	if !axEnabled(node) {
		return false
	}

	w.emit(&backend.RawAccessibilityActionEvent{
		Request: a11y.ActionRequest{NodeID: node.ID, Action: action},
	})

	return true
}

// axString returns an autoreleased NSString, or nil for the empty string.
func axString(text string) objc.ID {
	if text == "" {
		return 0
	}

	return foundation.NewString(text).ID()
}

// axNumber returns an autoreleased NSNumber holding number.
func axNumber(number float64) objc.ID {
	loadAXNotifier()

	return msgNumberDouble(objc.ID(objc.GetClass("NSNumber")), selNumberWithDouble, number)
}

// axViewMethods lists the NSAccessibility methods the window view overrides
// so AppKit exposes, traverses and hit-tests the projected tree below it.
func axViewMethods() []objc.MethodDef {
	return []objc.MethodDef{
		{
			Cmd: selIsAccessibilityElement,
			Fn:  func(objc.ID, objc.SEL) bool { return false },
		},
		{
			Cmd: selAccessibilityRole,
			Fn:  func(objc.ID, objc.SEL) objc.ID { return axString(axRoleGroup) },
		},
		{
			Cmd: selAccessibilityChildren,
			Fn: func(self objc.ID, _ objc.SEL) objc.ID {
				w := windows[self]
				if w == nil {
					return 0
				}

				return w.axObjectArray([]a11y.NodeID{w.ax.tree.Root})
			},
		},
		{
			Cmd: selAccessibilityFocusedUI,
			Fn: func(self objc.ID, _ objc.SEL) objc.ID {
				w := windows[self]
				if w == nil {
					return 0
				}

				return w.ax.objects[w.ax.tree.Focused]
			},
		},
		{
			Cmd: selAccessibilityHitTest,
			Fn: func(self objc.ID, _ objc.SEL, point foundation.Point) objc.ID {
				w := windows[self]
				if w == nil {
					return self
				}

				if hit := w.axHitTest(point); hit != 0 {
					return hit
				}

				return self
			},
		},
	}
}

// axHitTest returns the deepest KiteAXElement whose screen frame contains
// point, or 0 if none matches.
func (w *Window) axHitTest(point foundation.Point) objc.ID {
	for i := len(w.ax.tree.Nodes) - 1; i >= 0; i-- {
		node := &w.ax.tree.Nodes[i]
		frame := w.axScreenFrame(node)
		if point.X >= frame.Origin.X &&
			point.X < frame.Origin.X+frame.Size.Width &&
			point.Y >= frame.Origin.Y &&
			point.Y < frame.Origin.Y+frame.Size.Height {
			if obj := w.ax.objects[node.ID]; obj != 0 {
				return obj
			}
		}
	}

	return 0
}
