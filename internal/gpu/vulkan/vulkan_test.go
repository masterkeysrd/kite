//go:build (darwin || linux) && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

package vulkan

import (
	"bytes"
	"errors"
	"testing"

	"github.com/masterkeysrd/kite/gfx/backend"

	"github.com/ebitengine/purego"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/internal/gpu"
	"github.com/masterkeysrd/kite/internal/gpu/gputest"
)

var (
	bounds     = gputest.Rect
	mixedScene = gputest.MixedScene
)

func paintCanvas(s *backend.DisplayList, c backend.Color) {
	size, _ := s.Viewport()
	s.DrawRect(backend.Rect{Bounds: geom.Rect{Size: size}, Background: c})
}

// openDriver creates a Vulkan driver or skips the test when no Vulkan device is reachable.
func openDriver(t testing.TB) *Driver {
	t.Helper()
	drv, err := NewDriver()
	if err != nil {
		if IsUnavailable(err) {
			t.Skipf("Vulkan unavailable: %v", err)
		}
		t.Fatalf("create Vulkan driver: %v", err)
	}
	t.Cleanup(func() {
		if err := drv.Close(); err != nil {
			t.Errorf("close driver: %v", err)
		}
	})
	return drv
}

// openOffscreen builds a Driver and an offscreen Surface or skips the test when no Vulkan
// device is reachable, which is the normal state on a machine without a loader or GPU.
func openOffscreen(t testing.TB, width, height int, scale float32) (*Driver, *Surface) {
	t.Helper()
	drv := openDriver(t)
	surf, err := drv.NewOffscreenSurface(width, height, scale)
	if err != nil {
		t.Fatalf("create offscreen surface: %v", err)
	}
	t.Cleanup(func() {
		if err := surf.Close(); err != nil {
			t.Errorf("close surface: %v", err)
		}
	})
	return drv, surf
}

// atlasUploads are the 1x1 white pages the benchmark's mixed scene samples.
func atlasUploads() []backend.TextureUpload {
	uploads := []backend.TextureUpload{
		{Page: 2, Format: backend.FormatR8, Pixels: []byte{255}},
		{Page: 3, Format: backend.FormatR8, Pixels: []byte{255}},
		{Page: 3, Format: backend.FormatRGBA8, Pixels: []byte{255, 255, 255, 255}},
	}
	for i := range uploads {
		uploads[i].PageWidth, uploads[i].PageHeight = 1, 1
		uploads[i].Width, uploads[i].Height = 1, 1
	}
	return uploads
}

