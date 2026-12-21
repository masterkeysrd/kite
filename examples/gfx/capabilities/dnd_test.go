package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/mouse"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/ui/uitest"
)

// dndEnv mounts the app on the Pointer & DnD tab.
func dndEnv(t *testing.T) *gfxtest.Environment {
	t.Helper()

	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: mainWindowWidth, Height: mainWindowHeight},
	})
	uitest.Mount(t, env, App.Props(AppProps{Store: newCapabilitiesStore()}))
	env.User().Click(env.Screen().GetByID("nav-dnd"))

	return env
}

// boundsOf returns the viewport rectangle of the element with id.
func boundsOf(t *testing.T, env *gfxtest.Environment, id string) geom.Rect {
	t.Helper()

	el := domtest.ByID[dom.Element](t, env, id)

	rect, ok := el.GetBoundingClientRect()
	if !ok {
		t.Fatalf("%s has no bounds", id)
	}

	return rect
}

// centerOf returns the viewport center of the element with id.
func centerOf(t *testing.T, env *gfxtest.Environment, id string) geom.Point {
	t.Helper()

	rect := boundsOf(t, env, id)

	return geom.Point{
		X: rect.Origin.X + rect.Size.Width/2,
		Y: rect.Origin.Y + rect.Size.Height/2,
	}
}

// sendMouse feeds one primary-button mouse action and flushes.
func sendMouse(env *gfxtest.Environment, at geom.Point, action mouse.Action) {
	env.Window.SendMouse(at.X, at.Y, mouse.ButtonLeft, action)
	env.Flush()
}

func TestPointerPadCapturesOutsideThePad(t *testing.T) {
	env := dndEnv(t)

	pad := boundsOf(t, env, "dnd-pad")
	inside := centerOf(t, env, "dnd-pad")
	outside := geom.Point{X: pad.Origin.X + pad.Size.Width + 80, Y: inside.Y}

	domtest.Expect(t, env.GetNodeByID("dnd-pad-state")).ToHaveExactTextContent("State: Idle")
	domtest.Expect(t, env.GetNodeByID("dnd-pad-pointer")).ToHaveExactTextContent(dndNoPointer)

	sendMouse(env, inside, mouse.ActionDown)
	domtest.Expect(t, env.GetNodeByID("dnd-pad-state")).ToHaveExactTextContent("State: Idle")

	nudged := geom.Point{X: inside.X + 4, Y: inside.Y}
	sendMouse(env, nudged, mouse.ActionMove)
	domtest.Expect(t, env.GetNodeByID("dnd-pad-state")).ToHaveExactTextContent("State: Captured")
	domtest.Expect(t, env.GetNodeByID("dnd-pad-pointer")).ToHaveTextContent("(mouse)")

	sendMouse(env, outside, mouse.ActionMove)
	wantPosition := padReading{X: outside.X, Y: outside.Y}.positionText()
	domtest.Expect(t, env.GetNodeByID("dnd-pad-position")).ToHaveExactTextContent(wantPosition)
	domtest.Expect(t, env.GetNodeByID("dnd-pad-state")).ToHaveExactTextContent("State: Captured")

	sendMouse(env, outside, mouse.ActionUp)
	domtest.Expect(t, env.GetNodeByID("dnd-pad-state")).ToHaveExactTextContent("State: Idle")
	domtest.Expect(t, env.Screen().GetByRole(dom.RoleLog, "Event log")).
		ToHaveTextContent("DnD: pad released pointer")
}

