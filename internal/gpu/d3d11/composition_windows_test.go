package d3d11

import (
	"errors"
	"syscall"
	"testing"
	"unsafe"

	"github.com/masterkeysrd/kite/gfx/backend"
)

func TestCompositionAttachment(t *testing.T) {
	for _, tc := range []struct {
		name                         string
		result, reason               hresult
		wantRestore, wantDraw, fatal bool
	}{
		{"attached", 0, 0, false, false, false},
		{"attach failure", 0x80004005, 0, true, true, false},
		{"commit reset", dxgiErrorDeviceReset, 0, false, false, true},
		{"removed after attach", 0x80004005, dxgiErrorDeviceRemoved, false, false, true},
		{"opaque failure", 0x80004005, 0, true, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dev := &id3d11Device{vtbl: &id3d11DeviceVTable{
				GetDeviceRemovedReason: syscall.NewCallback(func(uintptr) uintptr {
					return uintptr(tc.reason)
				}),
			}}
			list := backend.NewDisplayList()
			s := Surface{driver: &Driver{device: dev}, retained: list, transparent: true,
				composition: true, attachPending: true}
			restored, drawn := false, false
			restore := func() error {
				if restored || !s.dcompFailed || s.transparent {
					t.Error("expected one opaque rebuild after rejection")
				}
				restored = true
				if tc.fatal {
					return errNoSwapchain
				}
				s.composition, s.attachPending = false, false
				return nil
			}
			draw := func(got *backend.DisplayList) error {
				if drawn || got != list || !restored || s.composition {
					t.Error("expected the retained list once on the opaque chain")
				}
				drawn = true
				return nil
			}
			err := s.finishAttachment(chainError("attach", tc.result), restore, draw)
			if (err != nil) != tc.fatal || restored != tc.wantRestore || drawn != tc.wantDraw ||
				s.retained != nil || s.dcompFailed != tc.wantRestore {
				t.Errorf("err=%v restored=%v drawn=%v", err, restored, drawn)
			}
		})
	}
}

func TestCompositionFailure(t *testing.T) {
	for _, tc := range []struct {
		name   string
		result hresult
		reason hresult
		fatal  bool
	}{
		{"build unavailable", 0x80004005, 0, false},
		{"removed during build", 0x80004005, dxgiErrorDeviceRemoved, true},
		{"device removed", dxgiErrorDeviceRemoved, 0, true},
		{"device reset", dxgiErrorDeviceReset, 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dev := &id3d11Device{vtbl: &id3d11DeviceVTable{
				GetDeviceRemovedReason: syscall.NewCallback(func(uintptr) uintptr {
					return uintptr(tc.reason)
				}),
			}}
			opaque := new(idxgiSwapChain1)
			s := Surface{driver: &Driver{device: dev}, swapChain: opaque, transparent: true}
			err := s.rejectComposition(chainError("build", tc.result))
			if (err != nil) != tc.fatal || s.dcompFailed == tc.fatal || s.transparent != tc.fatal {
				t.Errorf("error=%v failed=%v transparent=%v", err, s.dcompFailed, s.transparent)
			}
			if s.swapChain != opaque || s.SupportsTransparent() {
				t.Error("failed build replaced opaque chain or reported alpha")
			}
		})
	}
}

// buildStub answers the COM calls of a composition build, so SetTransparent
// runs its real build path without a GPU. The callbacks are created once.
type buildStub struct {
	chain, reason    hresult
	builds, released int
}

var stub = new(buildStub)

var (
	stubRelease = syscall.NewCallback(func(uintptr) uintptr {
		stub.released++
		return 0
	})
	stubReason = syscall.NewCallback(func(uintptr) uintptr { return uintptr(stub.reason) })
	stubBuild  = syscall.NewCallback(func(_, _, _, _ uintptr, _ **idxgiSwapChain1) uintptr {
		stub.builds++
		return uintptr(stub.chain)
	})
	stubUnknown = iUnknownVTable{Release: stubRelease}
	stubObject  = idxgiObjectVTable{iUnknownVTable: stubUnknown}
	stubFactory = &idxgiFactory2{vtbl: &idxgiFactory2VTable{
		idxgiFactory1VTable: idxgiFactory1VTable{
			idxgiFactoryVTable: idxgiFactoryVTable{idxgiObjectVTable: stubObject},
		},
		CreateSwapChainForComposition: stubBuild,
	}}
	stubAdapter = &idxgiAdapter{vtbl: &idxgiAdapterVTable{idxgiObjectVTable: idxgiObjectVTable{
		iUnknownVTable: stubUnknown,
		GetParent: syscall.NewCallback(func(_, _ uintptr, out **idxgiFactory2) uintptr {
			*out = stubFactory
			return 0
		}),
	}}}
	stubDXGI = &idxgiDevice{vtbl: &idxgiDeviceVTable{
		idxgiObjectVTable: stubObject,
		GetAdapter: syscall.NewCallback(func(_ uintptr, out **idxgiAdapter) uintptr {
			*out = stubAdapter
			return 0
		}),
	}}
	stubTarget = &idCompositionTarget{vtbl: &idCompositionTargetVTable{
		iUnknownVTable: stubUnknown,
	}}
	stubVisual = &idCompositionVisual{vtbl: &idCompositionVisualVTable{
		iUnknownVTable: stubUnknown,
	}}
	stubDComp = &idCompositionDevice{vtbl: &idCompositionDeviceVTable{
		iUnknownVTable: stubUnknown,
		CreateTargetForHwnd: syscall.NewCallback(
			func(_, _, _ uintptr, out **idCompositionTarget) uintptr {
				*out = stubTarget
				return 0
			}),
		CreateVisual: syscall.NewCallback(func(_ uintptr, out **idCompositionVisual) uintptr {
			*out = stubVisual
			return 0
		}),
	}}
	stubDevice = &id3d11Device{vtbl: &id3d11DeviceVTable{
		iUnknownVTable: iUnknownVTable{
			QueryInterface: syscall.NewCallback(func(_, _ uintptr, out **idxgiDevice) uintptr {
				*out = stubDXGI
				return 0
			}),
		},
		GetDeviceRemovedReason: stubReason,
	}}
)

