package win32

import (
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/masterkeysrd/kite/gfx/backend"
)

// OLE clipboard formats and flags.
const (
	cfUnicodeText  uint16  = 13
	cfHDrop        uint16  = 15
	tymedHGlobal   uint32  = 1
	dataDirGet     uintptr = 1
	gmemMoveable   uint32  = 0x0002
	dragKeyLButton uintptr = 0x0001
)

// HRESULTs the COM objects return.
const (
	sOK                  uintptr = 0
	dataSSameFormatEtc   uintptr = 0x00040130
	dragDropSDrop        uintptr = 0x00040100
	dragDropSCancel      uintptr = 0x00040101
	dragDropSUseDefaults uintptr = 0x00040102
	eNoInterface         uintptr = 0x80004002
	eNotImpl             uintptr = 0x80004001
	dvEFormatEtc         uintptr = 0x80040064
	oleEAdviseNotSupport uintptr = 0x80040003
)

var (
	oleDLL = windows.NewLazySystemDLL("ole32.dll")

	procOleInitialize = oleDLL.NewProc("OleInitialize")
	procDoDragDrop    = oleDLL.NewProc("DoDragDrop")
	userDLL           = windows.NewLazySystemDLL("user32.dll")

	memoryDLL = windows.NewLazySystemDLL("kernel32.dll")

	procGlobalAlloc  = memoryDLL.NewProc("GlobalAlloc")
	procGlobalLock   = memoryDLL.NewProc("GlobalLock")
	procGlobalUnlock = memoryDLL.NewProc("GlobalUnlock")
	procGlobalFree   = memoryDLL.NewProc("GlobalFree")

	procRegisterClipboardFmt  = userDLL.NewProc("RegisterClipboardFormatW")
	procSHCreateStdEnumFmtEtc = shell32.NewProc("SHCreateStdEnumFmtEtc")

	guidIUnknown    = windows.GUID{Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	guidIDataObject = windows.GUID{Data1: 0x10E, Data4: guidIUnknown.Data4}
	guidIDropSource = windows.GUID{Data1: 0x121, Data4: guidIUnknown.Data4}

	comRegistry                = comObjects{live: map[uintptr]any{}}
	dataObjectVtable, sourceVT = buildVtables()
)

// formatEtc is the FORMATETC structure.
type formatEtc struct {
	format uint16
	ptd    uintptr
	aspect uint32
	index  int32
	tymed  uint32
}

// stgMedium is the STGMEDIUM structure.
type stgMedium struct {
	tymed   uint32
	hGlobal uintptr
	_       uintptr
}

// formatData is one clipboard format an outbound drag serves.
type formatData struct {
	format uint16
	bytes  []byte
}

// dataObject is a COM IDataObject; the vtable pointer comes first.
type dataObject struct {
	vtbl    *[12]uintptr
	formats []formatData
}

// dropSource is a COM IDropSource; the vtable pointer comes first.
type dropSource struct {
	vtbl *[5]uintptr
}

// comObjects keeps Go-allocated COM objects reachable while native code holds
// their address.
type comObjects struct {
	mu   sync.Mutex
	live map[uintptr]any
}

func (c *comObjects) add(address uintptr, object any) {
	c.mu.Lock()
	c.live[address] = object
	c.mu.Unlock()
}

func (c *comObjects) get(address uintptr) any {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.live[address]
}

func (c *comObjects) remove(address uintptr) {
	c.mu.Lock()
	delete(c.live, address)
	c.mu.Unlock()
}

// buildVtables creates the callbacks once; there is a hard limit on how many
// a process may create.
func buildVtables() (*[12]uintptr, *[5]uintptr) {
	cb := syscall.NewCallback

	unknownQuery := cb(queryInterface)
	addRef := cb(func(uintptr) uintptr { return 1 })
	release := cb(func(uintptr) uintptr { return 1 })
	notImpl := cb(func(uintptr, uintptr, uintptr) uintptr { return eNotImpl })
	advise := cb(func(uintptr, uintptr, uintptr, uintptr, uintptr) uintptr {
		return oleEAdviseNotSupport
	})
	adviseOne := cb(func(uintptr, uintptr) uintptr { return oleEAdviseNotSupport })

	data := &[12]uintptr{
		unknownQuery, addRef, release,
		cb(dataGetData), notImpl, cb(dataQueryGetData), cb(dataCanonical),
		notImpl, cb(dataEnumFormats), advise, adviseOne, adviseOne,
	}
	source := &[5]uintptr{
		unknownQuery, addRef, release,
		cb(sourceQueryContinue), cb(func(uintptr, uintptr) uintptr { return dragDropSUseDefaults }),
	}

	return data, source
}

// nativeAt views the native memory at address as a T. COM hands callbacks raw
// addresses, which vet rejects as direct uintptr conversions.
func nativeAt[T any](address uintptr) *T {
	return (*T)(*(*unsafe.Pointer)(unsafe.Pointer(&address)))
}

// queryInterface answers IUnknown, IDataObject and IDropSource.
func queryInterface(this, riid, out uintptr) uintptr {
	id := nativeAt[windows.GUID](riid)
	_, isData := comRegistry.get(this).(*dataObject)
	_, isSource := comRegistry.get(this).(*dropSource)

	ok := *id == guidIUnknown ||
		(isData && *id == guidIDataObject) ||
		(isSource && *id == guidIDropSource)
	if !ok {
		*nativeAt[uintptr](out) = 0

		return eNoInterface
	}

	*nativeAt[uintptr](out) = this

	return sOK
}

// find returns the bytes served for format.
func (d *dataObject) find(format uint16) ([]byte, bool) {
	for _, entry := range d.formats {
		if entry.format == format {
			return entry.bytes, true
		}
	}

	return nil, false
}

// supports reports whether the request names a format served in global memory.
func (d *dataObject) supports(fe *formatEtc) bool {
	_, found := d.find(fe.format)

	return found && fe.tymed&tymedHGlobal != 0
}

func dataGetData(this, request, medium uintptr) uintptr {
	object, ok := comRegistry.get(this).(*dataObject)
	fe := nativeAt[formatEtc](request)

	if !ok || !object.supports(fe) {
		return dvEFormatEtc
	}

	bytes, _ := object.find(fe.format)

	handle, err := globalCopy(bytes)
	if err != nil {
		return eNotImpl
	}

	*nativeAt[stgMedium](medium) = stgMedium{tymed: tymedHGlobal, hGlobal: handle}

	return sOK
}

func dataQueryGetData(this, request uintptr) uintptr {
	object, ok := comRegistry.get(this).(*dataObject)
	if ok && object.supports(nativeAt[formatEtc](request)) {
		return sOK
	}

	return dvEFormatEtc
}

func dataCanonical(_, _, out uintptr) uintptr {
	nativeAt[formatEtc](out).ptd = 0

	return dataSSameFormatEtc
}

func dataEnumFormats(this, direction, out uintptr) uintptr {
	object, ok := comRegistry.get(this).(*dataObject)
	if !ok || direction != dataDirGet || len(object.formats) == 0 {
		return eNotImpl
	}

	list := make([]formatEtc, len(object.formats))
	for index, entry := range object.formats {
		list[index] = formatEtc{format: entry.format, aspect: 1, index: -1, tymed: tymedHGlobal}
	}

	hr, _, _ := procSHCreateStdEnumFmtEtc.Call(
		uintptr(len(list)),
		uintptr(unsafe.Pointer(&list[0])),
		out,
	)

	return hr
}

// sourceQueryContinue ends the drag on Escape or when the button is released.
func sourceQueryContinue(_, escape, keyState uintptr) uintptr {
	switch {
	case escape != 0:
		return dragDropSCancel
	case keyState&dragKeyLButton == 0:
		return dragDropSDrop
	default:
		return sOK
	}
}

// globalCopy copies data into a movable global memory block.
func globalCopy(data []byte) (uintptr, error) {
	handle, _, err := procGlobalAlloc.Call(uintptr(gmemMoveable), uintptr(len(data)))
	if handle == 0 {
		return 0, err
	}

	address, _, err := procGlobalLock.Call(handle)
	if address == 0 {
		_, _, _ = procGlobalFree.Call(handle)

		return 0, err
	}

	block := *(*unsafe.Pointer)(unsafe.Pointer(&address))
	copy(unsafe.Slice((*byte)(block), len(data)), data)
	_, _, _ = procGlobalUnlock.Call(handle)

	return handle, nil
}

// registerFormat returns the clipboard format number of a named format.
func registerFormat(name string) uint16 {
	pointer, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return 0
	}

	id, _, _ := procRegisterClipboardFmt.Call(uintptr(unsafe.Pointer(pointer)))

	return uint16(id)
}

