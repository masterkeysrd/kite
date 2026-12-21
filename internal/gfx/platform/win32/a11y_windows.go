package win32

import (
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/masterkeysrd/kite/core/a11y"
	"github.com/masterkeysrd/kite/gfx/backend"
)

const (
	// wmGetObject asks a window for its accessibility provider.
	wmGetObject = 0x003D

	// uiaRootObjectID is the lParam of WM_GETOBJECT for UI Automation
	// (UiaRootObjectId == -25).
	uiaRootObjectID int32 = -25

	// uiaServerSideProvider is ProviderOptions_ServerSideProvider.
	uiaServerSideProvider int32 = 1

	// uiaAppendRuntimeID prefixes a runtime id so UI Automation adds the
	// window's own id in front of the node's.
	uiaAppendRuntimeID int32 = 3

	// uiaFocusChangedEventID is UIA_AutomationFocusChangedEventId.
	uiaFocusChangedEventID uintptr = 20005

	// uiaNotificationOther is NotificationKind_Other.
	uiaNotificationOther uintptr = 4

	// uiaProcessingImportantMostRecent and uiaProcessingMostRecent are the
	// NotificationProcessing values for urgent and polite announcements.
	uiaProcessingImportantMostRecent uintptr = 1
	uiaProcessingMostRecent          uintptr = 3

	// uiaAnnouncementActivityID tags announcements for assistive technology.
	uiaAnnouncementActivityID = "kite.announcement"

	// uiaFrameworkName is the UIA_FrameworkIdPropertyId value.
	uiaFrameworkName = "Kite"

	// vtInt32 is the SAFEARRAY element type VT_I4.
	vtInt32 = 3
)

// HRESULTs the providers return.
const (
	eElementNotAvailable uintptr = 0x80040201
	eInvalidArg          uintptr = 0x80070057
)

// UI Automation property identifiers.
const (
	uiaPropControlType          int32 = 30003
	uiaPropLocalizedControlType int32 = 30004
	uiaPropName                 int32 = 30005
	uiaPropHasKeyboardFocus     int32 = 30008
	uiaPropIsKeyboardFocusable  int32 = 30009
	uiaPropIsEnabled            int32 = 30010
	uiaPropAutomationID         int32 = 30011
	uiaPropHelpText             int32 = 30013
	uiaPropIsControlElement     int32 = 30016
	uiaPropIsContentElement     int32 = 30017
	uiaPropFrameworkID          int32 = 30024
	uiaPropLiveSetting          int32 = 30135
)

// UI Automation control pattern identifiers.
const (
	uiaPatternIDInvoke int32 = 10000
	uiaPatternIDValue  int32 = 10002
	uiaPatternIDToggle int32 = 10015
)

// NavigateDirection values.
const (
	uiaNavParent int32 = iota
	uiaNavNextSibling
	uiaNavPreviousSibling
	uiaNavFirstChild
	uiaNavLastChild
)

// VARIANT type tags and boolean values.
const (
	vtEmpty      uint16  = 0
	vtI4         uint16  = 3
	vtBSTR       uint16  = 8
	vtBool       uint16  = 11
	variantTrue  uintptr = 0xFFFF
	variantFalse uintptr = 0
)