func TestOffscreenScene(t *testing.T) {
	const width, height = 128, 128
	drv, surf := openOffscreen(t, width, height, 2)

	atlas := gpu.NewAtlas(16)
	glyph, err := atlas.Insert(gpu.GlyphAtlasKey(1, 2, 3), backend.FormatR8, 2, 2, bytes.Repeat([]byte{128}, 4))
	if err != nil {
		t.Fatal(err)
	}
	image, err := atlas.Insert(gpu.ImageAtlasKey(1), backend.FormatRGBA8, 2, 2,
		bytes.Repeat([]byte{190, 120, 60, 255}, 4))
	if err != nil {
		t.Fatal(err)
	}
	if err := drv.UploadAtlas(atlas.DrainUploads()); err != nil {
		t.Fatal(err)
	}

	s := backend.NewDisplayList()
	s.SetViewport(geom.Size{Width: 64, Height: 64}, 2)
	paintCanvas(s, backend.RGBA8(20, 40, 60, 255))
	box := bounds(6, 6, 20, 18)
	white := backend.RGBA8(255, 255, 255, 255)
	s.DrawShadow(backend.Shadow{
		Bounds: box, Offset: geom.Point{X: 3, Y: 3}, BlurRadius: 2, SpreadRadius: 1,
		CornerRadii: backend.UniformRadii(3), Color: backend.RGBA8(0, 0, 0, 255),
	})
	s.DrawRect(backend.Rect{
		Bounds: box, Background: backend.RGBA8(30, 210, 90, 255), BorderColor: white,
		BorderWidths: backend.UniformBorder(2), CornerRadii: backend.UniformRadii(3),
	})
	s.Clip(bounds(40, 6, 12, 12), backend.UniformRadii(4)).
		DrawRect(backend.Rect{Bounds: bounds(32, 0, 30, 30), Background: white})
	s.DrawGlyphs(backend.Glyph{Bounds: bounds(6, 40, 12, 12), Region: glyph, Color: white})
	s.DrawImage(backend.Image{Bounds: bounds(32, 40, 12, 12), Region: image, Tint: white})
	if err := gputest.DrawAndPresent(surf, s); err != nil {
		t.Fatal(err)
	}

	pixels := make([]byte, width*height*4)
	if err := surf.ReadRGBA(pixels); err != nil {
		t.Fatal(err)
	}
	// The same samples internal/gpu/metal asserts on, so both backends are held to one
	// definition of a correct frame.
	for _, p := range []struct {
		name   string
		x, y   int
		rgba   [4]byte
		tolers int
	}{
		{"clear", 1, 1, [4]byte{20, 40, 60, 255}, 0},
		{"fill", 30, 30, [4]byte{30, 210, 90, 255}, 0},
		{"border", 14, 30, [4]byte{255, 255, 255, 255}, 0},
		{"outside clip", 76, 20, [4]byte{20, 40, 60, 255}, 0},
		{"clip corner", 80, 12, [4]byte{20, 40, 60, 255}, 1},
		{"inside clip", 90, 20, [4]byte{255, 255, 255, 255}, 0},
		{"glyph", 20, 90, [4]byte{161, 169, 177, 255}, 1},
		{"image", 74, 90, [4]byte{190, 120, 60, 255}, 0},
	} {
		off := (p.y*width + p.x) * 4
		got := [4]byte(pixels[off : off+4])
		if !near(got, p.rgba, p.tolers) {
			t.Errorf("%s (%d,%d): got %v, want %v (tolerance %d)", p.name, p.x, p.y, got, p.rgba, p.tolers)
		}
	}
	tail := (30*width + 58) * 4
	if red := pixels[tail]; red < 4 || red > 6 {
		t.Errorf("shadow at 0.75 sigma inside the projected edge: red = %d, want 5 ± 1", red)
	}
}

