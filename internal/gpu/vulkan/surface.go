//go:build (darwin || linux) && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

package vulkan

import (
	"errors"
	"fmt"
	"math/bits"
	"runtime"
	"slices"
	"unsafe"

	"github.com/masterkeysrd/kite/gfx/backend"
)

// surfaceExtensionName is the instance extension that provides surface creation. It is
// supplied by whichever port owns the window system, so this package never links against
// X11 or Wayland itself.
const surfaceExtensionName = "VK_KHR_surface"

// SurfaceDesc describes a window-system presentation surface. An outer port can supply either
// an already-created Handle or a Create callback that builds VkSurfaceKHR once the driver
// has created VkInstance.
type SurfaceDesc struct {
	// Handle is the VkSurfaceKHR created by the port, or 0 when Create builds it after
	// vkCreateInstance.
	Handle uintptr
	// InstanceExtension is the extension that creates the surface, for example
	// VK_EXT_metal_surface or VK_KHR_xlib_surface. VK_KHR_surface is added automatically.
	InstanceExtension string
	// Create builds the VkSurfaceKHR once the driver has created VkInstance.
	// resolve looks up an instance entry point via vkGetInstanceProcAddr.
	Create func(instance uintptr, resolve func(name string) uintptr) (uintptr, error)
	// Transparent requests a premultiplied/translucent swapchain composite alpha
	// mode so OS backdrops (such as KDE Wayland blur) show through transparent pixels.
	Transparent bool
}

// Extensions returns the instance extensions a driver presenting to this surface needs.
func (s SurfaceDesc) Extensions() []string {
	names := []string{surfaceExtensionName}
	if s.InstanceExtension != "" && s.InstanceExtension != surfaceExtensionName {
		names = append(names, s.InstanceExtension)
	}
	return names
}

// swapchainImage is one acquired colour target.
type swapchainImage struct {
	image       uintptr
	view        uintptr
	framebuffer uintptr
}

// swapchain owns the presentation images, the render pass they share, and the semaphores
// that order acquire, render and present. Because at most one frame is ever in flight, a
// single acquire semaphore and a single render-done semaphore suffice.
type swapchain struct {
	handle         uintptr
	format         uint32
	compositeAlpha uint32
	width          uint32
	height         uint32
	renderPass     uintptr
	images         []swapchainImage
	// acquired is signalled by acquireNextImage; the render submission waits on it.
	acquired uintptr
	// rendered is signalled by the render submission; present waits on it.
	rendered   uintptr
	current    uint32
	hasCurrent bool
}

// swapchainState reports whether an acquire or present completed cleanly or needs a
// swapchain rebuild.
type swapchainState uint8

const (
	swapchainReady swapchainState = iota
	swapchainSuboptimal
	swapchainOutOfDate
)

// newSwapchain creates a swapchain for a surface at a pixel extent. The caller must have
// enabled VK_KHR_swapchain on the logical device.
func newSwapchain(a *api, d *device, surface SurfaceDesc, width, height uint32, oldSwapchain uintptr) (*swapchain, error) {
	if a.createSwapchainKHRProc == 0 || a.acquireNextImageKHRProc == 0 || a.queuePresentKHRProc == 0 {
		return nil, errors.New("vulkan: swapchain entry points unavailable (VK_KHR_swapchain not enabled)")
	}
	if surface.Handle == 0 {
		return nil, errors.New("vulkan: nil surface handle")
	}
	if width == 0 || height == 0 {
		return nil, fmt.Errorf("vulkan: invalid swapchain extent %dx%d", width, height)
	}

	format, colorSpace, err := pickSurfaceFormat(a, d, surface.Handle)
	if err != nil {
		return nil, err
	}
	capabilities, err := surfaceCapabilities(a, d, surface.Handle)
	if err != nil {
		return nil, err
	}
	extent := resolveSurfaceExtent(width, height, capabilities)
	if err := clampToCapabilities(&extent, capabilities); err != nil {
		return nil, err
	}

	imageCount := preferredSwapchainImageCount(capabilities.MinImageCount, capabilities.MaxImageCount)
	preTransform := capabilities.CurrentTransform
	if capabilities.SupportedTransforms&surfaceTransformIdentityBitKhr != 0 {
		preTransform = surfaceTransformIdentityBitKhr
	}

	presentMode := pickPresentMode(a, d, surface.Handle)
	compositeAlpha := pickCompositeAlpha(capabilities.SupportedCompositeAlpha, surface.Transparent)
	info := swapchainCreateInfoKHR{
		SType:            structureTypeSwapchainCreateInfoKhr,
		Surface:          surface.Handle,
		MinImageCount:    imageCount,
		ImageFormat:      format,
		ImageColorSpace:  colorSpace,
		ImageExtent:      extent,
		ImageArrayLayers: 1,
		ImageUsage:       imageUsageColorAttachmentBit,
		ImageSharingMode: sharingModeExclusive,
		PreTransform:     preTransform,
		CompositeAlpha:   compositeAlpha,
		PresentMode:      presentMode,
		Clipped:          vkTrue,
		OldSwapchain:     oldSwapchain,
	}
	var handle uintptr
	if err := resultError("vkCreateSwapchainKHR",
		a.createSwapchainKHR(d.logical, &info, 0, &handle)); err != nil {
		return nil, err
	}
	runtime.KeepAlive(info)

	s := &swapchain{handle: handle, format: format, compositeAlpha: compositeAlpha, width: extent.Width, height: extent.Height}
	if s.renderPass, err = d.renderPass(a, format, imageLayoutPresentSrcKhr); err != nil {
		s.destroy(a, d)
		return nil, err
	}
	if err := s.createImages(a, d); err != nil {
		s.destroy(a, d)
		return nil, err
	}
	if err := s.createSemaphores(a, d); err != nil {
		s.destroy(a, d)
		return nil, err
	}
	return s, nil
}

