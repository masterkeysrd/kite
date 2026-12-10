//go:build (darwin || linux) && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

package vulkan

import (
	"errors"
	"fmt"
	"runtime"
	"unsafe"

	"github.com/ebitengine/purego"
)

// loaderNames lists the sonames the Vulkan loader is known by, in preference order. On
// macOS the loader is usually absent unless the SDK or MoltenVK is installed, so the
// MoltenVK library itself is tried as a last resort.
func loaderNames() []string {
	switch runtime.GOOS {
	case "darwin":
		return []string{
			"libvulkan.1.dylib",
			"/opt/homebrew/lib/libvulkan.1.dylib",
			"/usr/local/lib/libvulkan.1.dylib",
			"libMoltenVK.dylib",
			"/opt/homebrew/lib/libMoltenVK.dylib",
			"/usr/local/lib/libMoltenVK.dylib",
		}
	default:
		return []string{"libvulkan.so.1", "libvulkan.so"}
	}
}

// binder resolves C symbols. The first failure is kept so a missing entry point reports
// the name that was actually missing.
type binder struct {
	resolve func(symbol string) uintptr
	err     error
}

// address resolves symbol and stores it in target, recording a failure when it is absent.
func (b *binder) address(target *uintptr, symbol string) {
	if b.err != nil {
		return
	}
	address := b.resolve(symbol)
	if address == 0 {
		b.err = fmt.Errorf("vulkan: entry point %s unavailable", symbol)
		return
	}
	*target = address
}

// optionalAddress stores symbol without recording a failure when it is absent. Any error
// from a previous binding still blocks it, so a genuinely broken loader is reported.
func (b *binder) optionalAddress(target *uintptr, symbol string) {
	if b.err != nil {
		return
	}
	*target = b.resolve(symbol)
}

// bind looks symbol up and registers it onto target, which must be a pointer to a func
// variable whose signature matches the C prototype. Only the handful of entry points
// callable before an instance exists use this; everything else binds as a raw address and
// calls through the generated SyscallN wrappers.
func bind[F any](b *binder, target *F, symbol string) {
	if b.err != nil {
		return
	}
	address := b.resolve(symbol)
	if address == 0 {
		b.err = fmt.Errorf("vulkan: entry point %s unavailable", symbol)
		return
	}
	purego.RegisterFunc(target, address)
}

// loader owns the dlopened loader library.
type loader struct {
	handle uintptr

	enumerateInstanceExtensionProperties func(layer *byte, count *uint32, properties *extensionProperties) vkResult
	enumerateInstanceLayerProperties     func(count *uint32, properties *layerProperties) vkResult
	createInstance                       func(info *instanceCreateInfo, allocator uintptr, out *uintptr) vkResult
	getInstanceProcAddr                  func(instance uintptr, name *byte) uintptr
	destroyInstance                      func(instance uintptr, allocator uintptr)
}

// errNoLoader reports that no Vulkan loader library could be opened.
var errNoLoader = errors.New("no Vulkan loader found")

// openLoader loads the system Vulkan loader and binds the entry points usable before an
// instance exists.
func openLoader() (*loader, error) {
	var lastErr error
	for _, name := range loaderNames() {
		handle, err := purego.Dlopen(name, purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			lastErr = fmt.Errorf("%s: %w", name, err)
			continue
		}
		l := &loader{handle: handle}
		b := &binder{resolve: func(symbol string) uintptr {
			address, err := purego.Dlsym(handle, symbol)
			if err != nil {
				return 0
			}
			return address
		}}
		bind(b, &l.enumerateInstanceExtensionProperties, "vkEnumerateInstanceExtensionProperties")
		bind(b, &l.enumerateInstanceLayerProperties, "vkEnumerateInstanceLayerProperties")
		bind(b, &l.createInstance, "vkCreateInstance")
		bind(b, &l.getInstanceProcAddr, "vkGetInstanceProcAddr")
		bind(b, &l.destroyInstance, "vkDestroyInstance")
		if b.err != nil {
			lastErr = b.err
			continue
		}
		return l, nil
	}
	if lastErr == nil {
		return nil, fmt.Errorf("vulkan: %w", errNoLoader)
	}
	// Wrap errNoLoader so IsUnavailable recognises a missing or unusable
	// loader, while the message keeps the dlopen/dlsym detail.
	return nil, fmt.Errorf("vulkan: %w: %w", errNoLoader, lastErr)
}

// bindAPI resolves every entry point reachable from an instance through
// vkGetInstanceProcAddr, which is legal for device functions too and avoids a second
// vkGetDeviceProcAddr pass. The generated methods call through the stored addresses with
// plain word arguments, so binding is just address resolution with no reflection.
func (l *loader) bindAPI(instance uintptr) (*api, error) {
	a := &api{}
	b := &binder{resolve: func(symbol string) uintptr {
		name := cString(symbol)
		defer runtime.KeepAlive(name)
		return l.getInstanceProcAddr(instance, &name[0])
	}}
	a.bindProcs(b)
	if b.err != nil {
		return nil, b.err
	}
	return a, nil
}

// cString returns a NUL-terminated copy of s suitable for a Vulkan name parameter. Every
// Vulkan function that takes a name copies it before returning, so a Go-allocated slice is
// safe as long as the caller keeps it alive across the call (runtime.KeepAlive).
func cString(s string) []byte {
	buf := make([]byte, len(s)+1)
	copy(buf, s)
	return buf
}

// cStrings returns a Go-owned array of pointers to NUL-terminated names.
func cStrings(names []string) ([]uintptr, [][]byte) {
	if len(names) == 0 {
		return nil, nil
	}
	buffers := make([][]byte, len(names))
	pointers := make([]uintptr, len(names))
	for i, name := range names {
		buffers[i] = cString(name)
		pointers[i] = uintptr(unsafe.Pointer(&buffers[i][0]))
	}
	return pointers, buffers
}

// shaderEntryPoint is the entry point name the scene shaders export.
const shaderEntryPoint = "main"

// mappedSlice views count values of T starting at memory mapped by vkMapMemory. The pointer
// stays valid for the lifetime of the allocation it came from.
func mappedSlice[T any](address unsafe.Pointer, count int) []T {
	if address == nil || count == 0 {
		return nil
	}
	return unsafe.Slice((*T)(address), count)
}