func TestTransparencyBuildFailure(t *testing.T) {
	for _, tc := range []struct {
		name          string
		chain, reason hresult
		fatal         error
	}{
		{"build fails, device usable", 0x80004005, 0, nil},
		{"device removed while building", dxgiErrorDeviceRemoved, 0, errRemoved},
		{"device reset while building", dxgiErrorDeviceReset, 0, errReset},
		{"device removed after a failed build", 0x80004005, dxgiErrorDeviceRemoved, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			*stub = buildStub{chain: tc.chain, reason: tc.reason}
			opaque := new(idxgiSwapChain1)
			s := Surface{
				driver:    &Driver{device: stubDevice, dcompDevice: stubDComp},
				hwnd:      1,
				swapChain: opaque,
			}
			err := s.SetTransparent(true)
			fatal := tc.chain != 0x80004005 || tc.reason != 0
			if (err != nil) != fatal || (tc.fatal != nil && !errors.Is(err, tc.fatal)) {
				t.Fatalf("SetTransparent = %v, want fatal %v", err, fatal)
			}
			if s.swapChain != opaque || s.composition || s.attachPending ||
				s.dcompTarget != nil || s.dcompVisual != nil || s.SupportsTransparent() {
				t.Fatal("a failed build replaced the opaque chain or reported alpha")
			}
			if stub.builds == 0 || s.dcompFailed == fatal {
				t.Fatalf("builds=%d dcompFailed=%v, want %v", stub.builds, s.dcompFailed, !fatal)
			}
			if want := 5; stub.released != want {
				t.Errorf("released %d COM objects, want %d", stub.released, want)
			}
			if fatal {
				return
			}
			builds := stub.builds
			if err := s.SetTransparent(true); err != nil || stub.builds != builds ||
				s.SupportsTransparent() {
				t.Errorf("retry after a failed build: err=%v builds=%d", err, stub.builds)
			}
		})
	}
}

func TestCompositionVisualNeverScales(t *testing.T) {
	for _, size := range [][2]int{{640, 480}, {1137, 511}, {320, 900}} {
		desc := bufferDesc(size[0], size[1], dxgiSwapEffectFlipSequential)
		if int(desc.Width) != size[0] || int(desc.Height) != size[1] ||
			desc.Scaling != dxgiScalingStretch || desc.AlphaMode != dxgiAlphaModePremultiplied {
			t.Fatalf("buffer %v: %+v", size, desc)
		}
		var content, root uintptr
		var changed bool
		change := syscall.NewCallback(func(uintptr, uintptr) uintptr {
			changed = true
			return 0
		})
		v := &idCompositionVisual{vtbl: &idCompositionVisualVTable{
			SetTransformMatrix: change, SetTransformObject: change, SetTransformParent: change,
			SetOffsetX: change, SetOffsetY: change, SetOffsetXAnim: change, SetOffsetYAnim: change,
			SetContent: syscall.NewCallback(func(_, p uintptr) uintptr {
				content = p
				return 0
			}),
		}}
		target := &idCompositionTarget{vtbl: &idCompositionTargetVTable{
			SetRoot: syscall.NewCallback(func(_, p uintptr) uintptr {
				root = p
				return 0
			}),
		}}
		sc := new(idxgiSwapChain1)
		if err := attachBuffer(v, target, sc); err != nil {
			t.Fatal(err)
		}
		if changed || root != uintptr(unsafe.Pointer(v)) || content != uintptr(unsafe.Pointer(sc)) {
			t.Errorf("%v: expected untransformed buffer as root", size)
		}
	}
}