func TestBucketsMoveCardOnDrop(t *testing.T) {
	env := dndEnv(t)

	card := centerOf(t, env, "dnd-card-spec")
	done := centerOf(t, env, "dnd-zone-done")

	domtest.Expect(t, env.GetNodeByID("dnd-outcome")).ToHaveExactTextContent(dndNoDrag)

	sendMouse(env, card, mouse.ActionDown)
	sendMouse(env, geom.Point{X: card.X + 20, Y: card.Y}, mouse.ActionMove)
	sendMouse(env, done, mouse.ActionMove)
	sendMouse(env, done, mouse.ActionUp)

	domtest.Expect(t, env.GetNodeByID("dnd-zone-done")).ToHaveTextContent("Write the spec")
	domtest.Expect(t, env.GetNodeByID("dnd-zone-backlog")).
		ToHaveTextContent("Build the feature")
	if got := env.GetNodeByID("dnd-zone-backlog").TextContent(); strings.Contains(got, "Write") {
		t.Errorf("backlog still lists the moved card: %q", got)
	}
	domtest.Expect(t, env.GetNodeByID("dnd-outcome")).
		ToHaveExactTextContent("Moved Write the spec to Done.")
}

func TestBucketsEscapeCancelsDrag(t *testing.T) {
	env := dndEnv(t)

	card := centerOf(t, env, "dnd-card-spec")
	done := centerOf(t, env, "dnd-zone-done")

	sendMouse(env, card, mouse.ActionDown)
	sendMouse(env, geom.Point{X: card.X + 20, Y: card.Y}, mouse.ActionMove)
	sendMouse(env, done, mouse.ActionMove)
	env.Play("<Esc>")
	sendMouse(env, done, mouse.ActionUp)

	domtest.Expect(t, env.GetNodeByID("dnd-zone-backlog")).ToHaveTextContent("Write the spec")
	domtest.Expect(t, env.GetNodeByID("dnd-zone-done")).ToHaveExactTextContent("")
	domtest.Expect(t, env.GetNodeByID("dnd-outcome")).
		ToHaveExactTextContent("Canceled: Write the spec stayed in Backlog.")
}

func TestOutboundDragHandsOffToOS(t *testing.T) {
	env := dndEnv(t)

	chip := centerOf(t, env, "dnd-outbound-text")
	outside := geom.Point{X: mainWindowWidth + 40, Y: chip.Y}

	domtest.Expect(t, env.GetNodeByID("dnd-outbound-outcome")).
		ToHaveExactTextContent(dndNoOutbound)

	sendMouse(env, chip, mouse.ActionDown)
	sendMouse(env, geom.Point{X: chip.X + 12, Y: chip.Y}, mouse.ActionMove)
	sendMouse(env, outside, mouse.ActionMove)
	env.Flush()

	req, ok := env.Window.Driver.PendingOutboundDrag()
	if !ok {
		t.Fatal("dragging outbound chip past viewport did not start an OS drag")
	}

	if len(req.Items) != 2 ||
		req.Items[0].Type != textPlainMIME ||
		req.Items[1].Type != textHTMLMIME {
		t.Fatalf("outbound drag items = %+v, want text/plain and text/html", req.Items)
	}

	if req.Image == nil || req.Image.Bounds().Empty() {
		t.Fatal("outbound drag did not include a rasterized preview bitmap")
	}

	if req.Allowed != backend.DragEffectCopy|backend.DragEffectMove {
		t.Errorf("outbound drag allowed = %d, want copy|move", req.Allowed)
	}

	if !env.Window.Driver.CompleteOutboundDrag(backend.DragEffectCopy) {
		t.Fatal("no pending outbound drag to complete")
	}
	env.Flush()
	env.Flush()

	domtest.Expect(t, env.GetNodeByID("dnd-outbound-outcome")).
		ToHaveExactTextContent("OS accepted Text & HTML (copy).")
	domtest.Expect(t, env.Screen().GetByRole(dom.RoleLog, "Event log")).
		ToHaveTextContent("DnD: outbound drag Text & HTML finished (copy)")
}