// createImages queries the swapchain images and wraps each in an image view and framebuffer.
func (s *swapchain) createImages(a *api, d *device) error {
	var count uint32
	if err := resultError("vkGetSwapchainImagesKHR",
		a.getSwapchainImagesKHR(d.logical, s.handle, &count, nil)); err != nil {
		return err
	}
	if count == 0 {
		return errors.New("vulkan: swapchain reported no images")
	}
	images := make([]uintptr, count)
	if err := resultError("vkGetSwapchainImagesKHR",
		a.getSwapchainImagesKHR(d.logical, s.handle, &count, sliceData(images))); err != nil {
		return err
	}
	for _, image := range images[:count] {
		view, err := createImageView(a, d, image, s.format)
		if err != nil {
			return err
		}
		framebuffer, err := d.framebuffer(a, s.renderPass, view, s.width, s.height)
		if err != nil {
			a.destroyImageView(d.logical, view, 0)
			return err
		}
		s.images = append(s.images, swapchainImage{image: image, view: view, framebuffer: framebuffer})
	}
	return nil
}

// createSemaphores allocates the two semaphores that order one frame: the render submission
// waits for acquire to signal the first, and presentation waits for the second, which the
// render submission signals.
func (s *swapchain) createSemaphores(a *api, d *device) error {
	info := semaphoreCreateInfo{SType: structureTypeSemaphoreCreateInfo}
	if err := resultError("vkCreateSemaphore",
		a.createSemaphore(d.logical, &info, 0, &s.acquired)); err != nil {
		return err
	}
	if err := resultError("vkCreateSemaphore",
		a.createSemaphore(d.logical, &info, 0, &s.rendered)); err != nil {
		return err
	}
	runtime.KeepAlive(info)
	return nil
}

// acquire waits for the next image and records its index. noTimeout is used because the
// driver never has more than one frame in flight.
func (s *swapchain) acquire(a *api, d *device) (swapchainState, error) {
	result := a.acquireNextImageKHR(d.logical, s.handle, noTimeout, s.acquired, 0, &s.current)
	switch result {
	case success:
		s.hasCurrent = true
		return swapchainReady, nil
	case suboptimalKhr:
		s.hasCurrent = true
		return swapchainSuboptimal, nil
	case errorOutOfDateKhr:
		s.hasCurrent = false
		return swapchainOutOfDate, nil
	default:
		s.hasCurrent = false
		return swapchainReady, resultError("vkAcquireNextImageKHR", result)
	}
}

// present submits the rendered image to the surface.
func (s *swapchain) present(a *api, d *device) (swapchainState, error) {
	if !s.hasCurrent {
		return swapchainReady, nil
	}
	swapchains := [1]uintptr{s.handle}
	indices := [1]uint32{s.current}
	waits := [1]uintptr{s.rendered}
	info := presentInfoKHR{
		SType:              structureTypePresentInfoKhr,
		WaitSemaphoreCount: 1,
		PWaitSemaphores:    uintptr(unsafe.Pointer(&waits[0])),
		SwapchainCount:     1,
		PSwapchains:        uintptr(unsafe.Pointer(&swapchains[0])),
		PImageIndices:      uintptr(unsafe.Pointer(&indices[0])),
	}
	result := a.queuePresentKHR(d.queue, &info)
	runtime.KeepAlive(swapchains)
	runtime.KeepAlive(indices)
	runtime.KeepAlive(waits)
	runtime.KeepAlive(info)
	s.hasCurrent = false
	return presentResult(result)
}