func TestDriverMultipleOffscreenSurfaces(t *testing.T) {
	drv, err := NewDriver()
	if IsUnavailable(err) {
		t.Skipf("Vulkan unavailable: %v", err)
	}
	if err != nil {
		t.Fatalf("NewDriver: %v", err)
	}
	defer func() {
		if err := drv.Close(); err != nil {
			t.Errorf("drv.Close: %v", err)
		}
	}()

	surf1, err := drv.NewOffscreenSurface(64, 64, 1)
	if err != nil {
		t.Fatalf("NewOffscreenSurface(1): %v", err)
	}
	surf2, err := drv.NewOffscreenSurface(96, 64, 1)
	if err != nil {
		_ = surf1.Close()
		t.Fatalf("NewOffscreenSurface(2): %v", err)
	}

	// Upload atlas once to the shared Driver; both surfaces sample from it.
	atlas := gpu.NewAtlas(16)
	imgRegion, err := atlas.Insert(gpu.ImageAtlasKey(7), backend.FormatRGBA8, 2, 2,
		bytes.Repeat([]byte{40, 160, 220, 255}, 4))
	if err != nil {
		t.Fatal(err)
	}
	if err := drv.UploadAtlas(atlas.DrainUploads()); err != nil {
		t.Fatalf("UploadAtlas: %v", err)
	}

	white := backend.RGBA8(255, 255, 255, 255)
	s1 := backend.NewDisplayList()
	s1.SetViewport(geom.Size{Width: 64, Height: 64}, 1)
	paintCanvas(s1, backend.RGBA8(10, 20, 30, 255))
	s1.DrawImage(backend.Image{Bounds: bounds(8, 8, 16, 16), Region: imgRegion, Tint: white})
	if err := gputest.DrawAndPresent(surf1, s1); err != nil {
		t.Fatalf("surf1.Render: %v", err)
	}
	px1 := make([]byte, 64*64*4)
	if err := surf1.ReadRGBA(px1); err != nil {
		t.Fatalf("surf1.ReadRGBA: %v", err)
	}
	got1 := [4]byte(px1[(16*64+16)*4 : (16*64+16)*4+4])
	if got1 != [4]byte{40, 160, 220, 255} {
		t.Fatalf("surf1 sampled pixel = %v, want [40 160 220 255]", got1)
	}

	// Closing surf1 must not disturb the Driver or surf2.
	if err := surf1.Close(); err != nil {
		t.Fatalf("surf1.Close: %v", err)
	}

	s2 := backend.NewDisplayList()
	s2.SetViewport(geom.Size{Width: 96, Height: 64}, 1)
	paintCanvas(s2, backend.RGBA8(50, 60, 70, 255))
	s2.DrawImage(backend.Image{Bounds: bounds(20, 12, 16, 16), Region: imgRegion, Tint: white})
	if err := gputest.DrawAndPresent(surf2, s2); err != nil {
		t.Fatalf("surf2.Render after surf1.Close: %v", err)
	}
	px2 := make([]byte, 96*64*4)
	if err := surf2.ReadRGBA(px2); err != nil {
		t.Fatalf("surf2.ReadRGBA: %v", err)
	}
	gotClear := [4]byte(px2[(2*96+2)*4 : (2*96+2)*4+4])
	if gotClear != [4]byte{50, 60, 70, 255} {
		t.Fatalf("surf2 clear pixel = %v, want [50 60 70 255]", gotClear)
	}
	got2 := [4]byte(px2[(20*96+28)*4 : (20*96+28)*4+4])
	if got2 != [4]byte{40, 160, 220, 255} {
		t.Fatalf("surf2 sampled pixel = %v, want [40 160 220 255]", got2)
	}

	if err := surf2.Close(); err != nil {
		t.Fatalf("surf2.Close: %v", err)
	}
}

// near compares RGBA bytes component-wise within a tolerance.
func near(got, want [4]byte, tolerance int) bool {
	for i := range got {
		diff := int(got[i]) - int(want[i])
		if diff < 0 {
			diff = -diff
		}
		if diff > tolerance {
			return false
		}
	}
	return true
}

func TestResizeRebuildsTarget(t *testing.T) {
	_, surf := openOffscreen(t, 64, 48, 1)
	if err := surf.Resize(96, 72, 2); err != nil {
		t.Fatal(err)
	}
	if surf.width != 96 || surf.height != 72 {
		t.Fatalf("extent %dx%d, want 96x72", surf.width, surf.height)
	}
	if surf.target == nil || surf.target.framebuffer == 0 {
		t.Fatal("resize did not rebuild the offscreen target")
	}
	// The scene viewport is smaller than the target, which is legal: the pass covers the
	// whole image while the viewport maps logical space onto it.
	s := backend.NewDisplayList()
	s.SetViewport(geom.Size{Width: 48, Height: 36}, 2)
	paintCanvas(s, backend.RGBA8(1, 2, 3, 255))
	if err := gputest.DrawAndPresent(surf, s); err != nil {
		t.Fatal(err)
	}
	pixels := make([]byte, 96*72*4)
	if err := surf.ReadRGBA(pixels); err != nil {
		t.Fatal(err)
	}
	if got := [4]byte(pixels[(10*96+10)*4 : (10*96+10)*4+4]); got != [4]byte{1, 2, 3, 255} {
		t.Errorf("cleared pixel = %v, want [1 2 3 255]", got)
	}
}

