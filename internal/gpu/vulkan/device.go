//go:build (darwin || linux) && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

package vulkan

import (
	"errors"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gpu"
)

const (
	// appName identifies the application to drivers and validation layers.
	appName = "kite"

	// validationLayer is the Khronos validation layer, enabled only when asked for and
	// actually installed.
	validationLayer = "VK_LAYER_KHRONOS_validation"

	// minAtlasPage is the smallest maximum texture size the driver will accept, so an
	// atlas page the driver later requests is guaranteed to fit.
	minAtlasPage = 2048
)

// resultError wraps a Vulkan failure code with the operation that produced it.
func resultError(op string, result vkResult) error {
	if result == success {
		return nil
	}
	err := fmt.Errorf("vulkan: %s: %s", op, resultName(result))
	switch result {
	case errorDeviceLost, errorOutOfDeviceMemory, errorOutOfHostMemory:
		return &backend.BackendError{Err: err}
	default:
		return err
	}
}

// resultName names the failure codes a caller can act on; anything else prints its numeric
// value so an unrecognised code is never mistaken for a known one.
func resultName(result vkResult) string {
	if name, ok := resultNames[result]; ok {
		return name
	}
	return fmt.Sprintf("VkResult(%d)", int32(result))
}

var resultNames = map[vkResult]string{
	success:                   "VK_SUCCESS",
	notReady:                  "VK_NOT_READY",
	timeout:                   "VK_TIMEOUT",
	errorOutOfHostMemory:      "VK_ERROR_OUT_OF_HOST_MEMORY",
	errorOutOfDeviceMemory:    "VK_ERROR_OUT_OF_DEVICE_MEMORY",
	errorInitializationFailed: "VK_ERROR_INITIALIZATION_FAILED",
	errorDeviceLost:           "VK_ERROR_DEVICE_LOST",
	errorLayerNotPresent:      "VK_ERROR_LAYER_NOT_PRESENT",
	errorExtensionNotPresent:  "VK_ERROR_EXTENSION_NOT_PRESENT",
	errorFeatureNotPresent:    "VK_ERROR_FEATURE_NOT_PRESENT",
	errorIncompatibleDriver:   "VK_ERROR_INCOMPATIBLE_DRIVER",
	errorTooManyObjects:       "VK_ERROR_TOO_MANY_OBJECTS",
	errorFormatNotSupported:   "VK_ERROR_FORMAT_NOT_SUPPORTED",
	errorOutOfDateKhr:         "VK_ERROR_OUT_OF_DATE_KHR",
	errorSurfaceLostKhr:       "VK_ERROR_SURFACE_LOST_KHR",
	errorNativeWindowInUseKhr: "VK_ERROR_NATIVE_WINDOW_IN_USE_KHR",
	suboptimalKhr:             "VK_SUBOPTIMAL_KHR",
	errorUnknown:              "VK_ERROR_UNKNOWN",
}

// fixedString reads a NUL-padded C char array.
func fixedString(raw []byte) string {
	if end := strings.IndexByte(string(raw), 0); end >= 0 {
		return string(raw[:end])
	}
	return string(raw)
}

// sliceData returns the address of a slice's first element, or nil when empty.
func sliceData[T any](s []T) *T {
	if len(s) == 0 {
		return nil
	}
	return &s[0]
}

func slicePtr[T any](s []T) uintptr { return uintptr(unsafe.Pointer(sliceData(s))) }

// containsFold reports whether names includes name, ignoring case as Vulkan layer names are
// matched case-insensitively by the loader.
func containsFold(names []string, name string) bool {
	for _, candidate := range names {
		if strings.EqualFold(candidate, name) {
			return true
		}
	}
	return false
}