func presentResult(result vkResult) (swapchainState, error) {
	switch result {
	case success:
		return swapchainReady, nil
	case suboptimalKhr:
		return swapchainSuboptimal, nil
	case errorOutOfDateKhr:
		return swapchainOutOfDate, backend.ErrFrameNotShown
	default:
		return swapchainReady, resultError("vkQueuePresentKHR", result)
	}
}

// destroy releases the swapchain and everything derived from it. Framebuffers and image
// views reference swapchain-owned images, so they must be destroyed before vkDestroySwapchainKHR.
func (s *swapchain) destroy(a *api, d *device) {
	if s == nil || a == nil || d == nil || d.logical == 0 {
		return
	}
	for _, image := range s.images {
		if image.framebuffer != 0 {
			a.destroyFramebuffer(d.logical, image.framebuffer, 0)
		}
		if image.view != 0 {
			a.destroyImageView(d.logical, image.view, 0)
		}
	}
	s.images = nil
	if s.handle != 0 && a.destroySwapchainKHRProc != 0 {
		a.destroySwapchainKHR(d.logical, s.handle, 0)
		s.handle = 0
	}
	for _, name := range []*uintptr{&s.acquired, &s.rendered} {
		if *name != 0 {
			a.destroySemaphore(d.logical, *name, 0)
			*name = 0
		}
	}
	if s.renderPass != 0 {
		a.destroyRenderPass(d.logical, s.renderPass, 0)
		s.renderPass = 0
	}
	s.hasCurrent = false
	s.current = 0
}

// preferredSwapchainImageCount requests at least MinImageCount+1 images (minimum 3) so
// presentation stays non-blocking, clamped to MaxImageCount when bounded and never below
// MinImageCount.
func preferredSwapchainImageCount(minImages, maxImages uint32) uint32 {
	count := max(minImages+1, minImages)
	count = max(count, 3)
	if maxImages > 0 && count > maxImages {
		count = maxImages
	}
	if count < minImages {
		count = minImages
	}
	return count
}

// pickSurfaceFormat prefers an unorm RGBA/BGRA format over a signed or floating-point one,
// because the shaders emit 8-bit-precision premultiplied colour.
func pickSurfaceFormat(a *api, d *device, surface uintptr) (uint32, uint32, error) {
	if a.getPhysicalDeviceSurfaceFormatsKHRProc == 0 {
		return 0, 0, errors.New("vulkan: surface format query unavailable")
	}
	var count uint32
	if err := resultError("vkGetPhysicalDeviceSurfaceFormatsKHR",
		a.getPhysicalDeviceSurfaceFormatsKHR(d.physical, surface, &count, nil)); err != nil {
		return 0, 0, err
	}
	if count == 0 {
		return 0, 0, errors.New("vulkan: surface supports no formats")
	}
	formats := make([]surfaceFormatKHR, count)
	if err := resultError("vkGetPhysicalDeviceSurfaceFormatsKHR",
		a.getPhysicalDeviceSurfaceFormatsKHR(d.physical, surface, &count, sliceData(formats))); err != nil {
		return 0, 0, err
	}
	return preferredSwapchainFormat(formats, count)
}

// preferredSwapchainFormat picks the first format the driver can render into without a
// conversion, defaulting to whatever the surface listed first.
func preferredSwapchainFormat(formats []surfaceFormatKHR, count uint32) (uint32, uint32, error) {
	if count == 0 {
		return 0, 0, errors.New("vulkan: surface supports no formats")
	}
	if count == 1 && formats[0].Format == formatUndefined {
		return formatB8G8R8A8Unorm, colorSpaceSrgbNonlinearKhr, nil
	}
	wanted := []uint32{formatB8G8R8A8Unorm, formatR8G8B8A8Unorm}
	for _, candidate := range wanted {
		for _, format := range formats[:count] {
			if format.Format == candidate && format.ColorSpace == colorSpaceSrgbNonlinearKhr {
				return format.Format, format.ColorSpace, nil
			}
		}
	}
	for _, candidate := range wanted {
		for _, format := range formats[:count] {
			if format.Format == candidate {
				return format.Format, format.ColorSpace, nil
			}
		}
	}
	return formats[0].Format, formats[0].ColorSpace, nil
}

