package osdrive

import (
	"fmt"
	"image"
	"syscall"
	"unsafe"

	win "golang.org/x/sys/windows"
)

// COM vtable slots, verified against UIAutomationClient.h. Every interface
// starts with IUnknown: QueryInterface, AddRef, Release.
const (
	slotRelease = 2

	slotControlViewWalker = 14 // IUIAutomation::get_ControlViewWalker
	slotElementFromHandle = 6  // IUIAutomation::ElementFromHandle

	slotFirstChild  = 4 // IUIAutomationTreeWalker::GetFirstChildElement
	slotNextSibling = 6 // IUIAutomationTreeWalker::GetNextSiblingElement

	slotGetCurrentPattern = 16 // IUIAutomationElement::GetCurrentPattern
	slotControlType       = 21 // get_CurrentControlType
	slotName              = 23 // get_CurrentName
	slotHasKeyboardFocus  = 26 // get_CurrentHasKeyboardFocus
	slotIsEnabled         = 28 // get_CurrentIsEnabled
	slotHelpText          = 31 // get_CurrentHelpText
	slotIsPassword        = 35 // get_CurrentIsPassword
	slotBoundingRectangle = 43 // get_CurrentBoundingRectangle

	slotCurrentValue = 4 // IUIAutomationValuePattern::get_CurrentValue
)

const (
	vtableSlots         = 128     // Upper bound of any slot index used here.
	clsctxInprocServer  = 1       // CLSCTX_INPROC_SERVER
	coinitMultithreaded = 0       // COINIT_MULTITHREADED
	maxBSTRUnits        = 1 << 20 // Refuse absurd strings from a misbehaving provider.
	firstHandle         = 1       // Walker handles start above zero.
)

var (
	ole32          = win.NewLazySystemDLL("ole32.dll")
	oleaut32       = win.NewLazySystemDLL("oleaut32.dll")
	coInitializeEx = ole32.NewProc("CoInitializeEx")
	coUninitialize = ole32.NewProc("CoUninitialize")
	coCreate       = ole32.NewProc("CoCreateInstance")
	sysFreeString  = oleaut32.NewProc("SysFreeString")
	sysStringLen   = oleaut32.NewProc("SysStringLen")

	clsidAutomation = win.GUID{
		Data1: 0xff48dba4,
		Data2: 0x60ef,
		Data3: 0x4201,
		Data4: [8]byte{0xaa, 0x87, 0x54, 0x10, 0x3e, 0xef, 0x59, 0x4e},
	}
	iidAutomation = win.GUID{
		Data1: 0x30cbe57d,
		Data2: 0xd9d0,
		Data3: 0x452a,
		Data4: [8]byte{0xab, 0x13, 0x7a, 0xc5, 0xac, 0x48, 0x25, 0xee},
	}
)

// comObject is a borrowed COM interface pointer. Callers own the matching
// Release; a zero value is a null interface.
type comObject struct {
	ptr unsafe.Pointer
}

// call invokes a vtable slot with the interface pointer as the first argument
// and returns the HRESULT.
func (o comObject) call(slot int, args ...uintptr) uint32 {
	vtable := *(**[vtableSlots]uintptr)(o.ptr)
	all := append([]uintptr{uintptr(o.ptr)}, args...)
	code, _, _ := syscall.SyscallN(vtable[slot], all...)

	return uint32(code)
}

func (o comObject) release() {
	if o.ptr != nil {
		o.call(slotRelease)
	}
}

// object calls a method whose last parameter receives a new interface pointer.
func (o comObject) object(slot int, args ...uintptr) (comObject, uint32) {
	var out unsafe.Pointer
	code := o.call(slot, append(args, uintptr(unsafe.Pointer(&out)))...)
	if failedHRESULT(code) {
		out = nil
	}

	return comObject{ptr: out}, code
}

// number reads an int or BOOL property; failures read as zero.
func (o comObject) number(slot int) int32 {
	var value int32
	if failedHRESULT(o.call(slot, uintptr(unsafe.Pointer(&value)))) {
		return 0
	}

	return value
}

// flag reads a BOOL property; failures read as fallback.
func (o comObject) flag(slot int, fallback bool) bool {
	var value int32
	if failedHRESULT(o.call(slot, uintptr(unsafe.Pointer(&value)))) {
		return fallback
	}

	return value != 0
}

// text reads a BSTR property and frees it; failures read as empty.
func (o comObject) text(slot int) string {
	var bstr unsafe.Pointer
	if failedHRESULT(o.call(slot, uintptr(unsafe.Pointer(&bstr)))) || bstr == nil {
		return ""
	}
	defer sysFreeString.Call(uintptr(bstr))

	units, _, _ := sysStringLen.Call(uintptr(bstr))
	if units == 0 || units > maxBSTRUnits {
		return ""
	}

	return decodeBSTR(unsafe.Slice((*uint16)(bstr), int(units)))
}

// pixels reads CurrentBoundingRectangle in physical pixels.
func (o comObject) pixels() image.Rectangle {
	var r winRect
	if failedHRESULT(o.call(slotBoundingRectangle, uintptr(unsafe.Pointer(&r)))) {
		return image.Rectangle{}
	}

	return r.pixels()
}

// initCOM enters the multithreaded apartment on this thread. The returned
// function balances only a successful initialization; RPC_E_CHANGED_MODE
// means the thread already has an apartment that is safe to reuse.
func initCOM() (func(), error) {
	code, _, _ := coInitializeEx.Call(0, coinitMultithreaded)
	switch {
	case uint32(code) == hresultChangedMode:
		return func() {}, nil
	case failedHRESULT(uint32(code)):
		return nil, hresultError("CoInitializeEx", uint32(code))
	}

	return func() { coUninitialize.Call() }, nil
}

