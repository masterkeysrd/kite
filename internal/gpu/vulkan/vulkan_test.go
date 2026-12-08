//go:build (darwin || linux) && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

package vulkan

import (
	"bytes"
	"errors"
	"testing"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/internal/gpu"
	"github.com/masterkeysrd/kite/internal/gpu/gputest"
)

var (
	bounds     = gputest.Rect
	mixedScene = gputest.MixedScene
)

// openOffscreen builds an offscreen driver or skips the test when no Vulkan device is
// reachable, which is the normal state on a machine without a loader or GPU.
func openOffscreen(t testing.TB, width, height int, scale float32) *Driver {
	t.Helper()
	driver, err := NewOffscreenDriver(width, height, scale)
	if err != nil {
		if IsUnavailable(err) {
			t.Skipf("Vulkan unavailable: %v", err)
		}
		t.Fatalf("create Vulkan driver: %v", err)
	}
	t.Cleanup(func() {
		if err := driver.Close(); err != nil {
			t.Errorf("close: %v", err)
		}
	})
	return driver
}

// atlasUploads are the 1x1 white pages the benchmark's mixed scene samples.
func atlasUploads() []gpu.AtlasUpload {
	uploads := []gpu.AtlasUpload{
		{Page: 2, Format: gpu.FormatR8, Pixels: []byte{255}},
		{Page: 3, Format: gpu.FormatR8, Pixels: []byte{255}},
		{Page: 3, Format: gpu.FormatRGBA8, Pixels: []byte{255, 255, 255, 255}},
	}
	for i := range uploads {
		uploads[i].PageWidth, uploads[i].PageHeight = 1, 1
		uploads[i].Width, uploads[i].Height = 1, 1
	}
	return uploads
}

