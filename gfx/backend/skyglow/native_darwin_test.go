package skyglow

import (
	"errors"
	"os"
	"runtime"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/a11y"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/darwin/appkit"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
	"github.com/masterkeysrd/kite/internal/darwin/mtl"
	"github.com/masterkeysrd/kite/internal/gfx/handle"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gfx/platform/cocoa"
	"github.com/masterkeysrd/kite/internal/gpu/gputest"
	"github.com/masterkeysrd/kite/internal/gpu/metal"
	"github.com/masterkeysrd/kite/internal/gpu/vulkan"
)

var appKitJobs = make(chan func())

func TestMain(m *testing.M) {
	runtime.LockOSThread()
	result := make(chan int, 1)
	go func() { result <- m.Run() }()
	for {
		select {
		case fn := <-appKitJobs:
			fn()
		case code := <-result:
			os.Exit(code)
		}
	}
}

func appKitJob(fn func()) {
	done := make(chan struct{})
	appKitJobs <- func() {
		defer close(done)
		defer foundation.NewAutoreleasePool().Drain()
		fn()
	}
	<-done
}

// nativeLayerWindow is a frame-only target: openGPU reads its native surface.
// It is never reachable through a backend, so it answers inline.
type nativeLayerWindow struct {
	native platform.Window
}

var _ backend.Window = nativeLayerWindow{}

func (w nativeLayerWindow) NativeSurface() handle.Surface { return w.native.NativeSurface() }

func (nativeLayerWindow) ID() backend.WindowID              { return 0 }
func (nativeLayerWindow) Size() (float32, float32, float32) { return 128, 128, 1 }
func (nativeLayerWindow) ColorScheme() theme.Scheme         { return theme.SchemeLight }
func (nativeLayerWindow) Capabilities() backend.Caps        { return 0 }
func (nativeLayerWindow) SetTitle(string)                   {}
func (nativeLayerWindow) SetIMECaretRect(backend.IMECaret)  {}
func (nativeLayerWindow) SetCursor(backend.Cursor)          {}
func (nativeLayerWindow) SetCanvasColor(backend.Color)      {}
func (nativeLayerWindow) SetContentSize(float32, float32)   {}
func (nativeLayerWindow) SetAppMenu(menu.Menu)              {}
func (nativeLayerWindow) SetPinned(bool)                    {}
func (nativeLayerWindow) ShowAnchored(geom.Rect, bool)      {}
func (nativeLayerWindow) ShowAtScreen(geom.Point)           {}
func (nativeLayerWindow) BeginFrame() backend.Surface       { return nil }
func (nativeLayerWindow) EndFrame() (backend.FrameOutcome, error) {
	return backend.FrameDiscarded, nil
}
func (nativeLayerWindow) Maximize(done func(bool))                     { done(false) }
func (nativeLayerWindow) Minimize(done func(bool))                     { done(false) }
func (nativeLayerWindow) Restore(done func(bool))                      { done(false) }
func (nativeLayerWindow) SetFullscreen(_ bool, done func(bool))        { done(false) }
func (nativeLayerWindow) Show()                                        {}
func (nativeLayerWindow) Hide()                                        {}
func (nativeLayerWindow) Close()                                       {}
func (nativeLayerWindow) ShowWindowMenu(_ geom.Point, done func(bool)) { done(false) }
func (nativeLayerWindow) SetTransparency(_ float32, done func(bool))   { done(false) }
func (nativeLayerWindow) SetBackdrop(_ theme.Backdrop, done func(bool)) {
	done(false)
}
func (nativeLayerWindow) StartOutboundDrag(_ backend.OutboundDrag, done func(backend.DragEffect)) {
	done(backend.DragEffectNone)
}
func (nativeLayerWindow) UpdateAccessibility(a11y.Tree)           {}
func (nativeLayerWindow) AnnounceAccessibility(a11y.Announcement) {}
func (nativeLayerWindow) MapPoint(_ geom.Point, done func(geom.Point, bool)) {
	done(geom.Point{}, false)
}
func (nativeLayerWindow) PlaceChild(_ backend.ChildPlacement, done func(bool)) { done(false) }
func (nativeLayerWindow) ShowContextMenu(_ menu.Menu, _ geom.Point, done func(bool)) {
	done(false)
}
func (nativeLayerWindow) SetTitleBarStyle(_ backend.TitleBarStyle, done func(bool)) {
	done(false)
}

func runWindowCommand(t *testing.T, app *cocoa.System, command func(func())) {
	t.Helper()
	completed := false
	command(func() {
		if !foundation.IsMainThread() || completed {
			t.Error("expected exactly one main-thread completion")
		}
		completed = true
		app.Wake()
	})
	appKitJob(func() {
		until := time.Now().Add(3 * time.Second)
		for !completed && time.Now().Before(until) {
			app.PollEvents(until, nil)
		}
	})
	if !completed {
		t.Error("command not delivered by the main run loop")
	}
}

func TestCocoaLayerPresentation(t *testing.T) {
	for _, driver := range []backend.GPUDriver{backend.GPUDriverMetal, backend.GPUDriverVulkan} {
		t.Run(driver.String(), func(t *testing.T) {
			var app cocoa.System
			var win nativeLayerWindow
			var err error
			appKitJob(func() {
				if err = appkit.EnsureInitialized(); err != nil || appkit.MainScreen().IsNil() {
					return
				}
				if err = app.Start(backend.StartOptions{Accessory: true}); err != nil {
					return
				}
				opts := backend.WindowOptions{Width: 128, Height: 128}
				win.native, err = app.CreateWindow(opts, nopInbox{}, nil)
			})
			if app.App != nil {
				defer appKitJob(app.Close)
			}
			if err != nil {
				t.Fatal(err)
			}
			if app.App == nil {
				t.Skip("no Cocoa window server or display")
			}
			defer runWindowCommand(t, &app, win.native.Close)
			runWindowCommand(t, &app, win.native.Show)
			if !win.native.Facts().Visible {
				t.Fatal("Cocoa window not shown")
			}
			defer foundation.LockThreadWithPool()()
			ptr, err := metalLayerOf(win)
			if err != nil {
				t.Fatal(err)
			}
			layer := mtl.LayerFromPtr(ptr)
			if layer.PresentsWithTransaction() {
				t.Fatal("Cocoa enabled transaction presentation")
			}
			drv, open, err := openGPU(backend.GPUOptions{Driver: driver})
			if errors.Is(err, metal.ErrNoMetalDevice) || vulkan.IsUnavailable(err) {
				t.Skipf("GPU unavailable: %v", err)
			}
			if err != nil {
				t.Fatal(err)
			}
			defer drv.Close()
			s, err := open(win)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			if layer.PresentsWithTransaction() {
				t.Fatal("transaction enabled before resize")
			}
			if err := s.Resize(128, 128, 1); err != nil {
				t.Fatal(err)
			}
			if layer.PresentsWithTransaction() != (driver == backend.GPUDriverMetal) {
				t.Fatal("unexpected transaction mode after resize")
			}
			if driver == backend.GPUDriverMetal {
				return
			}
			list := backend.NewDisplayList()
			list.SetViewport(geom.Size{Width: 128, Height: 128}, 1)
			if err := gputest.DrawAndPresent(s, list); err != nil {
				t.Fatal(err)
			}
			if layer.PresentsWithTransaction() {
				t.Fatal("MoltenVK enabled transaction presentation")
			}
		})
	}
}