func TestDriverRejectsBadInput(t *testing.T) {
	drv, surf := openOffscreen(t, 32, 32, 1)

	for _, dims := range [][3]any{{0, 32, float32(1)}, {32, -1, float32(1)}, {32, 32, float32(0)}, {32, 32, float32(-2)}} {
		if err := surf.Resize(dims[0].(int), dims[1].(int), dims[2].(float32)); err == nil {
			t.Errorf("Resize(%v, %v, %v) accepted", dims[0], dims[1], dims[2])
		}
		if _, err := drv.NewOffscreenSurface(dims[0].(int), dims[1].(int), dims[2].(float32)); err == nil {
			t.Errorf("NewOffscreenSurface(%v, %v, %v) accepted", dims[0], dims[1], dims[2])
		}
	}
	if err := gputest.DrawAndPresent(surf, nil); err == nil {
		t.Error("Render(nil) accepted")
	}
	bad := backend.TextureUpload{Page: 1, Format: backend.FormatR8, PageWidth: 4, PageHeight: 4,
		X: 3, Width: 4, Height: 1, Pixels: []byte{1, 2, 3, 4}}
	if err := drv.UploadAtlas([]backend.TextureUpload{bad}); !errors.Is(err, errInvalidAtlasUpload) {
		t.Errorf("UploadAtlas overflow = %v, want %v", err, errInvalidAtlasUpload)
	}
	// A textured batch whose page was never uploaded must be reported, not drawn black.
	s := backend.NewDisplayList()
	s.SetViewport(geom.Size{Width: 16, Height: 16}, 1)
	s.DrawImage(backend.Image{Bounds: bounds(0, 0, 8, 8),
		Region: backend.TextureRegion{Format: backend.FormatRGBA8, Page: 77}})
	if err := gputest.DrawAndPresent(surf, s); err == nil {
		t.Error("Render with an unuploaded atlas page accepted")
	}
}

func TestClosedDriverAndSurfaceRejectWork(t *testing.T) {
	drv, err := NewDriver()
	if IsUnavailable(err) {
		t.Skipf("Vulkan unavailable: %v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	surf, err := drv.NewOffscreenSurface(32, 32, 1)
	if err != nil {
		_ = drv.Close()
		t.Fatal(err)
	}
	if err := surf.Close(); err != nil {
		t.Fatal(err)
	}
	if err := surf.Close(); err != nil {
		t.Errorf("second surf.Close: %v", err)
	}
	if err := gputest.DrawAndPresent(surf, backend.NewDisplayList()); !errors.Is(err, errClosed) {
		t.Errorf("surf.Render after Close = %v, want %v", err, errClosed)
	}
	if err := surf.ReadRGBA(make([]byte, 32*32*4)); !errors.Is(err, errClosed) {
		t.Errorf("surf.ReadRGBA after Close = %v, want %v", err, errClosed)
	}

	if err := drv.Close(); err != nil {
		t.Fatal(err)
	}
	if err := drv.Close(); err != nil {
		t.Errorf("second drv.Close: %v", err)
	}
	if err := drv.UploadAtlas(atlasUploads()); !errors.Is(err, errClosed) {
		t.Errorf("UploadAtlas after Close = %v, want %v", err, errClosed)
	}
	if _, err := drv.NewOffscreenSurface(16, 16, 1); !errors.Is(err, errClosed) {
		t.Errorf("NewOffscreenSurface after Close = %v, want %v", err, errClosed)
	}
}

func TestReadRGBARequiresOffscreen(t *testing.T) {
	_, surf := openOffscreen(t, 16, 16, 1)
	if err := surf.ReadRGBA(make([]byte, 3)); !errors.Is(err, errShortReadback) {
		t.Errorf("short destination = %v, want %v", err, errShortReadback)
	}
}

func TestSurfaceRequiresHandle(t *testing.T) {
	if _, err := NewSurfaceDriver(SurfaceDesc{}); err == nil {
		t.Fatal("nil surface accepted by NewSurfaceDriver")
	}
	var drv Driver
	if _, err := drv.NewSurface(SurfaceDesc{}, 16, 16, 1); err == nil {
		t.Fatal("nil surface accepted by NewSurface")
	}
	if _, err := drv.NewSurface(SurfaceDesc{Handle: 1}, -1, 16, 1); err == nil {
		t.Fatal("negative width accepted")
	}
	if _, err := drv.NewSurface(SurfaceDesc{Handle: 1}, 16, 16, 0); err == nil {
		t.Fatal("non-positive scale for non-zero surface accepted")
	}
}

func TestPreferredSwapchainImageCount(t *testing.T) {
	cases := []struct {
		name      string
		minImages uint32
		maxImages uint32
		want      uint32
	}{
		{"unbounded min 1 requests 3", 1, 0, 3},
		{"unbounded min 2 requests 3", 2, 0, 3},
		{"unbounded min 3 requests 4", 3, 0, 4},
		{"capped at 2 clamps to 2", 2, 2, 2},
		{"capped at 3 allows 3", 2, 3, 3},
		{"capped at 3 clamps min 3 to 3", 3, 3, 3},
		{"capped at 8 allows min+1", 3, 8, 4},
		{"max below min never drops below min", 4, 2, 4},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := preferredSwapchainImageCount(tc.minImages, tc.maxImages); got != tc.want {
				t.Fatalf("preferredSwapchainImageCount(%d, %d) = %d, want %d",
					tc.minImages, tc.maxImages, got, tc.want)
			}
		})
	}
}