var (
	uiaCore = windows.NewLazySystemDLL("uiautomationcore.dll")
	oleAut  = windows.NewLazySystemDLL("oleaut32.dll")

	procUiaReturnRawElementProvider = uiaCore.NewProc("UiaReturnRawElementProvider")
	procUiaHostProviderFromHwnd     = uiaCore.NewProc("UiaHostProviderFromHwnd")
	procUiaRaiseAutomationEvent     = uiaCore.NewProc("UiaRaiseAutomationEvent")
	procUiaRaiseNotificationEvent   = uiaCore.NewProc("UiaRaiseNotificationEvent")
	procUiaDisconnectProvider       = uiaCore.NewProc("UiaDisconnectProvider")

	procSysAllocString       = oleAut.NewProc("SysAllocString")
	procSysFreeString        = oleAut.NewProc("SysFreeString")
	procSafeArrayCreateVec   = oleAut.NewProc("SafeArrayCreateVector")
	procSafeArrayAccessData  = oleAut.NewProc("SafeArrayAccessData")
	procSafeArrayUnaccessDat = oleAut.NewProc("SafeArrayUnaccessData")

	guidIRawElementProviderSimple = windows.GUID{
		Data1: 0xD6DD68D1,
		Data2: 0x86FD,
		Data3: 0x4332,
		Data4: [8]byte{0x86, 0x66, 0x9A, 0xBE, 0xDE, 0xA2, 0xD2, 0x4C},
	}
	guidIRawElementProviderFragment = windows.GUID{
		Data1: 0xF7063DA8,
		Data2: 0x8359,
		Data3: 0x439C,
		Data4: [8]byte{0x92, 0x97, 0xBB, 0xC5, 0x29, 0x9A, 0x7D, 0x87},
	}
	guidIRawElementProviderFragmentRoot = windows.GUID{
		Data1: 0x620CE2A5,
		Data2: 0xAB8F,
		Data3: 0x40A9,
		Data4: [8]byte{0x86, 0xCB, 0xDE, 0x3C, 0x75, 0x59, 0x9B, 0x58},
	}
	guidIInvokeProvider = windows.GUID{
		Data1: 0x54FCB24B,
		Data2: 0xE18E,
		Data3: 0x47A2,
		Data4: [8]byte{0xB4, 0xD3, 0xEC, 0xCB, 0xE7, 0x57, 0xF4, 0xC5},
	}
	guidIToggleProvider = windows.GUID{
		Data1: 0x56D00BD0,
		Data2: 0xC4F4,
		Data3: 0x433C,
		Data4: [8]byte{0xA8, 0x36, 0x1A, 0x52, 0xA5, 0x7E, 0x08, 0x92},
	}
	guidIValueProvider = windows.GUID{
		Data1: 0xC7935180,
		Data2: 0x6FB3,
		Data3: 0x4201,
		Data4: [8]byte{0xB1, 0x74, 0x7D, 0xF7, 0x3A, 0xDB, 0xF6, 0x4A},
	}

	uiaVtablesOnce sync.Once
	uiaVtables     [faceKindCount][]uintptr
)

// uiaFaceKind names one COM interface a node exposes.
type uiaFaceKind uint8

// The interfaces of a node; each has its own object address and vtable.
const (
	faceSimple uiaFaceKind = iota
	faceFragment
	faceRoot
	faceInvoke
	faceToggle
	faceValue
	faceKindCount
)

// uiaVariant is the 24-byte x64 VARIANT.
type uiaVariant struct {
	vt    uint16
	_     [3]uint16
	value uintptr
	_     uintptr
}

// uiaFace is one COM interface pointer of a node; the vtable pointer comes
// first, as COM requires.
type uiaFace struct {
	vtbl    *uintptr
	element *uiaElement
	kind    uiaFaceKind
}

// uiaElement is the COM object behind one accessibility node. It outlives
// its place in the tree until native clients release it.
type uiaElement struct {
	bridge *uiaBridge
	id     a11y.NodeID
	refs   atomic.Int32
	faces  [faceKindCount]uiaFace

	// node and stale are guarded by bridge.mu.
	node  a11y.Node
	stale bool
}

// uiaView is a consistent copy of an element's state.
type uiaView struct {
	node    a11y.Node
	focused bool
	root    bool
}

// uiaBridge serves one window's accessibility tree to UI Automation.
type uiaBridge struct {
	window    *Window
	connected atomic.Bool

	mu       sync.RWMutex
	tree     a11y.Tree
	elements map[a11y.NodeID]*uiaElement
	root     *uiaElement
	closed   bool
}

// UpdateAccessibility publishes the tree to UI Automation and raises a
// focus-changed event when focus moved.
func (w *Window) UpdateAccessibility(tree a11y.Tree) {
	if !w.usable() {
		return
	}

	w.accessibility().update(tree)
}

// AnnounceAccessibility raises a UI Automation notification. It does nothing
// before Windows 10 or while no client listens.
func (w *Window) AnnounceAccessibility(msg a11y.Announcement) {
	if !w.usable() {
		return
	}

	w.accessibility().announce(msg)
}

// accessibility returns the window's bridge, creating it on first use.
func (w *Window) accessibility() *uiaBridge {
	if existing := w.uia.Load(); existing != nil {
		return existing
	}

	created := &uiaBridge{
		window:   w,
		elements: map[a11y.NodeID]*uiaElement{},
	}
	if w.uia.CompareAndSwap(nil, created) {
		return created
	}

	return w.uia.Load()
}

