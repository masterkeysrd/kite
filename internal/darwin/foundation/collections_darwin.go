//go:build darwin

package foundation

import (
	"runtime"
	"slices"
	"unsafe"

	"github.com/ebitengine/purego/objc"
)

var (
	clsNSData          objc.ID
	clsNSArray         objc.ID
	clsNSURL           objc.ID
	selDataWithBytes   = objc.RegisterName("dataWithBytes:length:")
	selBytes           = objc.RegisterName("bytes")
	selLength          = objc.RegisterName("length")
	selArrayWithObject = objc.RegisterName("arrayWithObject:")
	selCount           = objc.RegisterName("count")
	selObjectAtIndex   = objc.RegisterName("objectAtIndex:")
	selURLWithString   = objc.RegisterName("URLWithString:")
	selFileURLWithPath = objc.RegisterName("fileURLWithPath:")
	selAbsoluteString  = objc.RegisterName("absoluteString")
	selPath            = objc.RegisterName("path")
)

type Data struct{ id objc.ID }

func NewData(b []byte) Data {
	if len(b) == 0 {
		return DataFromID(Send2(clsNSData, selDataWithBytes, 0, 0))
	}
	var pin runtime.Pinner
	ptr := unsafe.SliceData(b)
	pin.Pin(ptr)
	defer pin.Unpin()
	return DataFromID(Send2(clsNSData, selDataWithBytes, uintptr(unsafe.Pointer(ptr)), uintptr(len(b))))
}

func DataFromID(id objc.ID) Data {
	return Data{id}
}

func (d Data) IsNil() bool {
	return d.id == 0
}

func (d Data) ID() objc.ID {
	return d.id
}

func (d Data) Bytes() []byte {
	length := Send0(d.id, selLength)
	ptr := (*byte)(SendPtr(d.id, selBytes))
	return slices.Clone(unsafe.Slice(ptr, length))
}

type Array struct{ id objc.ID }

func ArrayFromID(id objc.ID) Array {
	return Array{id}
}

func NewArrayWithObject(obj objc.ID) Array {
	if obj == 0 {
		return Array{}
	}
	return ArrayFromID(Send1(clsNSArray, selArrayWithObject, uintptr(obj)))
}

func (a Array) Count() int {
	return int(Send0(a.id, selCount))
}

func (a Array) ObjectAt(index int) objc.ID {
	return Send1(a.id, selObjectAtIndex, uintptr(index))
}

func (a Array) ID() objc.ID {
	return a.id
}

type URL struct{ id objc.ID }

func URLFromID(id objc.ID) URL {
	return URL{id}
}

func NewURL(raw string) URL {
	return URL{Send1(clsNSURL, selURLWithString, uintptr(NewString(raw).ID()))}
}

func NewFileURL(path string) URL {
	return URL{Send1(clsNSURL, selFileURLWithPath, uintptr(NewString(path).ID()))}
}

func (u URL) IsNil() bool {
	return u.id == 0
}

func (u URL) AbsoluteString() string {
	return StringFromID(Send0(u.id, selAbsoluteString)).GoString()
}

func (u URL) Path() string {
	return StringFromID(Send0(u.id, selPath)).GoString()
}

func (u URL) ID() objc.ID {
	return u.id
}