func TestOutboundDragCancelReportsCanceled(t *testing.T) {
	env := dndEnv(t)

	chip := centerOf(t, env, "dnd-outbound-text")
	outside := geom.Point{X: mainWindowWidth + 40, Y: chip.Y}

	sendMouse(env, chip, mouse.ActionDown)
	sendMouse(env, geom.Point{X: chip.X + 12, Y: chip.Y}, mouse.ActionMove)
	sendMouse(env, outside, mouse.ActionMove)
	env.Flush()

	if !env.Window.Driver.CompleteOutboundDrag(backend.DragEffectNone) {
		t.Fatal("no pending outbound drag to cancel")
	}
	env.Flush()
	env.Flush()

	domtest.Expect(t, env.GetNodeByID("dnd-outbound-outcome")).
		ToHaveExactTextContent("Canceled: Text & HTML was not dropped.")
}

func TestFileDropZoneListsDroppedFiles(t *testing.T) {
	env := dndEnv(t)

	path := filepath.Join(t.TempDir(), "note.txt")
	if err := os.WriteFile(path, []byte("hello kite"), 0o600); err != nil {
		t.Fatal(err)
	}

	files := []backend.DroppedFile{
		{Name: "note.txt", Type: "text/plain", Path: path},
		{Name: "blob.bin", Type: "application/octet-stream", Data: []byte{0, 1, 2, 0xff}},
	}
	at := centerOf(t, env, "dnd-file-zone")

	domtest.Expect(t, env.GetNodeByID("dnd-file-status")).ToHaveExactTextContent(dndNoFiles)

	for _, phase := range []backend.DropPhase{backend.DropEnter, backend.DropOver} {
		env.Window.HandleBackendInput(&backend.RawDropEvent{
			Phase:    phase,
			Position: at,
			Files:    files,
		})
		env.Flush()
	}

	env.Window.HandleBackendInput(&backend.RawDropEvent{
		Phase:    backend.DropPerform,
		Position: at,
		Files:    files,
	})
	env.Flush()

	domtest.Expect(t, env.GetNodeByID("dnd-file-status")).
		ToHaveExactTextContent("Dropped 2 file(s).")

	list := env.GetNodeByID("dnd-file-list")
	domtest.Expect(t, list).
		ToHaveTextContent("note.txt").
		ToHaveTextContent("text/plain • 10 bytes").
		ToHaveTextContent("hello kite").
		ToHaveTextContent("blob.bin").
		ToHaveTextContent("application/octet-stream • 4 bytes").
		ToHaveTextContent("000102ff")
}

func TestDnDBoardMove(t *testing.T) {
	for _, tc := range []struct {
		name     string
		id       string
		zone     string
		moved    bool
		backlog  int
		done     int
		wantZone string
	}{
		{"to done", "spec", zoneDone, true, 2, 1, "Done"},
		{"already there", "spec", zoneBacklog, false, 3, 0, "Backlog"},
		{"unknown card", "nope", zoneDone, false, 3, 0, "Backlog"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			start := newDnDBoard()

			next, _, moved := start.move(tc.id, tc.zone)
			if moved != tc.moved {
				t.Fatalf("moved = %v, want %v", moved, tc.moved)
			}

			if len(next.Backlog) != tc.backlog || len(next.Done) != tc.done {
				t.Errorf("buckets = %d/%d, want %d/%d",
					len(next.Backlog), len(next.Done), tc.backlog, tc.done)
			}

			if len(start.Backlog) != 3 || len(start.Done) != 0 {
				t.Errorf("move changed the original board: %+v", start)
			}

			if got := next.zoneOf(tc.id); tc.moved && got != tc.wantZone {
				t.Errorf("zoneOf = %q, want %q", got, tc.wantZone)
			}
		})
	}
}

func TestPreviewOf(t *testing.T) {
	for _, tc := range []struct {
		name  string
		data  []byte
		total int64
		want  string
	}{
		{"empty", nil, 0, "(empty)"},
		{"text", []byte("hello"), 5, "hello"},
		{"truncated text", []byte("hello"), 99, "hello…"},
		{"split rune is trimmed", []byte("é\xc3"), 2, "é"},
		{"binary", []byte{0, 1, 0xff}, 3, "0001ff"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := previewOf(tc.data, tc.total); got != tc.want {
				t.Errorf("previewOf = %q, want %q", got, tc.want)
			}
		})
	}
}
