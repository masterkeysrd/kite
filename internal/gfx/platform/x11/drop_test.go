package x11

import (
	"slices"
	"testing"
)

func TestParseXdndEnter(t *testing.T) {
	data := [5]uint64{0x400001, xdndVersion<<xdndVersionShift | xdndMoreTypes, 11, 0, 13}

	got := parseXdndEnter(data)
	if got.source != 0x400001 || got.version != xdndVersion || !got.listed {
		t.Errorf("parseXdndEnter = %+v", got)
	}

	if !slices.Equal(got.types, []uintptr{11, 13}) {
		t.Errorf("types = %v, want [11 13]", got.types)
	}
}

func TestXdndPosition(t *testing.T) {
	x, y := xdndPosition(300<<xdndCoordShift | 45)
	if x != 300 || y != 45 {
		t.Errorf("xdndPosition = %d,%d, want 300,45", x, y)
	}
}

func TestBuildXdndReplies(t *testing.T) {
	status := buildXdndStatus(1, 2, 3, 4, true)
	if status.Window != 2 || status.MessageType != 3 || status.Format != 32 ||
		status.Data != [5]uint64{1, xdndAccept, 0, 0, 4} {
		t.Errorf("accepted status = %+v", status)
	}

	refused := buildXdndStatus(1, 2, 3, 4, false)
	if refused.Data[1] != 0 {
		t.Errorf("refused status flags = %d, want 0", refused.Data[1])
	}

	done := buildXdndFinished(1, 2, 5, 4, true)
	if done.Window != 2 || done.Data != [5]uint64{1, xdndAccept, 4, 0, 0} {
		t.Errorf("finished = %+v", done)
	}

	failed := buildXdndFinished(1, 2, 5, 4, false)
	if failed.Data[1] != 0 || failed.Data[2] != 0 {
		t.Errorf("failed finished = %+v", failed)
	}
}

func TestContainsAtom(t *testing.T) {
	atoms := []uintptr{7, 9}

	if !containsAtom(atoms, 9) || containsAtom(atoms, 8) || containsAtom(atoms, 0) {
		t.Error("containsAtom disagrees with membership")
	}
}