func TestSwapchainDestroyOrder(t *testing.T) {
	var order []string
	record := func(label string) uintptr {
		return purego.NewCallback(func(device, handle, alloc uintptr) {
			order = append(order, label)
		})
	}

	a := &api{
		destroyFramebufferProc:  record("framebuffer"),
		destroyImageViewProc:    record("imageView"),
		destroySwapchainKHRProc: record("swapchain"),
		destroySemaphoreProc:    record("semaphore"),
		destroyRenderPassProc:   record("renderPass"),
	}
	d := &device{logical: 1}
	sc := &swapchain{
		handle:     10,
		renderPass: 20,
		acquired:   30,
		rendered:   31,
		images: []swapchainImage{
			{image: 100, view: 101, framebuffer: 102},
			{image: 200, view: 201, framebuffer: 202},
		},
	}
	sc.destroy(a, d)

	want := []string{
		"framebuffer", "imageView",
		"framebuffer", "imageView",
		"swapchain",
		"semaphore", "semaphore",
		"renderPass",
	}
	if !equalStrings(order, want) {
		t.Fatalf("swapchain.destroy order = %v, want %v", order, want)
	}
	if sc.handle != 0 || sc.renderPass != 0 || sc.acquired != 0 || sc.rendered != 0 || sc.images != nil {
		t.Fatalf("swapchain fields not cleared after destroy: %+v", sc)
	}
}