// handleGetObject answers WM_GETOBJECT with the root provider. It reports
// false when the message should reach the default window procedure.
func (w *Window) handleGetObject(hwnd, wParam, lParam uintptr) (uintptr, bool) {
	bridge := w.uia.Load()
	if bridge == nil || procUiaReturnRawElementProvider.Find() != nil {
		return 0, false
	}

	root := bridge.rootElement()
	if root == nil {
		return 0, false
	}

	bridge.connected.Store(true)

	result, _, _ := procUiaReturnRawElementProvider.Call(
		hwnd, wParam, lParam, root.address(faceSimple),
	)

	return result, true
}

// disconnectAccessibility detaches UI Automation clients and frees the
// providers. It is safe to call more than once.
func (w *Window) disconnectAccessibility() {
	if bridge := w.uia.Load(); bridge != nil {
		bridge.close()
	}
}

// rootElement returns the element of the tree root, or nil.
func (b *uiaBridge) rootElement() *uiaElement {
	b.mu.RLock()
	defer b.mu.RUnlock()

	if b.closed {
		return nil
	}

	return b.root
}

// update replaces the tree and raises the focus event when focus moved.
func (b *uiaBridge) update(tree a11y.Tree) {
	tree = tree.Clone()

	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()

		return
	}

	moved := tree.Focused != b.tree.Focused
	b.tree = tree
	b.syncElements()
	focused := b.elements[tree.Focused]
	b.mu.Unlock()

	if moved && focused != nil && b.connected.Load() {
		raiseAutomationEvent(focused.address(faceSimple), uiaFocusChangedEventID)
	}
}

// syncElements reuses the element of every surviving node, creates the new
// ones and retires the rest. The caller holds the write lock.
func (b *uiaBridge) syncElements() {
	next := make(map[a11y.NodeID]*uiaElement, len(b.tree.Nodes))

	for _, node := range b.tree.Nodes {
		element := b.elements[node.ID]
		if element == nil {
			element = newUIAElement(b, node.ID)
		}

		element.node = node
		next[node.ID] = element
	}

	for id, element := range b.elements {
		if _, kept := next[id]; !kept {
			element.stale = true
			element.release()
		}
	}

	b.elements = next
	b.root = next[b.tree.Root]
}

// announce raises a notification event from the root provider.
func (b *uiaBridge) announce(msg a11y.Announcement) {
	root := b.rootElement()
	if root == nil || !b.connected.Load() || msg.Text == "" {
		return
	}

	if procUiaRaiseNotificationEvent.Find() != nil {
		return
	}

	display := allocBSTR(msg.Text)
	activity := allocBSTR(uiaAnnouncementActivityID)

	defer freeBSTR(display)
	defer freeBSTR(activity)

	processing := uiaProcessingMostRecent
	if msg.HighPriority {
		processing = uiaProcessingImportantMostRecent
	}

	_, _, _ = procUiaRaiseNotificationEvent.Call(
		root.address(faceSimple), uiaNotificationOther, processing, display, activity,
	)
}

// close disconnects clients and retires every element.
func (b *uiaBridge) close() {
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()

		return
	}

	b.closed = true
	root := b.root
	elements := b.elements
	b.elements = nil
	b.root = nil

	for _, element := range elements {
		element.stale = true
	}
	b.mu.Unlock()

	if root != nil && procUiaDisconnectProvider.Find() == nil {
		_, _, _ = procUiaDisconnectProvider.Call(root.address(faceSimple))
	}

	if b.connected.Load() && procUiaReturnRawElementProvider.Find() == nil {
		_, _, _ = procUiaReturnRawElementProvider.Call(b.window.hwnd, 0, 0, 0)
	}

	for _, element := range elements {
		element.release()
	}
}

// post asks the engine to act on a node.
func (b *uiaBridge) post(id a11y.NodeID, action a11y.ActionKind, value string) {
	b.window.emit(&backend.RawAccessibilityActionEvent{
		Request: a11y.ActionRequest{NodeID: id, Action: action, Value: value},
	})
}