// instance brings up the Vulkan instance. Extensions are filtered against what the loader
// actually offers so a missing optional surface extension reports clearly instead of failing
// with an opaque initialization error.
func createInstance(l *loader, extensions []string, wantValidation bool) (uintptr, error) {
	app := applicationInfo{
		SType:              structureTypeApplicationInfo,
		ApplicationVersion: apiVersion11,
		EngineVersion:      apiVersion11,
		ApiVersion:         apiVersion11,
	}
	nameBuf, engineBuf := cString(appName), cString("kite")
	app.PApplicationName = uintptr(unsafe.Pointer(&nameBuf[0]))
	app.PEngineName = uintptr(unsafe.Pointer(&engineBuf[0]))

	var layers []string
	if wantValidation && containsFold(l.layerNames(), validationLayer) {
		layers = []string{validationLayer}
	}

	available := l.instanceExtensionNames()
	// MoltenVK and other portability drivers are hidden from enumeration unless the
	// instance opts in, which itself needs the portability extension plus the properties2
	// query it relaxes. Both are requested only when the loader actually offers them.
	extensions = withPortabilityExtensions(extensions, available)

	var missing []string
	for _, extension := range extensions {
		if !containsFold(available, extension) {
			missing = append(missing, extension)
		}
	}
	if len(missing) > 0 {
		// A loader without the extensions Kite needs (typically one with no
		// driver installed) means this machine cannot run Vulkan.
		return 0, fmt.Errorf("vulkan: %w: instance extensions unavailable: %s",
			ErrNoDevice, strings.Join(missing, ", "))
	}

	extensionPointers, extensionBuffers := cStrings(extensions)
	layerPointers, layerBuffers := cStrings(layers)
	info := instanceCreateInfo{
		SType:                   structureTypeInstanceCreateInfo,
		PApplicationInfo:        uintptr(unsafe.Pointer(&app)),
		EnabledExtensionCount:   uint32(len(extensionPointers)),
		PpEnabledExtensionNames: slicePtr(extensionPointers),
		EnabledLayerCount:       uint32(len(layerPointers)),
		PpEnabledLayerNames:     slicePtr(layerPointers),
	}
	if contains(extensions, portabilityEnumerationExtension) {
		info.Flags |= instanceCreateEnumeratePortabilityBitKhr
	}

	var instance uintptr
	result := l.createInstance(&info, 0, &instance)
	runtime.KeepAlive(nameBuf)
	runtime.KeepAlive(engineBuf)
	runtime.KeepAlive(extensionPointers)
	runtime.KeepAlive(extensionBuffers)
	runtime.KeepAlive(layerPointers)
	runtime.KeepAlive(layerBuffers)
	if result == errorIncompatibleDriver {
		// A loader is present but no installed driver can serve this build, which is the
		// same "no device here" condition callers skip or fall back on.
		return 0, fmt.Errorf("%w: vkCreateInstance reported %s", ErrNoDevice, resultName(result))
	}
	if err := resultError("vkCreateInstance", result); err != nil {
		return 0, err
	}
	return instance, nil
}

const (
	// portabilityEnumerationExtension opts physical device enumeration into reporting
	// drivers marked as portability implementations, such as MoltenVK.
	portabilityEnumerationExtension = "VK_KHR_portability_enumeration"
	// physicalDeviceProperties2Extension widens the properties query that portability
	// drivers rely on; the loader only accepts the portability flag alongside it.
	physicalDeviceProperties2Extension = "VK_KHR_get_physical_device_properties2"
)

// withPortabilityExtensions appends the portability opt-in extensions when the loader
// offers them, so a driver on macOS or Windows sees MoltenVK and the ANGLE layer while a
// fully conformant Linux stack keeps a minimal instance.
func withPortabilityExtensions(extensions, available []string) []string {
	if !containsFold(available, portabilityEnumerationExtension) {
		return extensions
	}
	for _, name := range []string{physicalDeviceProperties2Extension, portabilityEnumerationExtension} {
		if !contains(extensions, name) {
			extensions = append(extensions, name)
		}
	}
	return extensions
}

// contains reports whether names includes name exactly.
func contains(names []string, name string) bool {
	return slices.Contains(names, name)
}

// layerNames lists the instance layers the loader exposes.
func (l *loader) layerNames() []string {
	if l.enumerateInstanceLayerProperties == nil {
		return nil
	}
	var count uint32
	if l.enumerateInstanceLayerProperties(&count, nil) != success || count == 0 {
		return nil
	}
	properties := make([]layerProperties, count)
	if l.enumerateInstanceLayerProperties(&count, sliceData(properties)) != success {
		return nil
	}
	names := make([]string, 0, count)
	for _, property := range properties[:count] {
		names = append(names, fixedString(property.LayerName[:]))
	}
	return names
}

// instanceExtensionNames lists the extensions available without a physical device.
func (l *loader) instanceExtensionNames() []string {
	var count uint32
	if l.enumerateInstanceExtensionProperties(nil, &count, nil) != success || count == 0 {
		return nil
	}
	properties := make([]extensionProperties, count)
	if l.enumerateInstanceExtensionProperties(nil, &count, sliceData(properties)) != success {
		return nil
	}
	names := make([]string, 0, count)
	for _, property := range properties[:count] {
		names = append(names, fixedString(property.ExtensionName[:]))
	}
	return names
}