// resolveSurfaceExtent chooses the swapchain pixel extent from the surface capabilities. Per
// the Vulkan spec, 0xFFFFFFFF in currentExtent means the surface size is determined by the
// swapchain extent; MoltenVK also reports (0, 0) for an unattached CAMetalLayer with empty
// bounds. Any other extent is dictated by the surface itself.
func resolveSurfaceExtent(width, height uint32, capabilities surfaceCapabilitiesKHR) extent2D {
	const undefinedExtent = ^uint32(0)
	cw, ch := capabilities.CurrentExtent.Width, capabilities.CurrentExtent.Height
	if cw != 0 && ch != 0 && cw != undefinedExtent && ch != undefinedExtent {
		return capabilities.CurrentExtent
	}
	return extent2D{Width: width, Height: height}
}

// pickCompositeAlpha selects a supported composite alpha mode from the surface capabilities.
// When transparent is true it prefers premultiplied/postmultiplied/inherit alpha before opaque
// so translucent compositor backdrops show through; otherwise it prefers opaque first.
func pickCompositeAlpha(supported uint32, transparent bool) uint32 {
	order := [...]uint32{
		compositeAlphaOpaqueBitKhr,
		compositeAlphaPreMultipliedBitKhr,
		compositeAlphaPostMultipliedBitKhr,
		compositeAlphaInheritBitKhr,
	}
	if transparent {
		order = [...]uint32{
			compositeAlphaPreMultipliedBitKhr,
			compositeAlphaPostMultipliedBitKhr,
			compositeAlphaInheritBitKhr,
			compositeAlphaOpaqueBitKhr,
		}
	}
	for _, candidate := range order {
		if supported&candidate != 0 {
			return candidate
		}
	}
	if supported != 0 {
		return 1 << bits.TrailingZeros32(supported)
	}
	return compositeAlphaOpaqueBitKhr
}

// surfaceCapabilities reads the surface's size constraints.
func surfaceCapabilities(a *api, d *device, surface uintptr) (surfaceCapabilitiesKHR, error) {
	if a.getPhysicalDeviceSurfaceCapabilitiesKHRProc == 0 {
		return surfaceCapabilitiesKHR{}, errors.New("vulkan: surface capability query unavailable")
	}
	var capabilities surfaceCapabilitiesKHR
	if err := resultError("vkGetPhysicalDeviceSurfaceCapabilitiesKHR",
		a.getPhysicalDeviceSurfaceCapabilitiesKHR(d.physical, surface, &capabilities)); err != nil {
		return surfaceCapabilitiesKHR{}, err
	}
	return capabilities, nil
}

// clampToCapabilities moves the requested extent into the surface's allowed range, so a
// resize during window animation reports a working swapchain instead of a creation failure.
func clampToCapabilities(extent *extent2D, capabilities surfaceCapabilitiesKHR) error {
	if capabilities.MaxImageExtent.Width == 0 || capabilities.MaxImageExtent.Height == 0 {
		return errors.New("vulkan: surface reports a zero maximum extent")
	}
	extent.Width = min(max(extent.Width, capabilities.MinImageExtent.Width),
		capabilities.MaxImageExtent.Width)
	extent.Height = min(max(extent.Height, capabilities.MinImageExtent.Height),
		capabilities.MaxImageExtent.Height)
	if extent.Width == 0 || extent.Height == 0 {
		return errors.New("vulkan: surface extent collapsed to zero")
	}
	return nil
}

// pickPresentMode prefers mailbox (lowest latency, no tearing) and always falls back to FIFO,
// which the spec guarantees every implementation supports.
func pickPresentMode(a *api, d *device, surface uintptr) uint32 {
	if a.getPhysicalDeviceSurfacePresentModesKHRProc == 0 {
		return presentModeFifoKhr
	}
	var count uint32
	if a.getPhysicalDeviceSurfacePresentModesKHR(d.physical, surface, &count, nil) != success || count == 0 {
		return presentModeFifoKhr
	}
	modes := make([]uint32, count)
	if a.getPhysicalDeviceSurfacePresentModesKHR(d.physical, surface, &count, sliceData(modes)) != success {
		return presentModeFifoKhr
	}
	for _, preferred := range []uint32{presentModeMailboxKhr, presentModeFifoKhr} {
		if slices.Contains(modes[:count], preferred) {
			return preferred
		}
	}
	return presentModeFifoKhr
}