// neighbor returns the element in direction of from, or nil.
func (b *uiaBridge) neighbor(from *uiaElement, direction int32) *uiaElement {
	b.mu.RLock()
	defer b.mu.RUnlock()

	if from.stale || b.closed {
		return nil
	}

	switch direction {
	case uiaNavParent:
		return b.live(from.node.ParentID)
	case uiaNavFirstChild:
		return b.childOf(from.node.Children, false)
	case uiaNavLastChild:
		return b.childOf(from.node.Children, true)
	case uiaNavNextSibling:
		return b.sibling(from, 1)
	case uiaNavPreviousSibling:
		return b.sibling(from, -1)
	}

	return nil
}

// live returns the current element for id, or nil.
func (b *uiaBridge) live(id a11y.NodeID) *uiaElement {
	if id == 0 {
		return nil
	}

	return b.elements[id]
}

// childOf returns the first, or last, listed child that exists.
func (b *uiaBridge) childOf(children []a11y.NodeID, last bool) *uiaElement {
	ids := children
	if last {
		ids = slices.Clone(children)
		slices.Reverse(ids)
	}

	for _, id := range ids {
		if element := b.live(id); element != nil {
			return element
		}
	}

	return nil
}

// sibling returns the nearest existing sibling before (-1) or after (1) from.
func (b *uiaBridge) sibling(from *uiaElement, step int) *uiaElement {
	parent := b.live(from.node.ParentID)
	if parent == nil {
		return nil
	}

	siblings := parent.node.Children
	index := slices.Index(siblings, from.id)

	for next := index + step; index >= 0 && next >= 0 && next < len(siblings); next += step {
		if element := b.live(siblings[next]); element != nil {
			return element
		}
	}

	return nil
}

// focusedElement returns the element holding focus, or nil.
func (b *uiaBridge) focusedElement() *uiaElement {
	b.mu.RLock()
	defer b.mu.RUnlock()

	if b.closed {
		return nil
	}

	return b.live(b.tree.Focused)
}

// clientOrigin returns the screen position of the client area in pixels.
func (b *uiaBridge) clientOrigin() (int32, int32) {
	var origin point

	_, _, _ = procClientToScreen.Call(b.window.hwnd, uintptr(unsafe.Pointer(&origin)))

	return origin.x, origin.y
}

// newUIAElement creates the element and registers its interface pointers so
// callbacks can find them from the raw address.
func newUIAElement(bridge *uiaBridge, id a11y.NodeID) *uiaElement {
	uiaVtablesOnce.Do(buildUIAVtables)

	element := &uiaElement{bridge: bridge, id: id}
	element.refs.Store(1)

	for kind := range faceKindCount {
		element.faces[kind] = uiaFace{
			vtbl:    &uiaVtables[kind][0],
			element: element,
			kind:    kind,
		}

		comRegistry.add(element.address(kind), &element.faces[kind])
	}

	return element
}

// address returns the interface pointer of one face.
func (e *uiaElement) address(kind uiaFaceKind) uintptr {
	return uintptr(unsafe.Pointer(&e.faces[kind]))
}

func (e *uiaElement) addRef() int32 { return e.refs.Add(1) }

// release drops one reference and unregisters the faces after the last.
func (e *uiaElement) release() int32 {
	left := e.refs.Add(-1)
	if left != 0 {
		return left
	}

	for kind := range faceKindCount {
		comRegistry.remove(e.address(kind))
	}

	return 0
}

// view copies the element's state, or reports false once it is gone.
func (e *uiaElement) view() (uiaView, bool) {
	b := e.bridge

	b.mu.RLock()
	defer b.mu.RUnlock()

	if e.stale || b.closed {
		return uiaView{}, false
	}

	return uiaView{
		node:    e.node,
		focused: b.tree.Focused == e.id,
		root:    b.root == e,
	}, true
}

// supports reports whether the node exposes the interface.
func (v uiaView) supports(kind uiaFaceKind) bool {
	patterns := patternsOf(v.node)

	switch kind {
	case faceRoot:
		return v.root
	case faceInvoke:
		return patterns.has(uiaPatternInvoke)
	case faceToggle:
		return patterns.has(uiaPatternToggle)
	case faceValue:
		return patterns.has(uiaPatternValue)
	default:
		return true
	}
}