type queueLock struct {
	sync.Mutex
	waiting atomic.Pointer[gpu.PresentWake]
}

func (q *queueLock) register(wake gpu.PresentWake) bool {
	q.waiting.Store(&wake)
	if !q.TryLock() {
		return false
	}
	q.waiting.Store(nil)
	return true
}

func (q *queueLock) Unlock() {
	q.Mutex.Unlock()
	if w := q.waiting.Swap(nil); w != nil && *w != nil {
		(*w).WakePresent()
	}
}

// device holds the selected physical device, its logical device, and the queue the driver
// submits everything to. The driver uses a single queue family for graphics, transfer and
// presentation to keep synchronisation to one fence.
type device struct {
	queueMu     queueLock
	instance    uintptr
	physical    uintptr
	logical     uintptr
	queue       uintptr
	queueFamily uint32

	properties physicalDeviceProperties
	memory     physicalDeviceMemoryProperties
}

// pickPhysicalDevice selects the most capable device able to present to surface (pass 0 for
// offscreen use).
func (d *device) pickPhysicalDevice(a *api, surface uintptr) error {
	var count uint32
	if err := resultError("vkEnumeratePhysicalDevices", a.enumeratePhysicalDevices(d.instance, &count, nil)); err != nil {
		return err
	}
	if count == 0 {
		return ErrNoDevice
	}
	candidates := make([]uintptr, count)
	if err := resultError("vkEnumeratePhysicalDevices", a.enumeratePhysicalDevices(d.instance, &count, sliceData(candidates))); err != nil {
		return err
	}

	best := -1
	for _, candidate := range candidates[:count] {
		var properties physicalDeviceProperties
		a.getPhysicalDeviceProperties(candidate, &properties)
		family, ok := d.queueFamilyOf(a, candidate, surface)
		if !ok {
			continue
		}
		score := deviceScore(properties.DeviceType)
		if properties.Limits.MaxImageDimension2D < minAtlasPage {
			score -= 100
		}
		if score > best {
			best = score
			d.physical = candidate
			d.properties = properties
			d.queueFamily = family
		}
	}
	if d.physical == 0 {
		if surface != 0 {
			return fmt.Errorf("%w: none presents to this surface", ErrNoDevice)
		}
		return fmt.Errorf("%w: none supports graphics", ErrNoDevice)
	}
	a.getPhysicalDeviceMemoryProperties(d.physical, &d.memory)
	return nil
}

// deviceScore ranks discrete above integrated, virtual and software devices.
func deviceScore(kind uint32) int {
	switch kind {
	case physicalDeviceTypeDiscreteGpu:
		return 3
	case physicalDeviceTypeIntegratedGpu:
		return 2
	case physicalDeviceTypeVirtualGpu:
		return 1
	default:
		return 0
	}
}

// queueFamilyOf returns the first family that does graphics and, when surface is non-zero,
// presentation too.
func (d *device) queueFamilyOf(a *api, physical uintptr, surface uintptr) (uint32, bool) {
	var count uint32
	a.getPhysicalDeviceQueueFamilyProperties(physical, &count, nil)
	if count == 0 {
		return 0, false
	}
	families := make([]queueFamilyProperties, count)
	a.getPhysicalDeviceQueueFamilyProperties(physical, &count, sliceData(families))

	for i := range families[:count] {
		if families[i].QueueFlags&queueGraphicsBit == 0 {
			continue
		}
		if surface == 0 {
			return uint32(i), true
		}
		if a.getPhysicalDeviceSurfaceSupportKHRProc == 0 {
			return 0, false
		}
		var supported vkBool
		if a.getPhysicalDeviceSurfaceSupportKHR(physical, uint32(i), surface, &supported) == success && supported != vkFalse {
			return uint32(i), true
		}
	}
	return 0, false
}

