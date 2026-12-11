//go:build darwin

package foundation

import (
	"fmt"
	"runtime"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

var (
	selNew                  = objc.RegisterName("new")
	selAlloc                = objc.RegisterName("alloc")
	selAutorelease          = objc.RegisterName("autorelease")
	selDrain                = objc.RegisterName("drain")
	selRetain               = objc.RegisterName("retain")
	selRelease              = objc.RegisterName("release")
	selInitWithBytes        = objc.RegisterName("initWithBytes:length:encoding:")
	selUTF8String           = objc.RegisterName("UTF8String")
	selLengthOfBytes        = objc.RegisterName("lengthOfBytesUsingEncoding:")
	selDistantFuture        = objc.RegisterName("distantFuture")
	selDistantPast          = objc.RegisterName("distantPast")
	selLocalizedDescription = objc.RegisterName("localizedDescription")
	selIsMainThread         = objc.RegisterName("isMainThread")
	selDateSinceNow         = objc.RegisterName("dateWithTimeIntervalSinceNow:")
)

var sendDouble func(id objc.ID, sel objc.SEL, v float64) objc.ID

var (
	clsNSAutoreleasePool objc.ID
	clsNSString          objc.ID
	clsNSDate            objc.ID
	clsNSThread          objc.ID
	distantFuture        Date
	distantPast          Date
)

func init() {
	loadMessageDispatch()
	RegisterMsgSend(&sendDouble)
	_, err := purego.Dlopen("/System/Library/Frameworks/Foundation.framework/Foundation", purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		panic(err)
	}
	clsNSAutoreleasePool = class("NSAutoreleasePool")
	clsNSString = class("NSString")
	clsNSDate = class("NSDate")
	clsNSThread = class("NSThread")
	clsNSData = class("NSData")
	clsNSArray = class("NSArray")
	clsNSURL = class("NSURL")

	defer LockThreadWithPool()()
	distantFuture = Date{Retain(Send0(clsNSDate, selDistantFuture))}
	distantPast = Date{Retain(Send0(clsNSDate, selDistantPast))}
}

func class(name string) objc.ID {
	return objc.ID(objc.GetClass(name))
}

func IsMainThread() bool {
	return SendBool(clsNSThread, selIsMainThread)
}

type AutoreleasePool struct{ id objc.ID }

func NewAutoreleasePool() AutoreleasePool {
	return AutoreleasePool{Send0(clsNSAutoreleasePool, selNew)}
}

func (p AutoreleasePool) Drain() {
	Send0(p.id, selDrain)
}

func LockThreadWithPool() func() {
	runtime.LockOSThread()
	pool := NewAutoreleasePool()
	return func() {
		pool.Drain()
		runtime.UnlockOSThread()
	}
}

type String struct{ id objc.ID }

const utf8StringEncoding = 4

func NewString(s string) String {
	allocated := Send0(clsNSString, selAlloc)
	id := sendStringBytes(allocated, selInitWithBytes, unsafe.StringData(s), uintptr(len(s)), utf8StringEncoding)
	return StringFromID(Send0(id, selAutorelease))
}

func StringFromID(id objc.ID) String {
	return String{id}
}

func (s String) ID() objc.ID { return s.id }

func (s String) GoString() string {
	if s.id == 0 {
		return ""
	}
	length := Send1(s.id, selLengthOfBytes, utf8StringEncoding)
	bytes := (*byte)(SendPtr(s.id, selUTF8String))
	return string(unsafe.Slice(bytes, length))
}

type Date struct{ id objc.ID }

func (d Date) ID() objc.ID { return d.id }

func DistantFuture() Date {
	return distantFuture
}

func DistantPast() Date {
	return distantPast
}

// DateAfter returns the date wait from now, autoreleased by the caller's pool.
// A zero or negative wait is [DistantPast], so waiting until it never blocks.
func DateAfter(wait time.Duration) Date {
	if wait <= 0 {
		return distantPast
	}
	return Date{sendDouble(clsNSDate, selDateSinceNow, wait.Seconds())}
}

type Error struct{ id objc.ID }

func ErrorFromID(id objc.ID) Error { return Error{id} }

func (e Error) IsNil() bool { return e.id == 0 }

func (e Error) LocalizedDescription() string {
	return StringFromID(Send0(e.id, selLocalizedDescription)).GoString()
}

func (e Error) Wrap(prefix, operation string) error {
	if e.IsNil() {
		return fmt.Errorf("%s: %s failed", prefix, operation)
	}
	return fmt.Errorf("%s: %s: %s", prefix, operation, e.LocalizedDescription())
}

func Retain(id objc.ID) objc.ID {
	if id == 0 {
		return 0
	}
	return Send0(id, selRetain)
}

func Release(id objc.ID) {
	if id != 0 {
		Send0(id, selRelease)
	}
}
