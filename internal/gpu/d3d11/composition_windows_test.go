package d3d11

import (
	"syscall"
	"testing"
	"unsafe"
)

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