// buildUIAVtables creates the callbacks once; a process may only create a
// limited number of them.
func buildUIAVtables() {
	cb := syscall.NewCallback

	unknown := []uintptr{cb(uiaQueryInterface), cb(uiaAddRef), cb(uiaRelease)}
	with := func(methods ...uintptr) []uintptr {
		return append(slices.Clone(unknown), methods...)
	}

	uiaVtables[faceSimple] = with(
		cb(simpleProviderOptions), cb(simplePatternProvider),
		cb(simplePropertyValue), cb(simpleHostProvider),
	)
	uiaVtables[faceFragment] = with(
		cb(fragmentNavigate), cb(fragmentRuntimeID), cb(fragmentBoundingRect),
		cb(fragmentEmbeddedRoots), cb(fragmentSetFocus), cb(fragmentRoot),
	)
	uiaVtables[faceRoot] = with(cb(rootFromPoint), cb(rootFocus))
	uiaVtables[faceInvoke] = with(cb(invokeInvoke))
	uiaVtables[faceToggle] = with(cb(toggleToggle), cb(toggleState))
	uiaVtables[faceValue] = with(cb(valueSet), cb(valueGet), cb(valueIsReadOnly))
}

// faceOf resolves a raw interface pointer handed to a callback.
func faceOf(this uintptr) *uiaFace {
	face, _ := comRegistry.get(this).(*uiaFace)

	return face
}

// faceForIID maps an interface id to the face that implements it.
func faceForIID(id windows.GUID) (uiaFaceKind, bool) {
	switch id {
	case guidIUnknown, guidIRawElementProviderSimple:
		return faceSimple, true
	case guidIRawElementProviderFragment:
		return faceFragment, true
	case guidIRawElementProviderFragmentRoot:
		return faceRoot, true
	case guidIInvokeProvider:
		return faceInvoke, true
	case guidIToggleProvider:
		return faceToggle, true
	case guidIValueProvider:
		return faceValue, true
	}

	return 0, false
}

func uiaQueryInterface(this, riid, out uintptr) uintptr {
	face := faceOf(this)
	if face == nil || out == 0 || riid == 0 {
		return eInvalidArg
	}

	*nativeAt[uintptr](out) = 0

	kind, known := faceForIID(*nativeAt[windows.GUID](riid))
	view, alive := face.element.view()

	if !known || !alive || !view.supports(kind) {
		return eNoInterface
	}

	face.element.addRef()
	*nativeAt[uintptr](out) = face.element.address(kind)

	return sOK
}

func uiaAddRef(this uintptr) uintptr {
	face := faceOf(this)
	if face == nil {
		return 0
	}

	return uintptr(face.element.addRef())
}

func uiaRelease(this uintptr) uintptr {
	face := faceOf(this)
	if face == nil {
		return 0
	}

	return uintptr(face.element.release())
}

func simpleProviderOptions(this, out uintptr) uintptr {
	if faceOf(this) == nil || out == 0 {
		return eInvalidArg
	}

	*nativeAt[int32](out) = uiaServerSideProvider

	return sOK
}

func simplePatternProvider(this, patternID, out uintptr) uintptr {
	face := faceOf(this)
	if face == nil || out == 0 {
		return eInvalidArg
	}

	*nativeAt[uintptr](out) = 0

	view, alive := face.element.view()
	if !alive {
		return eElementNotAvailable
	}

	kind, wanted := patternFace(int32(patternID))
	if wanted && view.supports(kind) {
		face.element.addRef()
		*nativeAt[uintptr](out) = face.element.address(kind)
	}

	return sOK
}

// patternFace maps a pattern identifier to the face implementing it.
func patternFace(patternID int32) (uiaFaceKind, bool) {
	switch patternID {
	case uiaPatternIDInvoke:
		return faceInvoke, true
	case uiaPatternIDToggle:
		return faceToggle, true
	case uiaPatternIDValue:
		return faceValue, true
	}

	return 0, false
}

func simplePropertyValue(this, propertyID, out uintptr) uintptr {
	face := faceOf(this)
	if face == nil || out == 0 {
		return eInvalidArg
	}

	view, alive := face.element.view()
	if !alive {
		return eElementNotAvailable
	}

	*nativeAt[uiaVariant](out) = propertyVariant(face.element.id, view, int32(propertyID))

	return sOK
}