func TestSurfaceClosePreservesDriverDeviceAndInstance(t *testing.T) {
	var calls []string
	record3 := func(label string) uintptr {
		return purego.NewCallback(func(a, b, c uintptr) {
			calls = append(calls, label)
		})
	}
	record4 := func(label string) uintptr {
		return purego.NewCallback(func(a, b, c, d uintptr) {
			calls = append(calls, label)
		})
	}
	record1OK := func(label string) uintptr {
		return purego.NewCallback(func(a uintptr) uintptr {
			calls = append(calls, label)
			return 0
		})
	}

	drvAPI := &api{
		deviceWaitIdleProc:        record1OK("vkDeviceWaitIdle"),
		queueWaitIdleProc:         record1OK("vkQueueWaitIdle"),
		destroyDeviceProc:         record3("vkDestroyDevice"),
		destroySurfaceKHRProc:     record3("vkDestroySurfaceKHR"),
		destroyDescriptorPoolProc: record3("vkDestroyDescriptorPool"),
		destroyCommandPoolProc:    record3("vkDestroyCommandPool"),
		freeCommandBuffersProc:    record4("vkFreeCommandBuffers"),
		destroyFenceProc:          record3("vkDestroyFence"),
		destroySwapchainKHRProc:   record3("vkDestroySwapchainKHR"),
		destroyFramebufferProc:    record3("vkDestroyFramebuffer"),
		destroyImageViewProc:      record3("vkDestroyImageView"),
		destroySemaphoreProc:      record3("vkDestroySemaphore"),
		destroyRenderPassProc:     record3("vkDestroyRenderPass"),
	}

	drv := &Driver{
		loader: &loader{
			handle: 1,
			destroyInstance: func(instance, alloc uintptr) {
				calls = append(calls, "vkDestroyInstance")
			},
		},
		api:    drvAPI,
		device: &device{instance: 100, logical: 200, queue: 300},
		alloc:  newAllocator(&device{instance: 100, logical: 200}, drvAPI),
		atlas:  newAtlas(nil),
		transferCmd: &commandBuffers{
			pool:   400,
			buffer: 401,
		},
		transferFence: &frameFence{device: 200, handle: 402},
		pipeline: &pipeline{
			graphics: make(map[pipelineKey]uintptr),
			effects:  make(map[uint32]*effectPipelines),
		},
	}

	onCloseCalled := false
	surf := &Surface{
		driver:  drv,
		api:     *drvAPI,
		surface: SurfaceDesc{Handle: 500},
		swapchain: &swapchain{
			handle:     501,
			renderPass: 502,
			acquired:   503,
			rendered:   504,
			images:     []swapchainImage{{image: 505, view: 506, framebuffer: 507}},
		},
		commands:    &commandBuffers{pool: 508, buffer: 509},
		fence:       &frameFence{device: 200, handle: 510},
		descriptors: &descriptors{pool: 511},
		onClose:     func() { onCloseCalled = true },
	}
	surf.alloc = newAllocator(drv.device, &surf.api)

	if err := surf.Close(); err != nil {
		t.Fatalf("surf.Close: %v", err)
	}
	if !onCloseCalled {
		t.Fatal("surf.onClose was not called")
	}
	if drv.device.logical != 200 || drv.device.instance != 100 || drv.closed {
		t.Fatal("surf.Close modified Driver device/instance/closed state")
	}
	for _, c := range calls {
		if c == "vkDestroyDevice" || c == "vkDestroyInstance" || c == "vkDeviceWaitIdle" {
			t.Fatalf("surf.Close unexpectedly called %s", c)
		}
	}

	calls = nil
	if err := drv.Close(); err != nil {
		t.Fatalf("drv.Close: %v", err)
	}
	wantDriver := []string{
		"vkDeviceWaitIdle",
		"vkFreeCommandBuffers",
		"vkDestroyCommandPool",
		"vkDestroyFence",
		"vkDestroyDevice",
		"vkDestroyInstance",
	}
	if !equalStrings(calls, wantDriver) {
		t.Fatalf("drv.Close calls = %v, want %v", calls, wantDriver)
	}
	// Second Close is a no-op and must not call vkDestroyInstance again.
	calls = nil
	if err := drv.Close(); err != nil {
		t.Fatalf("second drv.Close: %v", err)
	}
	if len(calls) != 0 {
		t.Fatalf("second drv.Close made calls: %v", calls)
	}
}