func TestOffscreenScene(t *testing.T) {
	const width, height = 128, 128
	d := openOffscreen(t, width, height, 2)

	atlas := gpu.NewAtlas(16)
	glyph, err := atlas.Insert(gpu.GlyphAtlasKey(1, 2, 3), gpu.FormatR8, 2, 2, bytes.Repeat([]byte{128}, 4))
	if err != nil {
		t.Fatal(err)
	}
	image, err := atlas.Insert(gpu.ImageAtlasKey(1), gpu.FormatRGBA8, 2, 2,
		bytes.Repeat([]byte{190, 120, 60, 255}, 4))
	if err != nil {
		t.Fatal(err)
	}
	if err := d.UploadAtlas(atlas.DrainUploads()); err != nil {
		t.Fatal(err)
	}

	s := gpu.NewScene()
	s.SetViewport(geom.Size{Width: 64, Height: 64}, 2)
	s.SetClearColor(gpu.RGBA8(20, 40, 60, 255))
	box := bounds(6, 6, 20, 18)
	white := gpu.RGBA8(255, 255, 255, 255)
	s.DrawShadow(gpu.Shadow{
		Bounds: box, Offset: geom.Point{X: 3, Y: 3}, BlurRadius: 2, SpreadRadius: 1,
		CornerRadii: gpu.UniformRadii(3), Color: gpu.RGBA8(0, 0, 0, 255),
	})
	s.DrawQuad(gpu.Quad{
		Bounds: box, Background: gpu.RGBA8(30, 210, 90, 255), BorderColor: white,
		BorderWidths: gpu.UniformBorder(2), CornerRadii: gpu.UniformRadii(3),
	})
	s.PushClip(bounds(40, 6, 12, 12), gpu.UniformRadii(4))
	s.DrawQuad(gpu.Quad{Bounds: bounds(32, 0, 30, 30), Background: white})
	s.PopClip()
	s.DrawGlyphs(gpu.GlyphInstance{Bounds: bounds(6, 40, 12, 12), Region: glyph, Color: white})
	s.DrawImage(gpu.ImageQuad{Bounds: bounds(32, 40, 12, 12), Region: image, Tint: white, Opacity: 1})
	if err := d.Render(s); err != nil {
		t.Fatal(err)
	}

	pixels := make([]byte, width*height*4)
	if err := d.ReadRGBA(pixels); err != nil {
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
	d := openOffscreen(t, 64, 48, 1)
	if err := d.Resize(96, 72, 2); err != nil {
		t.Fatal(err)
	}
	if d.width != 96 || d.height != 72 {
		t.Fatalf("extent %dx%d, want 96x72", d.width, d.height)
	}
	if d.target == nil || d.target.framebuffer == 0 {
		t.Fatal("resize did not rebuild the offscreen target")
	}
	// The scene viewport is smaller than the target, which is legal: the pass covers the
	// whole image while the viewport maps logical space onto it.
	s := gpu.NewScene()
	s.SetViewport(geom.Size{Width: 48, Height: 36}, 2)
	s.SetClearColor(gpu.RGBA8(1, 2, 3, 255))
	if err := d.Render(s); err != nil {
		t.Fatal(err)
	}
	pixels := make([]byte, 96*72*4)
	if err := d.ReadRGBA(pixels); err != nil {
		t.Fatal(err)
	}
	if got := [4]byte(pixels[(10*96+10)*4 : (10*96+10)*4+4]); got != [4]byte{1, 2, 3, 255} {
		t.Errorf("cleared pixel = %v, want [1 2 3 255]", got)
	}
}

func TestDriverRejectsBadInput(t *testing.T) {
	d := openOffscreen(t, 32, 32, 1)

	for _, dims := range [][3]any{{0, 32, float32(1)}, {32, -1, float32(1)}, {32, 32, float32(0)}, {32, 32, float32(-2)}} {
		if err := d.Resize(dims[0].(int), dims[1].(int), dims[2].(float32)); err == nil {
			t.Errorf("Resize(%v, %v, %v) accepted", dims[0], dims[1], dims[2])
		}
	}
	if err := d.Render(nil); err == nil {
		t.Error("Render(nil) accepted")
	}
	bad := gpu.AtlasUpload{Page: 1, Format: gpu.FormatR8, PageWidth: 4, PageHeight: 4,
		X: 3, Width: 4, Height: 1, Pixels: []byte{1, 2, 3, 4}}
	if err := d.UploadAtlas([]gpu.AtlasUpload{bad}); !errors.Is(err, errInvalidAtlasUpload) {
		t.Errorf("UploadAtlas overflow = %v, want %v", err, errInvalidAtlasUpload)
	}
	// A textured batch whose page was never uploaded must be reported, not drawn black.
	s := gpu.NewScene()
	s.SetViewport(geom.Size{Width: 16, Height: 16}, 1)
	s.DrawImage(gpu.ImageQuad{Bounds: bounds(0, 0, 8, 8),
		Region: gpu.AtlasRegion{Format: gpu.FormatRGBA8, Page: 77}})
	if err := d.Render(s); err == nil {
		t.Error("Render with an unuploaded atlas page accepted")
	}
}

func TestClosedDriverRejectsWork(t *testing.T) {
	d, err := NewOffscreenDriver(32, 32, 1)
	if IsUnavailable(err) {
		t.Skipf("Vulkan unavailable: %v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	if err := d.Close(); err != nil {
		t.Errorf("second Close: %v", err)
	}
	if err := d.Render(gpu.NewScene()); !errors.Is(err, errClosed) {
		t.Errorf("Render after Close = %v, want %v", err, errClosed)
	}
	if err := d.UploadAtlas(atlasUploads()); !errors.Is(err, errClosed) {
		t.Errorf("UploadAtlas after Close = %v, want %v", err, errClosed)
	}
	if err := d.ReadRGBA(make([]byte, 32*32*4)); !errors.Is(err, errClosed) {
		t.Errorf("ReadRGBA after Close = %v, want %v", err, errClosed)
	}
}

func TestReadRGBARequiresOffscreen(t *testing.T) {
	d := openOffscreen(t, 16, 16, 1)
	if err := d.ReadRGBA(make([]byte, 3)); !errors.Is(err, errShortReadback) {
		t.Errorf("short destination = %v, want %v", err, errShortReadback)
	}
}

func TestSurfaceRequiresHandle(t *testing.T) {
	if _, err := NewSurfaceDriver(Surface{}, 16, 16, 1); err == nil {
		t.Fatal("nil surface accepted")
	}
	if _, err := NewSurfaceDriver(Surface{Handle: 1}, -1, 16, 1); err == nil {
		t.Fatal("negative width accepted")
	}
	if _, err := NewSurfaceDriver(Surface{Handle: 1}, 16, 16, 0); err == nil {
		t.Fatal("non-positive scale for non-zero surface accepted")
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
		in   Surface
		want []string
	}{
		{"surface only", Surface{Handle: 1}, []string{surfaceExtensionName}},
		{"platform extension", Surface{Handle: 1, InstanceExtension: "VK_KHR_xlib_surface"},
			[]string{surfaceExtensionName, "VK_KHR_xlib_surface"}},
		{"no duplicate", Surface{Handle: 1, InstanceExtension: surfaceExtensionName},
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
	driver, err := NewOffscreenDriver(200, 160, 2)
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
	if err := driver.UploadAtlas(atlasUploads()); err != nil {
		b.Fatal(err)
	}
	scene := mixedScene()
	if err := driver.Render(scene); err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	for b.Loop() {
		if err := driver.Render(scene); err != nil {
			b.Fatal(err)
		}
	}
}