func newAutomation() (comObject, error) {
	var out unsafe.Pointer
	code, _, _ := coCreate.Call(
		uintptr(unsafe.Pointer(&clsidAutomation)),
		0,
		clsctxInprocServer,
		uintptr(unsafe.Pointer(&iidAutomation)),
		uintptr(unsafe.Pointer(&out)),
	)
	if failedHRESULT(uint32(code)) || out == nil {
		return comObject{}, hresultError("CoCreateInstance(CUIAutomation)", uint32(code))
	}

	return comObject{ptr: out}, nil
}

// uiaReader maps walker handles to live elements. Handles are indexes, so no
// integer is ever converted back to a pointer.
type uiaReader struct {
	desk     desktop
	walker   comObject
	elements map[uintptr]comObject
	next     uintptr
}

func newUIAReader(d desktop, walker comObject) *uiaReader {
	return &uiaReader{
		desk:     d,
		walker:   walker,
		elements: map[uintptr]comObject{},
		next:     firstHandle,
	}
}

func (r *uiaReader) adopt(element comObject) uintptr {
	id := r.next
	r.next++
	r.elements[id] = element

	return id
}

// drop releases and forgets one element.
func (r *uiaReader) drop(id uintptr) {
	r.elements[id].release()
	delete(r.elements, id)
}

// node copies one element and feeds its children to visit in order.
func (r *uiaReader) node(id uintptr, visit func(uintptr) bool) Node {
	element, ok := r.elements[id]
	if !ok {
		return Node{}
	}

	n := r.attributes(element)
	r.children(element, visit)

	return n
}

func (r *uiaReader) attributes(element comObject) Node {
	password := element.number(slotIsPassword) != 0
	held := patternsOf(element)
	defer held.release()

	n := Node{
		Role:        uiaRole(element.number(slotControlType)),
		Subrole:     uiaSubrole(password),
		Title:       element.text(slotName),
		Description: element.text(slotHelpText),
		Bounds:      uiaBounds(r.desk, element.pixels()),
		Actions:     uiaActions(held.has),
		Enabled:     element.flag(slotIsEnabled, true),
		Focused:     element.flag(slotHasKeyboardFocus, false),
	}
	if !password {
		n.Value = held.value()
	}

	return n
}

// children walks the control view. The sibling is fetched before the current
// child is released, and any unvisited sibling is released on early exit.
func (r *uiaReader) children(parent comObject, visit func(uintptr) bool) {
	child, code := r.walker.object(slotFirstChild, uintptr(parent.ptr))
	if failedHRESULT(code) {
		return
	}

	for child.ptr != nil {
		next, _ := r.walker.object(slotNextSibling, uintptr(child.ptr))
		id := r.adopt(child)
		more := visit(id)
		r.drop(id)
		if !more {
			next.release()

			return
		}
		child = next
	}
}

// heldPatterns owns the pattern interfaces an element supports.
type heldPatterns map[int32]comObject

func patternsOf(element comObject) heldPatterns {
	held := heldPatterns{}
	for _, p := range uiaPatterns {
		pattern, code := element.object(slotGetCurrentPattern, uintptr(p.id))
		if !failedHRESULT(code) && pattern.ptr != nil {
			held[p.id] = pattern
		}
	}

	return held
}

func (h heldPatterns) has(id int32) bool {
	_, ok := h[id]

	return ok
}

// value reads the Value pattern text, empty when unsupported.
func (h heldPatterns) value() string {
	pattern, ok := h[uiaValuePattern]
	if !ok {
		return ""
	}

	return pattern.text(slotCurrentValue)
}

func (h heldPatterns) release() {
	for _, pattern := range h {
		pattern.release()
	}
}

func read(w Window, opts ReadOptions) (*Tree, error) {
	if _, err := Request(); err != nil {
		return nil, err
	}
	live, err := w.refresh()
	if err != nil {
		return nil, err
	}

	return readWindow(live, opts)
}

// readWindow pins one OS thread for the apartment, DPI context and walk.
func readWindow(live Window, opts ReadOptions) (*Tree, error) {
	defer physicalThread()()

	uninitialize, err := initCOM()
	if err != nil {
		return nil, err
	}
	defer uninitialize()

	d, err := winDesktop()
	if err != nil {
		return nil, err
	}
	automation, err := newAutomation()
	if err != nil {
		return nil, err
	}
	defer automation.release()

	walker, code := automation.object(slotControlViewWalker)
	if failedHRESULT(code) || walker.ptr == nil {
		return nil, hresultError("get_ControlViewWalker", code)
	}
	defer walker.release()

	root, code := automation.object(slotElementFromHandle, uintptr(live.ID))
	if failedHRESULT(code) || root.ptr == nil {
		return nil, fmt.Errorf("window %d: %w", live.ID, windowFailure(code))
	}

	reader := newUIAReader(d, walker)
	id := reader.adopt(root)
	defer reader.drop(id)

	return snapshot(id, opts, reader.node), nil
}

// windowFailure treats an unreadable element as a vanished window.
func windowFailure(code uint32) error {
	err := hresultError("ElementFromHandle", code)
	if failedHRESULT(code) && code != hresultAccessDenied {
		return fmt.Errorf("%w: %w", ErrNotFound, err)
	}

	return err
}
