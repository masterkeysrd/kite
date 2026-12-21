package x11

import (
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/gfx/backend"
)

func TestOutboundTargets(t *testing.T) {
	targets := outboundTargets([]backend.OutboundDragItem{
		{Type: "text/plain", Data: "hello"},
		{Type: "text/plain", Data: "ignored"},
		{Type: "TEXT/HTML", Data: "<b>hi</b>"},
		{IsFile: true, File: backend.DroppedFile{Path: "/tmp/a b.txt"}},
		{IsFile: true, File: backend.DroppedFile{Name: "mem.txt", Data: []byte("x")}},
		{IsFile: true, File: backend.DroppedFile{Path: "/tmp/c.txt"}},
	})

	var names []string
	for _, target := range targets {
		names = append(names, target.name)
	}

	want := []string{utf8Name, plainUTF8Name, plainName, htmlName, uriListName}
	if !slices.Equal(names, want) {
		t.Fatalf("targets = %v, want %v", names, want)
	}

	checks := map[string]string{
		utf8Name:    "hello",
		plainName:   "hello",
		htmlName:    "<b>hi</b>",
		uriListName: "file:///tmp/a%20b.txt\r\nfile:///tmp/c.txt\r\n",
	}

	for name, wantData := range checks {
		got, ok := targetData(targets, name)
		if !ok || string(got) != wantData {
			t.Errorf("targetData(%q) = %q, %v; want %q", name, got, ok, wantData)
		}
	}

	if _, ok := targetData(targets, "image/png"); ok {
		t.Error("targetData served a type that was never offered")
	}
}

func TestOutboundTargetsNeedData(t *testing.T) {
	memory := []backend.OutboundDragItem{
		{IsFile: true, File: backend.DroppedFile{Name: "mem.txt", Data: []byte("x")}},
	}

	if got := outboundTargets(memory); len(got) != 0 {
		t.Errorf("targets for an in-memory file = %v, want none", got)
	}
}

func TestXdndActionMapping(t *testing.T) {
	tests := []struct {
		name    string
		allowed backend.DragEffect
		action  string
		effect  backend.DragEffect
	}{
		{"copy", backend.DragEffectCopy, xdndActionCopyName, backend.DragEffectCopy},
		{"move", backend.DragEffectMove, xdndActionMoveName, backend.DragEffectMove},
		{"link", backend.DragEffectLink, xdndActionLinkName, backend.DragEffectLink},
		{"all prefers copy", backend.DragEffectAll, xdndActionCopyName, backend.DragEffectCopy},
		{"none is copy", backend.DragEffectNone, xdndActionCopyName, backend.DragEffectCopy},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			action := xdndActionName(tc.allowed)
			if action != tc.action {
				t.Errorf("xdndActionName(%d) = %q, want %q", tc.allowed, action, tc.action)
			}

			if got := effectOfXdndAction(action); got != tc.effect {
				t.Errorf("effectOfXdndAction(%q) = %d, want %d", action, got, tc.effect)
			}
		})
	}

	for _, other := range []string{"XdndActionAsk", "XdndActionPrivate", ""} {
		if got := effectOfXdndAction(other); got != backend.DragEffectNone {
			t.Errorf("effectOfXdndAction(%q) = %d, want none", other, got)
		}
	}
}

func TestPackXdndPosition(t *testing.T) {
	x, y := xdndPosition(packXdndPosition(1234, 567))
	if x != 1234 || y != 567 {
		t.Errorf("round trip = %d, %d; want 1234, 567", x, y)
	}
}

func TestNegotiatedVersion(t *testing.T) {
	for target, want := range map[int]int{3: 3, 5: 5, 6: 5} {
		if got := negotiatedVersion(target); got != want {
			t.Errorf("negotiatedVersion(%d) = %d, want %d", target, got, want)
		}
	}
}

func TestBuildXdndSourceEnter(t *testing.T) {
	inline := buildXdndSourceEnter(10, 20, 99, 5, []uintptr{1, 2})
	if inline.Window != 20 || inline.MessageType != 99 || inline.Format != 32 {
		t.Fatalf("enter = %+v, want window 20, type 99, format 32", inline)
	}

	enter := parseXdndEnter(inline.Data)
	if enter.source != 10 || enter.version != 5 || enter.listed {
		t.Errorf("parsed enter = %+v, want source 10, version 5, inline types", enter)
	}

	if !slices.Equal(enter.types, []uintptr{1, 2}) {
		t.Errorf("types = %v, want [1 2]", enter.types)
	}

	listed := parseXdndEnter(buildXdndSourceEnter(10, 20, 99, 5, []uintptr{1, 2, 3, 4}).Data)
	if !listed.listed {
		t.Error("four types must be flagged as listed in XdndTypeList")
	}
}

func TestBuildXdndSourceMessages(t *testing.T) {
	position := buildXdndSourcePosition(10, 20, 30, 40, 100, 200, 7)
	x, y := xdndPosition(position.Data[2])

	if position.Window != 20 || x != 100 || y != 200 ||
		position.Data[3] != 7 || position.Data[4] != 40 {
		t.Errorf("position = %+v (%d, %d)", position, x, y)
	}

	drop := buildXdndSourceDrop(10, 20, 31, 7)
	if drop.Window != 20 || drop.MessageType != 31 || drop.Data[0] != 10 || drop.Data[2] != 7 {
		t.Errorf("drop = %+v", drop)
	}

	leave := buildXdndSourceLeave(10, 20, 32)
	if leave.Window != 20 || leave.MessageType != 32 || leave.Data[0] != 10 {
		t.Errorf("leave = %+v", leave)
	}
}

func TestParseXdndReplies(t *testing.T) {
	status := parseXdndStatus([5]uint64{20, xdndAccept, 0, 0, 77})
	if status != (xdndReply{target: 20, accepted: true, action: 77}) {
		t.Errorf("status = %+v", status)
	}

	refused := parseXdndStatus([5]uint64{20, 0, 0, 0, 77})
	if refused.accepted {
		t.Error("a status without the accept bit must refuse")
	}

	finished := parseXdndFinished([5]uint64{20, xdndAccept, 88, 0, 0})
	if finished != (xdndReply{target: 20, accepted: true, action: 88}) {
		t.Errorf("finished = %+v", finished)
	}
}
