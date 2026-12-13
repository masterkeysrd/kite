//go:build ignore

package cocoa

//gencabi:lib /System/Library/Frameworks/CoreVideo.framework/CoreVideo
//gencabi:flags RTLD_NOW|RTLD_LOCAL
//gencabi:struct videoLib
type videoABI interface {
	//gencabi:sym CVDisplayLinkCreateWithActiveCGDisplays
	create(link *uintptr) int32
	//gencabi:sym CVDisplayLinkSetOutputCallback
	callback(link, fn, context uintptr) int32
	//gencabi:sym CVDisplayLinkStart
	start(link uintptr) int32
	//gencabi:sym CVDisplayLinkStop
	stop(link uintptr) int32
	//gencabi:sym CVDisplayLinkRelease
	release(link uintptr)
}
