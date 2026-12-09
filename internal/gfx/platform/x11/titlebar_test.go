package x11

import (
	"testing"

	"github.com/masterkeysrd/kite/internal/gfx/platform/contract"
)

func TestResolveWindowConfigCustomTitleBar(t *testing.T) {
	if cfg := resolveWindowConfig(contract.WindowOptions{}); cfg.frameless {
		t.Error("default WindowOptions resolved frameless = true, want false")
	}
	if cfg := resolveWindowConfig(contract.WindowOptions{TitleBarStyle: contract.TitleBarCustom}); !cfg.frameless {
		t.Error("TitleBarCustom resolved frameless = false, want true")
	}
}

func TestX11MoveResizeDirection(t *testing.T) {
	for _, tc := range []struct {
		name    string
		edge    contract.ResizeEdge
		wantDir uint32
		wantOK  bool
	}{
		{"none is invalid", contract.ResizeEdgeNone, 0, false},
		{"top-left corner", contract.ResizeEdgeTopLeft, 0, true},
		{"top edge", contract.ResizeEdgeTop, 1, true},
		{"top-right corner", contract.ResizeEdgeTopRight, 2, true},
		{"right edge", contract.ResizeEdgeRight, 3, true},
		{"bottom-right corner", contract.ResizeEdgeBottomRight, 4, true},
		{"bottom edge", contract.ResizeEdgeBottom, 5, true},
		{"bottom-left corner", contract.ResizeEdgeBottomLeft, 6, true},
		{"left edge", contract.ResizeEdgeLeft, 7, true},
		{"unknown edge is invalid", contract.ResizeEdge(99), 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			gotDir, gotOK := x11MoveResizeDirection(tc.edge)
			if gotDir != tc.wantDir || gotOK != tc.wantOK {
				t.Errorf("x11MoveResizeDirection(%d) = (%d, %v), want (%d, %v)", tc.edge, gotDir, gotOK, tc.wantDir, tc.wantOK)
			}
		})
	}
}

func TestBuildMoveResizeMessage(t *testing.T) {
	const (
		win  = uintptr(0x100)
		atom = uintptr(0x42)
	)
	msg := buildMoveResizeMessage(win, atom, netWMMoveResizeMove, 320, 140, 1)
	if msg.Type != evClientMessage {
		t.Errorf("Type = %d, want %d", msg.Type, evClientMessage)
	}
	if msg.Window != win {
		t.Errorf("Window = %#x, want %#x", msg.Window, win)
	}
	if msg.MessageType != atom {
		t.Errorf("MessageType = %#x, want %#x", msg.MessageType, atom)
	}
	if msg.Format != 32 {
		t.Errorf("Format = %d, want 32", msg.Format)
	}
	wantData := [5]uint64{320, 140, uint64(netWMMoveResizeMove), 1, ewmhSourceApplication}
	if msg.Data != wantData {
		t.Errorf("Data = %v, want %v", msg.Data, wantData)
	}
}

func TestBuildToggleMaximizeMessage(t *testing.T) {
	const (
		win   = uintptr(0x100)
		state = uintptr(0x50)
		horz  = uintptr(0x51)
		vert  = uintptr(0x52)
	)
	msg := buildToggleMaximizeMessage(win, state, horz, vert)
	if msg.Type != evClientMessage || msg.Window != win || msg.MessageType != state || msg.Format != 32 {
		t.Errorf("unexpected header: %+v", msg)
	}
	wantData := [5]uint64{uint64(netWMStateToggle), uint64(horz), uint64(vert), ewmhSourceApplication, 0}
	if msg.Data != wantData {
		t.Errorf("Data = %v, want %v", msg.Data, wantData)
	}
}

func TestIsMaximizedState(t *testing.T) {
	const (
		horz = uintptr(101)
		vert = uintptr(102)
	)
	for _, tc := range []struct {
		name   string
		states []uintptr
		horz   uintptr
		vert   uintptr
		want   bool
	}{
		{"empty", nil, horz, vert, false},
		{"zero atoms", []uintptr{0}, 0, 0, false},
		{"horz only", []uintptr{horz}, horz, vert, false},
		{"vert only", []uintptr{vert}, horz, vert, false},
		{"horz and vert", []uintptr{horz, vert}, horz, vert, true},
		{"vert and horz", []uintptr{vert, horz}, horz, vert, true},
		{"unrelated atoms including atom 7", []uintptr{7, 999}, horz, vert, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := isMaximizedState(tc.states, tc.horz, tc.vert); got != tc.want {
				t.Errorf("isMaximizedState(%v) = %v, want %v", tc.states, got, tc.want)
			}
		})
	}
}