// logicalExtensions lists the device extensions to enable. VK_KHR_swapchain is requested
// only when the driver is created for swapchain presentation.
func (d *device) createLogical(a *api, enableSwapchain bool) error {
	priorities := []float32{1}
	queueInfo := deviceQueueCreateInfo{
		SType:            structureTypeDeviceQueueCreateInfo,
		QueueFamilyIndex: d.queueFamily,
		QueueCount:       1,
		PQueuePriorities: uintptr(unsafe.Pointer(&priorities[0])),
	}
	var extensionPointers []uintptr
	var extensionBuffers [][]byte
	if enableSwapchain {
		extensionPointers, extensionBuffers = cStrings([]string{swapchainExtensionName})
	}
	info := deviceCreateInfo{
		SType:                   structureTypeDeviceCreateInfo,
		PQueueCreateInfos:       uintptr(unsafe.Pointer(&queueInfo)),
		QueueCreateInfoCount:    1,
		PpEnabledExtensionNames: slicePtr(extensionPointers),
		EnabledExtensionCount:   uint32(len(extensionPointers)),
	}
	if err := resultError("vkCreateDevice", a.createDevice(d.physical, &info, 0, &d.logical)); err != nil {
		runtime.KeepAlive(priorities)
		runtime.KeepAlive(extensionPointers)
		runtime.KeepAlive(extensionBuffers)
		return err
	}
	runtime.KeepAlive(priorities)
	runtime.KeepAlive(extensionPointers)
	runtime.KeepAlive(extensionBuffers)
	a.getDeviceQueue(d.logical, d.queueFamily, 0, &d.queue)
	return nil
}

const swapchainExtensionName = "VK_KHR_swapchain"

// memoryTypeIndex finds a memory type present in requirement mask that carries all of the
// wanted property flags.
func (d *device) memoryTypeIndex(mask uint32, wanted uint32) (uint32, error) {
	count := min(int(d.memory.MemoryTypeCount), int(maxMemoryTypes))
	for i := range count {
		entry := d.memory.MemoryTypes[i]
		if mask&(1<<i) != 0 && entry.PropertyFlags&wanted == wanted {
			return uint32(i), nil
		}
	}
	return 0, fmt.Errorf("vulkan: no memory type satisfies flags 0x%x", wanted)
}

// memoryTypeIndexPreferring tries each wanted flag set in order and returns the first match
// along with the properties it found. Host-visible allocations use this to take a coherent
// heap when one exists and fall back to a non-coherent one rather than failing.
func (d *device) memoryTypeIndexPreferring(mask uint32, preferences ...uint32) (uint32, memoryType, error) {
	for _, wanted := range preferences {
		index, err := d.memoryTypeIndex(mask, wanted)
		if err == nil {
			return index, d.memory.MemoryTypes[index], nil
		}
	}
	return 0, memoryType{}, fmt.Errorf("vulkan: no memory type satisfies any of %v", preferences)
}

// coherent reports whether mapped memory of this type reaches the device without an explicit
// flush.
func (m memoryType) coherent() bool {
	return m.PropertyFlags&memoryPropertyHostCoherentBit != 0
}

// checkLimits fails fast when a device cannot host the driver's fixed buffer layout or a
// sane atlas, turning a would-be silent corruption into a clear startup error.
func (d *device) checkLimits() error {
	limits := d.properties.Limits
	if limits.MaxBoundDescriptorSets < 1 {
		return errors.New("vulkan: device allows no bound descriptor sets")
	}
	if limits.MinUniformBufferOffsetAlignment == 0 ||
		limits.MinUniformBufferOffsetAlignment&(limits.MinUniformBufferOffsetAlignment-1) != 0 ||
		limits.MinUniformBufferOffsetAlignment > instanceOffset {
		return fmt.Errorf("vulkan: uniform offset alignment %d incompatible with the %d-byte instance offset",
			limits.MinUniformBufferOffsetAlignment, instanceOffset)
	}
	if limits.MinStorageBufferOffsetAlignment == 0 ||
		limits.MinStorageBufferOffsetAlignment&(limits.MinStorageBufferOffsetAlignment-1) != 0 ||
		limits.MinStorageBufferOffsetAlignment > instanceOffset {
		return fmt.Errorf("vulkan: storage offset alignment %d incompatible with the %d-byte instance offset",
			limits.MinStorageBufferOffsetAlignment, instanceOffset)
	}
	if limits.MaxImageDimension2D < minAtlasPage {
		return fmt.Errorf("vulkan: maximum 2D image dimension %d is below the %d required",
			limits.MaxImageDimension2D, minAtlasPage)
	}
	if limits.MaxMemoryAllocationCount < 16 {
		return fmt.Errorf("vulkan: device allows only %d memory allocations", limits.MaxMemoryAllocationCount)
	}
	return nil
}
