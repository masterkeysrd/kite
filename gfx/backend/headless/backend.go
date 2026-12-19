package headless

import (
	"errors"
	"sync"

	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gfx/present"
	"github.com/masterkeysrd/kite/internal/gpu"
)

// AtlasSlot identifies one texture upload in the shared device atlas.
type AtlasSlot struct {
	// Format selects the page family.
	Format backend.TextureFormat
	// Page identifies the page within its family.
	Page uint16
	// X and Y locate the upload in device pixels.
	X, Y uint16
}

// Uploads snapshots GPURecord upload locations from any goroutine.
func (d Driver) Uploads() []AtlasSlot {
	d.app.mu.Lock()
	defer d.app.mu.Unlock()

	return append([]AtlasSlot(nil), d.app.uploads...)
}

type recordDevice struct {
	gpu.NopDriver
	app *desktop
}

var _ gpu.Driver = recordDevice{}

func (r recordDevice) UploadAtlas(_ *gpu.DeviceAtlas, uploads []gpu.Upload) error {
	r.app.mu.Lock()
	defer r.app.mu.Unlock()
	for _, u := range uploads {
		r.app.uploads = append(r.app.uploads, AtlasSlot{u.Format, u.Page, u.X, u.Y})
	}

	return nil
}

// GPU selects how the renderer consumes submitted frames.
type GPU uint8

const (
	// GPUNone runs presentation without retaining commands or allocating a device.
	GPUNone GPU = iota
	// GPURecord counts draws and records atlas uploads without retaining lists
	// unless Config.KeepLast is set.
	GPURecord
	// GPUOffscreen draws into GPU textures and enables CapCapture.
	GPUOffscreen
)

// Config describes a simulated desktop. Zero values require no OS services.
type Config struct {
	// Traits supplies platform conventions independently of the host OS.
	Traits backend.Traits
	// Caps selects initial window capabilities. CapCapture follows GPU only.
	Caps backend.Caps
	// GPU selects the rendering mode.
	GPU GPU
	// OnFrame observes GPURecord draws on the renderer goroutine. The list
	// and its contents are read-only and valid only during the call. Copy to
	// keep them. Returning an error fails the draw.
	OnFrame func(*Window, *backend.DisplayList) error
	// KeepLast copies the latest GPURecord draw per window for Window.LastList.
	KeepLast bool
	// ScaleFactor is device pixels per logical pixel. Zero means one.
	ScaleFactor float32
	// Driver optionally provides test controls. Its zero value uses real time.
	Driver Driver
}

// Backend owns the simulated platform and a single renderer. Only Wake and
// Capture may be called outside the polling goroutine after startup.
type Backend struct {
	*desktop
	renderer *present.Renderer
	open     present.OpenTarget
	once     sync.Once
	err      error
}

var (
	_ backend.Backend       = (*Backend)(nil)
	_ platform.WindowSystem = (*desktop)(nil)
	_ platform.Window       = (*native)(nil)
)

// New prepares a backend without allocating a GPU or starting a goroutine.
func New(cfg Config) *Backend {
	a := cfg.Driver.app
	if a == nil {
		a = NewDriver(DriverConfig{}).app
	}
	a.cfg = cfg
	r := present.NewRenderer()
	if cfg.Driver.app != nil {
		r.Observe = func(fn func()) func() { return a.loops.wrap("renderer", fn) }
	}

	return &Backend{desktop: a, renderer: r}
}

// Traits returns immutable conventions before or after Start.
func (b *Backend) Traits() backend.Traits { return b.cfg.Traits }

// Start opens the selected device once on the polling goroutine.
func (b *Backend) Start(opts backend.StartOptions) error {
	var d gpu.Driver = gpu.NopDriver{}
	switch b.cfg.GPU {
	case GPUNone:
	case GPURecord:
		if b.cfg.Driver.app != nil {
			d = recordDevice{app: b.desktop}
		}
	case GPUOffscreen:
		var err error
		d, b.open, err = openGPU()
		if err != nil {
			return err
		}
	default:
		return errors.New("headless: invalid GPU mode")
	}
	b.renderer.Bind(d, b.surface)

	return b.desktop.Start(opts)
}

func (b *Backend) surface(win backend.Window) (gpu.Surface, error) {
	if b.open != nil {
		return b.open(1, 1, 1)
	}
	if b.cfg.GPU == GPURecord {
		b.mu.Lock()
		defer b.mu.Unlock()
		for _, w := range b.windows {
			if w.id == win.ID() {
				return &recording{window: w}, nil
			}
		}

		return nil, errors.New("headless: missing window")
	}

	return gpu.NopSurface{}, nil
}

type recording struct {
	gpu.NopSurface
	window *Window
}

var _ gpu.Surface = (*recording)(nil)

func (s *recording) Draw(list *backend.DisplayList) (gpu.DrawnFrame, error) {
	w := s.window
	if observe := w.app.cfg.OnFrame; observe != nil {
		if err := observe(w, list); err != nil {
			return nil, err
		}
	}

	w.framesMu.Lock()
	defer w.framesMu.Unlock()
	if w.frames != nil {
		w.frames.Reset()
		if _, err := w.frames.Draw(list); err != nil {
			return nil, err
		}
	}

	w.draws++
	if !w.Visible() {
		w.hiddenDraws++
	}
	if w.nextFrame != nil {
		close(w.nextFrame)
		w.nextFrame = nil
	}

	return gpu.NopSurface{}, nil
}

// CreateWindow binds a hidden platform window and issues its first token on the pump.
func (b *Backend) CreateWindow(o backend.WindowOptions, in backend.Inbox) (backend.Window, error) {
	return b.renderer.Compose(b.desktop, o, in)
}

// CreateTray returns a queued or in-memory tray on the polling goroutine.
func (b *Backend) CreateTray(backend.TrayOptions) (tray.Tray, error) { return b.OpenTray() }

// WindowsClosed reports on the pump whether all requested teardowns completed.
func (b *Backend) WindowsClosed() bool { return b.renderer.WindowsClosed() }

// Capture queues a new draw on the renderer from any goroutine.
func (b *Backend) Capture(req backend.CaptureRequest) {
	if b.open == nil {
		backend.NoCapture{}.Capture(req)

		return
	}
	b.renderer.Capture(req, b.open)
}

// Close joins the renderer and releases display clocks once on the polling goroutine.
func (b *Backend) Close() error {
	b.once.Do(func() { b.err = b.renderer.Close(); b.desktop.Close() })

	return b.err
}