func TestPipelineCachingPerFormatAndBlend(t *testing.T) {
	var created uint64 = 1000
	var destroyed []uintptr
	a := &api{
		createGraphicsPipelinesProc: purego.NewCallback(func(dev, cache uintptr, count uint32, infos, alloc uintptr, out *uintptr) uintptr {
			created++
			*out = uintptr(created)
			return 0
		}),
		destroyPipelineProc: purego.NewCallback(func(dev, gp, alloc uintptr) {
			destroyed = append(destroyed, gp)
		}),
	}
	d := &device{logical: 1}
	p := &pipeline{
		graphics: make(map[pipelineKey]uintptr),
		effects:  make(map[uint32]*effectPipelines),
	}

	gp1, err := p.getOrCreateGraphics(a, d, 10, formatR8G8B8A8Unorm, true)
	if err != nil {
		t.Fatal(err)
	}
	// Compatible render pass (different handle, same format and blend) reuses cached pipeline.
	gp1Reuse, err := p.getOrCreateGraphics(a, d, 11, formatR8G8B8A8Unorm, true)
	if err != nil {
		t.Fatal(err)
	}
	if gp1 != gp1Reuse {
		t.Fatalf("expected cached pipeline %#x, got %#x", gp1, gp1Reuse)
	}
	// Different format or blendEnable gets its own cached pipeline without destroying gp1.
	gp2, err := p.getOrCreateGraphics(a, d, 20, formatB8G8R8A8Unorm, true)
	if err != nil {
		t.Fatal(err)
	}
	gp3, err := p.getOrCreateGraphics(a, d, 20, formatB8G8R8A8Unorm, false)
	if err != nil {
		t.Fatal(err)
	}
	if gp1 == gp2 || gp2 == gp3 || gp1 == gp3 {
		t.Fatalf("distinct keys shared pipeline handles: %#x %#x %#x", gp1, gp2, gp3)
	}
	if len(destroyed) != 0 {
		t.Fatalf("getOrCreateGraphics destroyed pipelines prematurely: %v", destroyed)
	}

	p.destroy(a, d)
	if len(destroyed) != 3 {
		t.Fatalf("pipeline.destroy destroyed %d pipelines, want 3", len(destroyed))
	}
}

func TestResolveSurfaceExtent(t *testing.T) {
	const undef = ^uint32(0)
	got := resolveSurfaceExtent(800, 600, surfaceCapabilitiesKHR{
		CurrentExtent: extent2D{Width: undef, Height: undef},
	})
	if got != (extent2D{Width: 800, Height: 600}) {
		t.Fatalf("undefined currentExtent: got %+v, want 800x600", got)
	}

	got = resolveSurfaceExtent(800, 600, surfaceCapabilitiesKHR{
		CurrentExtent: extent2D{Width: 0, Height: 0},
	})
	if got != (extent2D{Width: 800, Height: 600}) {
		t.Fatalf("zero currentExtent: got %+v, want 800x600", got)
	}

	got = resolveSurfaceExtent(800, 600, surfaceCapabilitiesKHR{
		CurrentExtent: extent2D{Width: 1280, Height: 720},
	})
	if got != (extent2D{Width: 1280, Height: 720}) {
		t.Fatalf("fixed currentExtent: got %+v, want 1280x720", got)
	}
}

func TestPickCompositeAlpha(t *testing.T) {
	cases := []struct {
		name        string
		supported   uint32
		transparent bool
		want        uint32
	}{
		{
			name:        "opaque falls back to pre-multiplied when opaque unsupported",
			supported:   compositeAlphaPreMultipliedBitKhr | compositeAlphaInheritBitKhr,
			transparent: false,
			want:        compositeAlphaPreMultipliedBitKhr,
		},
		{
			name:        "opaque prefers opaque over pre-multiplied",
			supported:   compositeAlphaOpaqueBitKhr | compositeAlphaPreMultipliedBitKhr,
			transparent: false,
			want:        compositeAlphaOpaqueBitKhr,
		},
		{
			name:        "transparent prefers pre-multiplied over opaque",
			supported:   compositeAlphaOpaqueBitKhr | compositeAlphaPreMultipliedBitKhr | compositeAlphaPostMultipliedBitKhr | compositeAlphaInheritBitKhr,
			transparent: true,
			want:        compositeAlphaPreMultipliedBitKhr,
		},
		{
			name:        "transparent falls back to post-multiplied when pre-multiplied unsupported",
			supported:   compositeAlphaOpaqueBitKhr | compositeAlphaPostMultipliedBitKhr | compositeAlphaInheritBitKhr,
			transparent: true,
			want:        compositeAlphaPostMultipliedBitKhr,
		},
		{
			name:        "transparent falls back to inherit when pre/post unsupported",
			supported:   compositeAlphaOpaqueBitKhr | compositeAlphaInheritBitKhr,
			transparent: true,
			want:        compositeAlphaInheritBitKhr,
		},
		{
			name:        "transparent falls back to opaque when only opaque supported",
			supported:   compositeAlphaOpaqueBitKhr,
			transparent: true,
			want:        compositeAlphaOpaqueBitKhr,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := pickCompositeAlpha(tc.supported, tc.transparent); got != tc.want {
				t.Fatalf("pickCompositeAlpha(%#x, %v) = %#x, want %#x", tc.supported, tc.transparent, got, tc.want)
			}
		})
	}
}