// newDataObject builds the data object for what the drag offers, or nil when
// there is nothing a Windows target can read.
func newDataObject(offer payload) *dataObject {
	object := &dataObject{vtbl: dataObjectVtable}

	if offer.text != "" {
		object.formats = append(object.formats, formatData{cfUnicodeText, utf16Bytes(offer.text)})
	}

	if html := registerFormat("HTML Format"); offer.html != "" && html != 0 {
		object.formats = append(object.formats, formatData{html, cfHTMLBytes(offer.html)})
	}

	if len(offer.paths) > 0 {
		object.formats = append(object.formats, formatData{cfHDrop, hdropBytes(offer.paths)})
	}

	if len(object.formats) == 0 {
		return nil
	}

	return object
}

// utf16Bytes encodes s as NUL-terminated little-endian UTF-16.
func utf16Bytes(s string) []byte {
	var data []byte

	for _, unit := range utf16z(s) {
		data = append(data, byte(unit), byte(unit>>8))
	}

	return data
}

// StartOutboundDrag runs the OLE drag loop on the window thread. DoDragDrop
// blocks until the user drops or cancels, while the platform keeps posting
// events to the window's inbox.
func (w *Window) StartOutboundDrag(req backend.OutboundDrag, done func(backend.DragEffect)) {
	object := newDataObject(payloadOf(req.Items))
	if object == nil {
		done(backend.DragEffectNone)

		return
	}

	source := &dropSource{vtbl: sourceVT}
	objectAddress := uintptr(unsafe.Pointer(object))
	sourceAddress := uintptr(unsafe.Pointer(source))

	comRegistry.add(objectAddress, object)
	comRegistry.add(sourceAddress, source)

	defer comRegistry.remove(objectAddress)
	defer comRegistry.remove(sourceAddress)

	_, _, _ = procOleInitialize.Call(0)

	var effect uint32

	hr, _, _ := procDoDragDrop.Call(
		objectAddress,
		sourceAddress,
		uintptr(dropEffectsOf(req.Allowed)),
		uintptr(unsafe.Pointer(&effect)),
	)

	if hr != dragDropSDrop {
		done(backend.DragEffectNone)

		return
	}

	done(dragEffectOfDrop(effect))
}