// propertyVariant reports one UI Automation property; unknown ones are empty.
func propertyVariant(id a11y.NodeID, view uiaView, property int32) uiaVariant {
	node := view.node

	switch property {
	case uiaPropControlType:
		return variantInt(int32(controlTypeOf(node.Role)))
	case uiaPropLocalizedControlType:
		return variantText(node.RoleDescription)
	case uiaPropName:
		return variantText(node.Name)
	case uiaPropHelpText:
		return variantText(node.Description)
	case uiaPropAutomationID:
		return variantText(automationIDOf(id))
	case uiaPropFrameworkID:
		return variantText(uiaFrameworkName)
	case uiaPropLiveSetting:
		return variantInt(int32(liveSettingOf(node.Live)))
	case uiaPropIsEnabled:
		return variantBool(!node.States.Has(a11y.StateDisabled))
	case uiaPropHasKeyboardFocus:
		return variantBool(view.focused)
	case uiaPropIsKeyboardFocusable:
		return variantBool(node.States.Has(a11y.StateFocusable))
	case uiaPropIsControlElement, uiaPropIsContentElement:
		return variantBool(true)
	}

	return uiaVariant{vt: vtEmpty}
}

func variantInt(value int32) uiaVariant {
	return uiaVariant{vt: vtI4, value: uintptr(uint32(value))}
}

func variantBool(value bool) uiaVariant {
	if value {
		return uiaVariant{vt: vtBool, value: variantTrue}
	}

	return uiaVariant{vt: vtBool, value: variantFalse}
}

// variantText returns a BSTR variant, or an empty variant for no text.
func variantText(text string) uiaVariant {
	if text == "" {
		return uiaVariant{vt: vtEmpty}
	}

	return uiaVariant{vt: vtBSTR, value: allocBSTR(text)}
}

// allocBSTR copies text into a new BSTR; the caller or UI Automation frees it.
func allocBSTR(text string) uintptr {
	chars, err := windows.UTF16PtrFromString(text)
	if err != nil {
		return 0
	}

	bstr, _, _ := procSysAllocString.Call(uintptr(unsafe.Pointer(chars)))
	runtime.KeepAlive(chars)

	return bstr
}

func freeBSTR(bstr uintptr) {
	if bstr != 0 {
		_, _, _ = procSysFreeString.Call(bstr)
	}
}

func simpleHostProvider(this, out uintptr) uintptr {
	face := faceOf(this)
	if face == nil || out == 0 {
		return eInvalidArg
	}

	*nativeAt[uintptr](out) = 0

	view, alive := face.element.view()
	if !alive {
		return eElementNotAvailable
	}

	if !view.root || procUiaHostProviderFromHwnd.Find() != nil {
		return sOK
	}

	hr, _, _ := procUiaHostProviderFromHwnd.Call(face.element.bridge.window.hwnd, out)
	if hr != sOK {
		*nativeAt[uintptr](out) = 0
	}

	return sOK
}

func fragmentNavigate(this, direction, out uintptr) uintptr {
	face := faceOf(this)
	if face == nil || out == 0 {
		return eInvalidArg
	}

	*nativeAt[uintptr](out) = 0

	target := face.element.bridge.neighbor(face.element, int32(direction))
	if target != nil {
		target.addRef()
		*nativeAt[uintptr](out) = target.address(faceFragment)
	}

	return sOK
}

func fragmentRuntimeID(this, out uintptr) uintptr {
	face := faceOf(this)
	if face == nil || out == 0 {
		return eInvalidArg
	}

	*nativeAt[uintptr](out) = newInt32Array(uiaAppendRuntimeID, int32(face.element.id))

	return sOK
}

// newInt32Array builds a SAFEARRAY of 32-bit integers.
func newInt32Array(values ...int32) uintptr {
	array, _, _ := procSafeArrayCreateVec.Call(vtInt32, 0, uintptr(len(values)))
	if array == 0 {
		return 0
	}

	var data uintptr

	hr, _, _ := procSafeArrayAccessData.Call(array, uintptr(unsafe.Pointer(&data)))
	if hr != sOK {
		return array
	}

	copy(unsafe.Slice(nativeAt[int32](data), len(values)), values)
	_, _, _ = procSafeArrayUnaccessDat.Call(array)

	return array
}