func TestPreferredSwapchainFormat(t *testing.T) {
	f, cs, err := preferredSwapchainFormat([]surfaceFormatKHR{{Format: formatUndefined}}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if f != formatB8G8R8A8Unorm || cs != colorSpaceSrgbNonlinearKhr {
		t.Fatalf("undefined fallback: got (%d, %d), want (%d, %d)",
			f, cs, formatB8G8R8A8Unorm, colorSpaceSrgbNonlinearKhr)
	}

	f, cs, err = preferredSwapchainFormat([]surfaceFormatKHR{
		{Format: formatR8G8B8A8Srgb, ColorSpace: 42},
		{Format: formatB8G8R8A8Unorm, ColorSpace: colorSpaceSrgbNonlinearKhr},
	}, 2)
	if err != nil {
		t.Fatal(err)
	}
	if f != formatB8G8R8A8Unorm || cs != colorSpaceSrgbNonlinearKhr {
		t.Fatalf("preferred BGRA8: got (%d, %d)", f, cs)
	}
}

func TestSurfaceExtensions(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   SurfaceDesc
		want []string
	}{
		{"surface only", SurfaceDesc{Handle: 1}, []string{surfaceExtensionName}},
		{"platform extension", SurfaceDesc{Handle: 1, InstanceExtension: "VK_KHR_xlib_surface"},
			[]string{surfaceExtensionName, "VK_KHR_xlib_surface"}},
		{"no duplicate", SurfaceDesc{Handle: 1, InstanceExtension: surfaceExtensionName},
			[]string{surfaceExtensionName}},
	} {
		if got := tc.in.Extensions(); !equalStrings(got, tc.want) {
			t.Errorf("%s: Extensions() = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestPortabilityExtensions(t *testing.T) {
	available := []string{physicalDeviceProperties2Extension, portabilityEnumerationExtension}
	got := withPortabilityExtensions([]string{"VK_KHR_surface"}, available)
	want := []string{"VK_KHR_surface", physicalDeviceProperties2Extension, portabilityEnumerationExtension}
	if !equalStrings(got, want) {
		t.Errorf("withPortabilityExtensions = %v, want %v", got, want)
	}
	// A loader without the extension must not have it requested, or instance creation fails.
	if got := withPortabilityExtensions([]string{"VK_KHR_surface"}, nil); !equalStrings(got, []string{"VK_KHR_surface"}) {
		t.Errorf("without portability available = %v", got)
	}
	// Requesting it twice must not list it twice.
	again := withPortabilityExtensions(want, available)
	if !equalStrings(again, want) {
		t.Errorf("re-applying portability extensions = %v, want %v", again, want)
	}
}

func BenchmarkOffscreenRender(b *testing.B) {
	driver, err := NewDriver()
	if IsUnavailable(err) {
		b.Skipf("Vulkan unavailable: %v", err)
	}
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() {
		if err := driver.Close(); err != nil {
			b.Error(err)
		}
	})
	surface, err := driver.NewOffscreenSurface(200, 160, 2)
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() {
		if err := surface.Close(); err != nil {
			b.Error(err)
		}
	})
	if err := driver.UploadAtlas(atlasUploads()); err != nil {
		b.Fatal(err)
	}
	scene := mixedScene()
	if err := gputest.DrawAndPresent(surface, scene); err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	for b.Loop() {
		if err := gputest.DrawAndPresent(surface, scene); err != nil {
			b.Fatal(err)
		}
	}
}
