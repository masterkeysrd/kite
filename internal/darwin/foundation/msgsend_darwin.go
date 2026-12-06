//go:build darwin

package foundation

import (
	"runtime"
	"structs"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

type objcSuper struct {
	_          structs.HostLayout
	Receiver   objc.ID
	SuperClass objc.Class
}

var (
	msgSendFn       uintptr
	msgSendStretFn  uintptr
	msgSendSuper2Fn uintptr
)

func loadMessageDispatch() {
	handle, err := purego.Dlopen("/usr/lib/libobjc.A.dylib", purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		panic(err)
	}
	resolve := func(name string) uintptr {
		fn, err := purego.Dlsym(handle, name)
		if err != nil {
			panic(err)
		}
		return fn
	}
	msgSendFn = resolve("objc_msgSend")
	msgSendStretFn = msgSendFn
	if runtime.GOARCH == "amd64" {
		msgSendStretFn = resolve("objc_msgSend_stret")
	}
	msgSendSuper2Fn = resolve("objc_msgSendSuper2")
}

func RegisterMsgSend(fptr any) {
	purego.RegisterFunc(fptr, msgSendFn)
}

func RegisterMsgSendStret(fptr any) {
	purego.RegisterFunc(fptr, msgSendStretFn)
}

func MsgSendAddr() uintptr {
	return msgSendFn
}

type messageWords [7]uintptr

var availableWords = make(chan *messageWords, 32)

func sendWords(words messageWords, count int) uintptr {
	var args *messageWords
	select {
	case args = <-availableWords:
	default:
		args = new(messageWords)
	}
	*args = words
	result, _, _ := purego.SyscallN(msgSendFn, args[:count]...)
	select {
	case availableWords <- args:
	default:
	}
	return result
}

func Send0(id objc.ID, sel objc.SEL) objc.ID {
	return objc.ID(sendWords(messageWords{uintptr(id), uintptr(sel)}, 2))
}

func Send1(id objc.ID, sel objc.SEL, a1 uintptr) objc.ID {
	return objc.ID(sendWords(messageWords{uintptr(id), uintptr(sel), a1}, 3))
}

func Send2(id objc.ID, sel objc.SEL, a1, a2 uintptr) objc.ID {
	return objc.ID(sendWords(messageWords{uintptr(id), uintptr(sel), a1, a2}, 4))
}

func Send3(id objc.ID, sel objc.SEL, a1, a2, a3 uintptr) objc.ID {
	return objc.ID(sendWords(messageWords{uintptr(id), uintptr(sel), a1, a2, a3}, 5))
}

func Send4(id objc.ID, sel objc.SEL, a1, a2, a3, a4 uintptr) objc.ID {
	return objc.ID(sendWords(messageWords{uintptr(id), uintptr(sel), a1, a2, a3, a4}, 6))
}

func Send5(id objc.ID, sel objc.SEL, a1, a2, a3, a4, a5 uintptr) objc.ID {
	return objc.ID(sendWords(messageWords{uintptr(id), uintptr(sel), a1, a2, a3, a4, a5}, 7))
}

func SendBool(id objc.ID, sel objc.SEL) bool {
	return uint8(Send0(id, sel)) != 0
}

func BoolArg(value bool) uintptr {
	if value {
		return 1
	}
	return 0
}

func SendPtr(id objc.ID, sel objc.SEL) unsafe.Pointer {
	r := Send0(id, sel)
	return *(*unsafe.Pointer)(unsafe.Pointer(&r))
}

func sendStringBytes(id objc.ID, sel objc.SEL, data *byte, length, encoding uintptr) objc.ID {
	r, _, _ := purego.SyscallN(msgSendFn, uintptr(id), uintptr(sel), uintptr(unsafe.Pointer(data)), length, encoding)
	return objc.ID(r)
}

func SendIDError(id objc.ID, sel objc.SEL, arg objc.ID, out *objc.ID) objc.ID {
	r, _, _ := purego.SyscallN(msgSendFn, uintptr(id), uintptr(sel), uintptr(arg), uintptr(unsafe.Pointer(out)))
	return objc.ID(r)
}

func SendIDIDError(id objc.ID, sel objc.SEL, arg, options objc.ID, out *objc.ID) objc.ID {
	r, _, _ := purego.SyscallN(msgSendFn, uintptr(id), uintptr(sel), uintptr(arg), uintptr(options), uintptr(unsafe.Pointer(out)))
	return objc.ID(r)
}

func SendSuperVoid(receiver objc.ID, superClass objc.Class, sel objc.SEL) {
	super := objcSuper{Receiver: receiver, SuperClass: superClass}
	purego.SyscallN(msgSendSuper2Fn, uintptr(unsafe.Pointer(&super)), uintptr(sel))
}

func SendSuperBoolID(receiver objc.ID, superClass objc.Class, sel objc.SEL, arg objc.ID) bool {
	super := objcSuper{Receiver: receiver, SuperClass: superClass}
	r, _, _ := purego.SyscallN(msgSendSuper2Fn, uintptr(unsafe.Pointer(&super)), uintptr(sel), uintptr(arg))
	return uint8(r) != 0
}