func fragmentBoundingRect(this, out uintptr) uintptr {
	face := faceOf(this)
	if face == nil || out == 0 {
		return eInvalidArg
	}

	view, alive := face.element.view()
	if !alive {
		return eElementNotAvailable
	}

	bridge := face.element.bridge
	originX, originY := bridge.clientOrigin()
	scale := bridge.window.currentScale()

	*nativeAt[uiaRect](out) = screenRectOf(view.node.Bounds, scale, originX, originY)

	return sOK
}

func fragmentEmbeddedRoots(this, out uintptr) uintptr {
	if faceOf(this) == nil || out == 0 {
		return eInvalidArg
	}

	*nativeAt[uintptr](out) = 0

	return sOK
}

func fragmentSetFocus(this uintptr) uintptr {
	return postFromFace(this, a11y.ActionKindFocus, "")
}

func fragmentRoot(this, out uintptr) uintptr {
	face := faceOf(this)
	if face == nil || out == 0 {
		return eInvalidArg
	}

	*nativeAt[uintptr](out) = 0

	root := face.element.bridge.rootElement()
	if root != nil {
		root.addRef()
		*nativeAt[uintptr](out) = root.address(faceRoot)
	}

	return sOK
}

// rootFromPoint reports no child. Windows passes the point as two doubles in
// floating-point registers, which Go callbacks cannot read, so UI Automation
// finds the element by walking Navigate instead. The out pointer is the
// fourth argument on amd64 and the second on arm64.
func rootFromPoint(this, second, _, fourth uintptr) uintptr {
	out := fourth
	if runtime.GOARCH == "arm64" {
		out = second
	}

	if faceOf(this) == nil || out == 0 {
		return eInvalidArg
	}

	*nativeAt[uintptr](out) = 0

	return sOK
}

func rootFocus(this, out uintptr) uintptr {
	face := faceOf(this)
	if face == nil || out == 0 {
		return eInvalidArg
	}

	*nativeAt[uintptr](out) = 0

	focused := face.element.bridge.focusedElement()
	if focused != nil {
		focused.addRef()
		*nativeAt[uintptr](out) = focused.address(faceFragment)
	}

	return sOK
}

func invokeInvoke(this uintptr) uintptr {
	return postFromFace(this, a11y.ActionKindPress, "")
}

func toggleToggle(this uintptr) uintptr {
	return postFromFace(this, a11y.ActionKindPress, "")
}

func valueSet(this, text uintptr) uintptr {
	if text == 0 {
		return eInvalidArg
	}

	value := windows.UTF16PtrToString(nativeAt[uint16](text))

	return postFromFace(this, a11y.ActionKindSetValue, value)
}

// postFromFace posts an action for the node behind a callback's object.
func postFromFace(this uintptr, action a11y.ActionKind, value string) uintptr {
	face := faceOf(this)
	if face == nil {
		return eInvalidArg
	}

	if _, alive := face.element.view(); !alive {
		return eElementNotAvailable
	}

	face.element.bridge.post(face.element.id, action, value)

	return sOK
}

func toggleState(this, out uintptr) uintptr {
	face := faceOf(this)
	if face == nil || out == 0 {
		return eInvalidArg
	}

	view, alive := face.element.view()
	if !alive {
		return eElementNotAvailable
	}

	*nativeAt[int32](out) = int32(toggleStateOf(view.node.States))

	return sOK
}

func valueGet(this, out uintptr) uintptr {
	face := faceOf(this)
	if face == nil || out == 0 {
		return eInvalidArg
	}

	view, alive := face.element.view()
	if !alive {
		return eElementNotAvailable
	}

	*nativeAt[uintptr](out) = allocBSTR(view.node.Value)

	return sOK
}

func valueIsReadOnly(this, out uintptr) uintptr {
	face := faceOf(this)
	if face == nil || out == 0 {
		return eInvalidArg
	}

	view, alive := face.element.view()
	if !alive {
		return eElementNotAvailable
	}

	readOnly := view.node.States.Has(a11y.StateReadOnly) ||
		!view.node.Actions.Has(a11y.ActionSetValue)

	*nativeAt[int32](out) = 0
	if readOnly {
		*nativeAt[int32](out) = 1
	}

	return sOK
}

// raiseAutomationEvent raises an event from provider when UI Automation is
// available.
func raiseAutomationEvent(provider, event uintptr) {
	if procUiaRaiseAutomationEvent.Find() != nil {
		return
	}

	_, _, _ = procUiaRaiseAutomationEvent.Call(provider, event)
}
