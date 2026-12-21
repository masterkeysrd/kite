package engine

import (
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/core/blob"
	"github.com/masterkeysrd/kite/core/datatransfer"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/mouse"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
)

// dndThreshold is the travel that starts a drag in these tests.
const dndThreshold float32 = 4

// dndLogEntry is one drag event a listener saw.
type dndLogEntry struct {
	typ  event.EventType
	id   string
	mode datatransfer.StoreMode
	data *datatransfer.DataTransfer
}

// dndFixture is a document with a draggable source and two targets, a
// session over it and a log of every drag event.
type dndFixture struct {
	doc     dom.Document
	session *DragSession
	source  dom.Element
	target  dom.Element
	other   dom.Element
	log     []dndLogEntry
	store   *datatransfer.Store
	hook    map[event.EventType]func(*event.DragEvent)
}

func newDndFixture() *dndFixture {
	doc := internaldom.NewDocument()
	f := &dndFixture{
		doc:    doc,
		source: doc.CreateElement("source"),
		target: doc.CreateElement("target"),
		other:  doc.CreateElement("other"),
		hook:   map[event.EventType]func(*event.DragEvent){},
	}
	f.source.SetID("source")
	f.target.SetID("target")
	f.other.SetID("other")
	f.source.SetDraggable(true)

	doc.Body().AppendChild(f.source)
	doc.Body().AppendChild(f.target)
	doc.Body().AppendChild(f.other)

	f.session = &DragSession{Document: doc, Threshold: dndThreshold}

	for _, typ := range []event.EventType{
		event.EventDragStart, event.EventDrag, event.EventDragEnter,
		event.EventDragOver, event.EventDragLeave, event.EventDrop,
		event.EventDragEnd,
	} {
		doc.AddEventListener(typ, f.record)
	}

	return f
}

// record logs a drag event with the store mode at dispatch and runs its hook.
func (f *dndFixture) record(ev event.Event) {
	drag, ok := ev.(*event.DragEvent)
	if !ok {
		return
	}

	id := ""
	if el, isElement := drag.Target().(dom.Element); isElement {
		id = el.ID()
	}

	f.store = f.session.store
	f.log = append(f.log, dndLogEntry{
		typ:  drag.Type(),
		id:   id,
		mode: f.session.store.Mode(),
		data: drag.DataTransfer(),
	})

	if hook := f.hook[drag.Type()]; hook != nil {
		hook(drag)
	}
}

// types returns the logged event types in order.
func (f *dndFixture) types() []event.EventType {
	types := make([]event.EventType, 0, len(f.log))
	for _, entry := range f.log {
		types = append(types, entry.typ)
	}

	return types
}

// entry returns the first logged event of typ.
func (f *dndFixture) entry(t *testing.T, typ event.EventType) dndLogEntry {
	t.Helper()

	for _, entry := range f.log {
		if entry.typ == typ {
			return entry
		}
	}

	t.Fatalf("no %s event logged; log = %v", typ, f.types())

	return dndLogEntry{}
}

// dndMouse builds a primary-button mouse event at x over hit.
func dndMouse(typ event.EventType, x float32, hit dom.Node) *event.MouseEvent {
	ev := event.NewMouseEvent(typ, geom.Point{X: x}, mouse.ButtonLeft, 0)
	ev.Hit.Target = hit
	if typ != event.EventMouseUp {
		ev.Buttons = 1
	}

	return ev
}

// press arms a drag on the source at x = 0.
func (f *dndFixture) press() {
	down := dndMouse(event.EventMouseDown, 0, f.source)
	f.session.Press(f.source, down)
}

// moveTo feeds a mouse move at x over hit and reports whether it was consumed.
func (f *dndFixture) moveTo(x float32, hit dom.Node) bool {
	return f.session.Handle(dndMouse(event.EventMouseMove, x, hit))
}

// release feeds a primary mouse up at x over hit.
func (f *dndFixture) release(x float32, hit dom.Node) bool {
	return f.session.Handle(dndMouse(event.EventMouseUp, x, hit))
}

// acceptDrops makes the target a valid drop target.
func (f *dndFixture) acceptDrops() {
	f.hook[event.EventDragOver] = func(ev *event.DragEvent) { ev.PreventDefault() }
}

func TestDragSessionHappyPath(t *testing.T) {
	f := newDndFixture()
	f.acceptDrops()

	var dropText string
	f.hook[event.EventDragStart] = func(ev *event.DragEvent) {
		ev.DataTransfer().SetData("text/plain", "payload")
		ev.DataTransfer().SetEffectAllowed(datatransfer.EffectAllowedCopy)
	}
	f.hook[event.EventDrop] = func(ev *event.DragEvent) {
		dropText = ev.DataTransfer().GetData("text/plain")
		ev.PreventDefault()
	}

	f.press()
	if f.moveTo(2, f.source) {
		t.Fatal("a move inside the threshold must not be consumed")
	}
	if len(f.log) != 0 {
		t.Fatalf("events before the threshold = %v", f.types())
	}
	if !f.moveTo(10, f.target) {
		t.Fatal("the move that starts the drag must be consumed")
	}
	if !f.session.Active() {
		t.Fatal("drag is not active after the threshold")
	}
	if !f.moveTo(11, f.target) {
		t.Fatal("a move during the drag must be consumed")
	}
	if !f.release(11, f.target) {
		t.Fatal("the release must be consumed")
	}

	wantTypes := []event.EventType{
		event.EventDragStart,
		event.EventDrag, event.EventDragEnter, event.EventDragOver,
		event.EventDrag, event.EventDragOver,
		event.EventDrop,
		event.EventDragEnd,
	}
	if got := f.types(); !slices.Equal(got, wantTypes) {
		t.Fatalf("events = %v, want %v", got, wantTypes)
	}

	wantModes := map[event.EventType]datatransfer.StoreMode{
		event.EventDragStart: datatransfer.ModeReadWrite,
		event.EventDrag:      datatransfer.ModeProtected,
		event.EventDragEnter: datatransfer.ModeProtected,
		event.EventDragOver:  datatransfer.ModeProtected,
		event.EventDrop:      datatransfer.ModeReadOnly,
		event.EventDragEnd:   datatransfer.ModeProtected,
	}
	for _, entry := range f.log {
		if entry.mode != wantModes[entry.typ] {
			t.Errorf("%s store mode = %v, want %v", entry.typ, entry.mode, wantModes[entry.typ])
		}
	}

	if dropText != "payload" {
		t.Errorf("GetData during drop = %q, want %q", dropText, "payload")
	}
	if got := f.entry(t, event.EventDrop).id; got != "target" {
		t.Errorf("drop target = %q, want target", got)
	}
	if got := f.entry(t, event.EventDragEnd).id; got != "source" {
		t.Errorf("dragend target = %q, want source", got)
	}
	if f.store.Mode() != datatransfer.ModeDisabled {
		t.Errorf("final store mode = %v, want disabled", f.store.Mode())
	}

	data := f.entry(t, event.EventDragEnd).data
	if data.DropEffect() != datatransfer.DropEffectCopy {
		t.Errorf("dragend dropEffect = %q, want copy", data.DropEffect())
	}
	if got := data.GetData("text/plain"); got != "" {
		t.Errorf("GetData after the drag = %q, want empty", got)
	}
	if f.session.Active() {
		t.Error("session still active after dragend")
	}
}

func TestDragSessionCanceledDragStartAbortsDrag(t *testing.T) {
	f := newDndFixture()
	f.acceptDrops()
	f.hook[event.EventDragStart] = func(ev *event.DragEvent) { ev.PreventDefault() }

	f.press()
	if f.moveTo(10, f.target) {
		t.Error("a canceled dragstart must leave the move to the page")
	}

	if got, want := f.types(), []event.EventType{event.EventDragStart}; !slices.Equal(got, want) {
		t.Fatalf("events = %v, want %v", got, want)
	}
	if f.session.Active() {
		t.Error("drag is active after a canceled dragstart")
	}
	if f.store.Mode() != datatransfer.ModeDisabled {
		t.Errorf("store mode = %v, want disabled", f.store.Mode())
	}
	if f.moveTo(20, f.target) || f.release(20, f.target) {
		t.Error("later mouse events must reach the page")
	}
}

func TestDragSessionUnacceptedDragOverRejectsDrop(t *testing.T) {
	f := newDndFixture()
	f.hook[event.EventDragStart] = func(ev *event.DragEvent) {
		ev.DataTransfer().SetData("text/plain", "payload")
	}

	f.press()
	f.moveTo(10, f.target)
	f.release(10, f.target)

	want := []event.EventType{
		event.EventDragStart,
		event.EventDrag, event.EventDragEnter, event.EventDragOver,
		event.EventDragLeave,
		event.EventDragEnd,
	}
	if got := f.types(); !slices.Equal(got, want) {
		t.Fatalf("events = %v, want %v", got, want)
	}
	if got := f.entry(t, event.EventDragLeave).id; got != "target" {
		t.Errorf("dragleave target = %q, want target", got)
	}
	if got := f.entry(t, event.EventDragEnd).data.DropEffect(); got != datatransfer.DropEffectNone {
		t.Errorf("dragend dropEffect = %q, want none", got)
	}
}

func TestDragSessionUnpreventedDropHasNoEffect(t *testing.T) {
	f := newDndFixture()
	f.acceptDrops()

	f.press()
	f.moveTo(10, f.target)
	f.release(10, f.target)

	if got := f.entry(t, event.EventDragEnd).data.DropEffect(); got != datatransfer.DropEffectNone {
		t.Errorf("dragend dropEffect = %q, want none", got)
	}
}

func TestDragSessionEscapeCancelsDrag(t *testing.T) {
	f := newDndFixture()
	f.acceptDrops()

	f.press()
	f.moveTo(10, f.target)

	esc := event.NewKeyEvent(event.EventKeyDown, key.Key{Code: key.KeyEscape})
	if !f.session.Handle(esc) {
		t.Fatal("Escape must be consumed during a drag")
	}

	want := []event.EventType{
		event.EventDragStart,
		event.EventDrag, event.EventDragEnter, event.EventDragOver,
		event.EventDragLeave,
		event.EventDragEnd,
	}
	if got := f.types(); !slices.Equal(got, want) {
		t.Fatalf("events = %v, want %v", got, want)
	}
	if got := f.entry(t, event.EventDragEnd).data.DropEffect(); got != datatransfer.DropEffectNone {
		t.Errorf("dragend dropEffect = %q, want none", got)
	}
	if f.session.Active() {
		t.Error("session active after Escape")
	}

	if !f.moveTo(12, f.target) {
		t.Error("the pointer stays swallowed until the button is released")
	}
	if !f.release(12, f.target) {
		t.Error("the release that ends a canceled drag must be consumed")
	}
	if !f.session.Handle(dndMouse(event.EventClick, 12, f.target)) {
		t.Error("the click after a drag must be swallowed")
	}
	if f.moveTo(14, f.target) {
		t.Error("the page gets the pointer again after the release")
	}
	if got := len(f.log); got != len(want) {
		t.Errorf("logged %d events, want %d", got, len(want))
	}
}

func TestDragSessionEscapeIgnoredWithoutDrag(t *testing.T) {
	f := newDndFixture()

	esc := event.NewKeyEvent(event.EventKeyDown, key.Key{Code: key.KeyEscape})
	if f.session.Handle(esc) {
		t.Error("Escape without a drag must reach the page")
	}
}

func TestDragSessionCancelOnBlur(t *testing.T) {
	f := newDndFixture()
	f.acceptDrops()

	f.press()
	f.moveTo(10, f.target)
	f.session.Cancel()

	if got := f.log[len(f.log)-1].typ; got != event.EventDragEnd {
		t.Errorf("last event = %s, want dragend", got)
	}
	if got := f.entry(t, event.EventDragEnd).data.DropEffect(); got != datatransfer.DropEffectNone {
		t.Errorf("dragend dropEffect = %q, want none", got)
	}
}

func TestDragSessionRetargetFiresEnterThenLeave(t *testing.T) {
	f := newDndFixture()

	f.press()
	f.moveTo(10, f.target)
	f.log = nil
	f.moveTo(20, f.other)

	want := []event.EventType{
		event.EventDrag, event.EventDragEnter, event.EventDragLeave, event.EventDragOver,
	}
	if got := f.types(); !slices.Equal(got, want) {
		t.Fatalf("events = %v, want %v", got, want)
	}
	if f.log[1].id != "other" || f.log[2].id != "target" {
		t.Errorf("enter/leave targets = %q/%q, want other/target", f.log[1].id, f.log[2].id)
	}
}

func TestDragSessionStoreModesGuardWrites(t *testing.T) {
	f := newDndFixture()
	f.acceptDrops()

	var (
		overRead   string
		overTypes  []string
		dropRead   string
		dropEffect datatransfer.DropEffect
	)
	f.hook[event.EventDragStart] = func(ev *event.DragEvent) {
		ev.DataTransfer().SetData("text/plain", "payload")
	}
	f.hook[event.EventDragOver] = func(ev *event.DragEvent) {
		ev.DataTransfer().SetData("text/plain", "tampered")
		ev.DataTransfer().SetData("text/x-extra", "extra")
		overRead = ev.DataTransfer().GetData("text/plain")
		overTypes = ev.DataTransfer().Types()
		ev.PreventDefault()
	}
	f.hook[event.EventDrop] = func(ev *event.DragEvent) {
		ev.DataTransfer().SetData("text/plain", "tampered")
		dropRead = ev.DataTransfer().GetData("text/plain")
		ev.PreventDefault()
	}

	f.press()
	f.moveTo(10, f.target)
	f.release(10, f.target)
	dropEffect = f.entry(t, event.EventDragEnd).data.DropEffect()

	if overRead != "" {
		t.Errorf("GetData in dragover = %q, want empty", overRead)
	}
	if !slices.Equal(overTypes, []string{"text/plain"}) {
		t.Errorf("Types in dragover = %v, want [text/plain]", overTypes)
	}
	if dropRead != "payload" {
		t.Errorf("GetData in drop = %q, want the original payload", dropRead)
	}
	if dropEffect == datatransfer.DropEffectNone {
		t.Error("an accepted drop must end with a drop effect")
	}
}

func TestDragSessionThreshold(t *testing.T) {
	for _, tc := range []struct {
		name      string
		threshold float32
		x         float32
		want      bool
	}{
		{name: "below", threshold: 4, x: 3, want: false},
		{name: "at", threshold: 4, x: 4, want: true},
		{name: "cell", threshold: 1, x: 1, want: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newDndFixture()
			f.session.Threshold = tc.threshold

			f.press()
			f.moveTo(tc.x, f.target)

			if got := f.session.Active(); got != tc.want {
				t.Errorf("Active() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestDragSessionPressRules(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(f *dndFixture) (hit dom.Node, down *event.MouseEvent)
		want  bool
	}{
		{
			name: "draggable",
			setup: func(f *dndFixture) (dom.Node, *event.MouseEvent) {
				return f.source, dndMouse(event.EventMouseDown, 0, f.source)
			},
			want: true,
		},
		{
			name: "not draggable",
			setup: func(f *dndFixture) (dom.Node, *event.MouseEvent) {
				return f.target, dndMouse(event.EventMouseDown, 0, f.target)
			},
		},
		{
			name: "descendant of a draggable",
			setup: func(f *dndFixture) (dom.Node, *event.MouseEvent) {
				child := f.doc.CreateElement("child")
				f.source.AppendChild(child)

				return child, dndMouse(event.EventMouseDown, 0, child)
			},
			want: true,
		},
		{
			name: "prevented mousedown",
			setup: func(f *dndFixture) (dom.Node, *event.MouseEvent) {
				down := dndMouse(event.EventMouseDown, 0, f.source)
				down.PreventDefault()

				return f.source, down
			},
		},
		{
			name: "secondary button",
			setup: func(f *dndFixture) (dom.Node, *event.MouseEvent) {
				down := dndMouse(event.EventMouseDown, 0, f.source)
				down.Button = mouse.ButtonRight

				return f.source, down
			},
		},
		{
			name: "draggable false",
			setup: func(f *dndFixture) (dom.Node, *event.MouseEvent) {
				f.source.SetDraggable(false)

				return f.source, dndMouse(event.EventMouseDown, 0, f.source)
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newDndFixture()
			hit, down := tc.setup(f)

			f.session.Press(hit, down)
			f.moveTo(10, f.target)

			if got := f.session.Active(); got != tc.want {
				t.Errorf("Active() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestDragSessionReleaseBeforeThresholdDisarms(t *testing.T) {
	f := newDndFixture()

	f.press()
	if f.release(1, f.source) {
		t.Error("a release before the threshold must reach the page")
	}
	if f.moveTo(10, f.target) {
		t.Error("a later move must not start a drag from a released press")
	}
	if len(f.log) != 0 {
		t.Errorf("events = %v, want none", f.types())
	}
}

func TestDragSessionSwallowsPointerEventsDuringDrag(t *testing.T) {
	f := newDndFixture()

	f.press()
	pointer := event.NewPointerEvent(event.EventPointerMove, event.PointerEventInit{})
	if f.session.Handle(pointer) {
		t.Error("pointer events must flow before the drag starts")
	}

	f.moveTo(10, f.target)
	if !f.session.Handle(pointer) {
		t.Error("pointer events must be swallowed during the drag")
	}
}

func TestSelectionDragSkipsDraggablePress(t *testing.T) {
	f := newDragFixture()
	f.plain.SetDraggable(true)

	f.mouse(event.EventMouseDown, f.plainText, f.plainText, 2)

	if f.drag.anchor != nil {
		t.Error("pressing a draggable element must not start a text selection")
	}
	if f.doc.Selection().RangeCount() != 0 {
		t.Error("pressing a draggable element must not create a selection")
	}
}

func TestDragSessionExternalDropDeliversFiles(t *testing.T) {
	f := newDndFixture()
	f.session.Hit = func(geom.Point) dom.Node { return f.target }
	f.acceptDrops()

	var (
		overFiles int
		overTypes []string
		dropFiles []*blob.File
	)
	file := blob.NewFile([]byte("hello"), "a.txt", blob.FileOptions{Type: "text/plain"})

	f.hook[event.EventDragOver] = func(ev *event.DragEvent) {
		overFiles = len(ev.DataTransfer().Files())
		overTypes = ev.DataTransfer().Types()
		ev.PreventDefault()
	}
	f.hook[event.EventDrop] = func(ev *event.DragEvent) {
		dropFiles = ev.DataTransfer().Files()
		ev.PreventDefault()
	}

	at := geom.Point{X: 5, Y: 5}
	f.session.ExternalEnter(at, []*blob.File{file})

	if !f.session.Active() {
		t.Fatal("external drag is not active after ExternalEnter")
	}

	f.session.ExternalOver(geom.Point{X: 6, Y: 5})
	f.session.ExternalDrop(geom.Point{X: 6, Y: 5}, nil)

	want := []event.EventType{
		event.EventDragEnter, event.EventDragOver,
		event.EventDragOver,
		event.EventDragOver,
		event.EventDrop,
	}
	if got := f.types(); !slices.Equal(got, want) {
		t.Fatalf("events = %v, want %v", got, want)
	}
	if overFiles != 0 {
		t.Errorf("Files() in dragover = %d, want 0", overFiles)
	}
	if !slices.Contains(overTypes, "Files") {
		t.Errorf("Types in dragover = %v, want Files", overTypes)
	}
	if len(dropFiles) != 1 || dropFiles[0] != file {
		t.Errorf("Files() in drop = %v, want the dropped file", dropFiles)
	}
	if f.entry(t, event.EventDrop).mode != datatransfer.ModeReadOnly {
		t.Error("drop must see a read-only store")
	}
	if f.store.Mode() != datatransfer.ModeDisabled {
		t.Errorf("store mode after drop = %v, want disabled", f.store.Mode())
	}
	if f.session.Active() {
		t.Error("session active after ExternalDrop")
	}
}

func TestDragSessionExternalEnterWithoutFilesAdvertisesFiles(t *testing.T) {
	f := newDndFixture()
	f.session.Hit = func(geom.Point) dom.Node { return f.target }

	var (
		enterTypes []string
		overTypes  []string
		overFiles  []*blob.File
		dropFiles  []*blob.File
	)
	real := []*blob.File{
		blob.NewFile([]byte("a"), "a.txt", blob.FileOptions{}),
		blob.NewFile([]byte("b"), "b.txt", blob.FileOptions{}),
	}

	f.hook[event.EventDragEnter] = func(ev *event.DragEvent) {
		enterTypes = ev.DataTransfer().Types()
	}
	f.hook[event.EventDragOver] = func(ev *event.DragEvent) {
		overTypes = ev.DataTransfer().Types()
		overFiles = ev.DataTransfer().Files()

		if slices.Contains(overTypes, "Files") {
			ev.PreventDefault()
		}
	}
	f.hook[event.EventDrop] = func(ev *event.DragEvent) {
		dropFiles = ev.DataTransfer().Files()
		ev.PreventDefault()
	}

	f.session.ExternalEnter(geom.Point{X: 1}, nil)
	f.session.ExternalOver(geom.Point{X: 2})

	if want := []string{"Files"}; !slices.Equal(enterTypes, want) {
		t.Errorf("dragenter Types() = %v, want %v", enterTypes, want)
	}
	if want := []string{"Files"}; !slices.Equal(overTypes, want) {
		t.Errorf("dragover Types() = %v, want %v", overTypes, want)
	}
	if overFiles != nil {
		t.Errorf("dragover Files() = %v, want nil", overFiles)
	}

	f.session.ExternalDrop(geom.Point{X: 2}, real)

	if !slices.Equal(dropFiles, real) {
		t.Errorf("drop Files() = %v, want only the dropped files", dropFiles)
	}
	if f.entry(t, event.EventDrop).mode != datatransfer.ModeReadOnly {
		t.Error("drop must see a read-only store")
	}
	if f.session.Active() {
		t.Error("session active after ExternalDrop")
	}
}

func TestDragSessionExternalLeaveFiresDragLeave(t *testing.T) {
	f := newDndFixture()
	f.session.Hit = func(geom.Point) dom.Node { return f.target }

	f.session.ExternalEnter(geom.Point{X: 1}, nil)
	f.session.ExternalLeave()

	want := []event.EventType{event.EventDragEnter, event.EventDragOver, event.EventDragLeave}
	if got := f.types(); !slices.Equal(got, want) {
		t.Fatalf("events = %v, want %v", got, want)
	}
	if f.session.Active() {
		t.Error("session active after ExternalLeave")
	}
}

func TestDragSessionExternalDropWithoutEnter(t *testing.T) {
	f := newDndFixture()
	f.session.Hit = func(geom.Point) dom.Node { return f.target }
	f.acceptDrops()

	file := blob.NewFile([]byte("x"), "x.txt", blob.FileOptions{})
	f.session.ExternalDrop(geom.Point{X: 2}, []*blob.File{file})

	if got := f.log[len(f.log)-1].typ; got != event.EventDrop {
		t.Errorf("last event = %s, want drop; log = %v", got, f.types())
	}
}

func TestDragSessionExternalRejectedDropFiresDragLeave(t *testing.T) {
	f := newDndFixture()
	f.session.Hit = func(geom.Point) dom.Node { return f.target }

	f.session.ExternalDrop(geom.Point{X: 2}, nil)

	want := []event.EventType{
		event.EventDragEnter, event.EventDragOver,
		event.EventDragOver,
		event.EventDragLeave,
	}
	if got := f.types(); !slices.Equal(got, want) {
		t.Fatalf("events = %v, want %v", got, want)
	}
}

func TestDragSessionExternalIgnoredDuringInternalDrag(t *testing.T) {
	f := newDndFixture()

	f.press()
	f.moveTo(10, f.target)
	f.log = nil

	f.session.ExternalEnter(geom.Point{X: 1}, nil)

	if len(f.log) != 0 {
		t.Errorf("events = %v, want none", f.types())
	}
}

func TestEffectFor(t *testing.T) {
	for _, tc := range []struct {
		allowed datatransfer.EffectAllowed
		want    datatransfer.DropEffect
	}{
		{datatransfer.EffectAllowedUninitialized, datatransfer.DropEffectCopy},
		{datatransfer.EffectAllowedAll, datatransfer.DropEffectCopy},
		{datatransfer.EffectAllowedCopy, datatransfer.DropEffectCopy},
		{datatransfer.EffectAllowedCopyMove, datatransfer.DropEffectCopy},
		{datatransfer.EffectAllowedLink, datatransfer.DropEffectLink},
		{datatransfer.EffectAllowedLinkMove, datatransfer.DropEffectLink},
		{datatransfer.EffectAllowedMove, datatransfer.DropEffectMove},
		{datatransfer.EffectAllowedNone, datatransfer.DropEffectNone},
	} {
		if got := effectFor(tc.allowed); got != tc.want {
			t.Errorf("effectFor(%q) = %q, want %q", tc.allowed, got, tc.want)
		}
	}
}

// dndGhostBounds is the border box the ghost tests give the drag source.
var dndGhostBounds = geom.Rect{
	Origin: geom.Point{X: 10, Y: 20},
	Size:   geom.Size{Width: 100, Height: 50},
}

// ghostFixture returns a fixture whose source reports dndGhostBounds.
func ghostFixture() *dndFixture {
	f := newDndFixture()
	f.acceptDrops()
	f.session.Bounds = func(el dom.Element) (geom.Rect, bool) {
		return dndGhostBounds, el == f.source
	}

	return f
}

// pressAt arms a drag with the primary button down at at.
func (f *dndFixture) pressAt(at geom.Point) {
	down := event.NewMouseEvent(event.EventMouseDown, at, mouse.ButtonLeft, 0)
	down.Hit.Target = f.source
	f.session.Press(f.source, down)
}

// moveAt feeds a mouse move at at over the target.
func (f *dndFixture) moveAt(at geom.Point) bool {
	move := event.NewMouseEvent(event.EventMouseMove, at, mouse.ButtonLeft, 0)
	move.Hit.Target = f.target
	move.Buttons = event.ButtonsPrimary

	return f.session.Handle(move)
}

func TestDragSessionGhostKeepsPressedSpotUnderPointer(t *testing.T) {
	f := ghostFixture()
	f.pressAt(geom.Point{X: 15, Y: 25})

	if _, ok := f.session.Ghost(); ok {
		t.Fatal("pending drag already has a ghost")
	}

	f.moveAt(geom.Point{X: 50, Y: 60})

	ghost, ok := f.session.Ghost()
	if !ok {
		t.Fatal("running drag has no ghost")
	}

	if ghost.Element != f.source {
		t.Errorf("ghost element = %v, want the source", ghost.Element)
	}

	if want := (geom.Point{X: 45, Y: 55}); ghost.Origin != want {
		t.Errorf("ghost origin = %v, want %v", ghost.Origin, want)
	}

	if ghost.Opacity != ghostOpacity {
		t.Errorf("ghost opacity = %v, want %v", ghost.Opacity, ghostOpacity)
	}
}

func TestDragSessionGhostFollowsPointer(t *testing.T) {
	f := ghostFixture()
	f.pressAt(geom.Point{X: 15, Y: 25})
	f.moveAt(geom.Point{X: 50, Y: 60})
	f.moveAt(geom.Point{X: 80, Y: 90})

	ghost, ok := f.session.Ghost()
	if !ok {
		t.Fatal("running drag has no ghost")
	}

	if want := (geom.Point{X: 75, Y: 85}); ghost.Origin != want {
		t.Errorf("ghost origin = %v, want %v", ghost.Origin, want)
	}
}

func TestDragSessionGhostHotspotClampsToSource(t *testing.T) {
	tests := []struct {
		name  string
		press geom.Point
		want  geom.Point
	}{
		{name: "before origin", press: geom.Point{}, want: geom.Point{}},
		{
			name:  "past far corner",
			press: geom.Point{X: 500, Y: 500},
			want:  geom.Point{X: 100, Y: 50},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := ghostFixture()
			f.pressAt(tt.press)

			at := geom.Point{X: tt.press.X + 10, Y: tt.press.Y + 10}
			f.moveAt(at)

			ghost, ok := f.session.Ghost()
			if !ok {
				t.Fatal("running drag has no ghost")
			}

			got := geom.Point{X: at.X - ghost.Origin.X, Y: at.Y - ghost.Origin.Y}
			if got != tt.want {
				t.Errorf("hotspot = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestDragSessionGhostWithoutBoundsUsesTopLeft(t *testing.T) {
	f := newDndFixture()
	f.acceptDrops()
	f.pressAt(geom.Point{X: 15, Y: 25})
	f.moveAt(geom.Point{X: 50, Y: 60})

	ghost, ok := f.session.Ghost()
	if !ok || ghost.Origin != (geom.Point{X: 50, Y: 60}) {
		t.Errorf("ghost = %+v, %v; want origin at the pointer", ghost, ok)
	}
}

func TestDragSessionGhostCustomDragImageOverridesDefault(t *testing.T) {
	f := ghostFixture()
	f.hook[event.EventDragStart] = func(ev *event.DragEvent) {
		ev.DataTransfer().SetDragImage(f.other, 3, 4)
	}

	f.pressAt(geom.Point{X: 15, Y: 25})
	f.moveAt(geom.Point{X: 50, Y: 60})

	ghost, ok := f.session.Ghost()
	if !ok {
		t.Fatal("running drag has no ghost")
	}

	if ghost.Element != f.other {
		t.Errorf("ghost element = %v, want the custom image", ghost.Element)
	}

	if want := (geom.Point{X: 47, Y: 56}); ghost.Origin != want {
		t.Errorf("ghost origin = %v, want %v", ghost.Origin, want)
	}
}

func TestDragSessionGhostIgnoresDragImageAfterDragStart(t *testing.T) {
	f := ghostFixture()
	f.hook[event.EventDragOver] = func(ev *event.DragEvent) {
		ev.PreventDefault()
		ev.DataTransfer().SetDragImage(f.other, 3, 4)
	}

	f.pressAt(geom.Point{X: 15, Y: 25})
	f.moveAt(geom.Point{X: 50, Y: 60})

	ghost, _ := f.session.Ghost()
	if ghost.Element != f.source {
		t.Errorf("ghost element = %v, want the source", ghost.Element)
	}
}

func TestDragSessionGhostClearsWhenDragEnds(t *testing.T) {
	tests := []struct {
		name string
		end  func(*dndFixture)
	}{
		{name: "drop", end: func(f *dndFixture) { f.release(50, f.target) }},
		{name: "cancel", end: func(f *dndFixture) { f.session.Cancel() }},
		{
			name: "escape",
			end: func(f *dndFixture) {
				esc := event.NewKeyEvent(event.EventKeyDown, key.Key{Code: key.KeyEscape})
				f.session.Handle(esc)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := ghostFixture()
			f.pressAt(geom.Point{X: 15, Y: 25})
			f.moveAt(geom.Point{X: 50, Y: 60})

			if _, ok := f.session.Ghost(); !ok {
				t.Fatal("running drag has no ghost")
			}

			tt.end(f)

			if ghost, ok := f.session.Ghost(); ok {
				t.Errorf("ghost %+v survived the end of the drag", ghost)
			}
		})
	}
}

func TestDragSessionGhostAbsentWhenDragStartCanceled(t *testing.T) {
	f := ghostFixture()
	f.hook[event.EventDragStart] = func(ev *event.DragEvent) { ev.PreventDefault() }

	f.pressAt(geom.Point{X: 15, Y: 25})
	f.moveAt(geom.Point{X: 50, Y: 60})

	if _, ok := f.session.Ghost(); ok {
		t.Error("a canceled dragstart left a ghost")
	}
}

func TestDragSessionGhostAbsentForExternalDrag(t *testing.T) {
	f := ghostFixture()
	f.session.ExternalEnter(geom.Point{X: 5, Y: 5}, nil)

	if _, ok := f.session.Ghost(); ok {
		t.Error("an external drag has an in-app ghost")
	}
}

// dndViewport is the viewport the outbound tests give the session.
var dndViewport = geom.Size{Width: 200, Height: 100}

// outboundProbe records the drags a session hands to the OS.
type outboundProbe struct {
	reqs   []OutboundDragRequest
	finish func(datatransfer.DropEffect)
	accept bool
}

// outboundFixture returns a ghost fixture with a viewport whose source drags
// text, and a probe standing in for the OS.
func outboundFixture(accept bool) (*dndFixture, *outboundProbe) {
	f := ghostFixture()
	probe := &outboundProbe{accept: accept}

	f.session.Viewport = func() geom.Size { return dndViewport }
	f.session.Outbound = func(
		req OutboundDragRequest,
		finish func(datatransfer.DropEffect),
	) bool {
		probe.reqs = append(probe.reqs, req)
		probe.finish = finish

		return probe.accept
	}
	f.hook[event.EventDragStart] = func(ev *event.DragEvent) {
		ev.DataTransfer().SetData("text/plain", "payload")
		ev.DataTransfer().SetEffectAllowed(datatransfer.EffectAllowedCopy)
	}

	return f, probe
}

// startOutbound runs the drag inside the viewport, then past its right edge.
func (f *dndFixture) startOutbound() {
	f.pressAt(geom.Point{X: 15, Y: 25})
	f.moveAt(geom.Point{X: 50, Y: 60})
	f.moveAt(geom.Point{X: 250, Y: 60})
}

func TestDragSessionOutboundHandsDragToOS(t *testing.T) {
	f, probe := outboundFixture(true)

	f.startOutbound()

	if len(probe.reqs) != 1 {
		t.Fatalf("Outbound called %d times, want 1", len(probe.reqs))
	}

	req := probe.reqs[0]
	if req.Source != f.source {
		t.Errorf("request source = %v, want the drag source", req.Source)
	}
	if want := (geom.Point{X: 250, Y: 60}); req.Position != want {
		t.Errorf("request position = %v, want %v", req.Position, want)
	}
	if want := (geom.Point{X: 5, Y: 5}); req.Hotspot != want {
		t.Errorf("request hotspot = %v, want %v", req.Hotspot, want)
	}
	if req.Allowed != datatransfer.EffectAllowedCopy {
		t.Errorf("request allowed = %q, want copy", req.Allowed)
	}
	if len(req.Entries) != 1 || req.Entries[0].Type != "text/plain" ||
		req.Entries[0].Data != "payload" {
		t.Errorf("request entries = %+v, want one text/plain payload", req.Entries)
	}

	if !f.session.Active() {
		t.Error("session is idle while the OS runs the drag")
	}
	if ghost, ok := f.session.Ghost(); ok {
		t.Errorf("ghost %+v still shown while the OS floats the drag", ghost)
	}

	wantTypes := []event.EventType{
		event.EventDragStart,
		event.EventDrag, event.EventDragEnter, event.EventDragOver,
		event.EventDragLeave,
	}
	if got := f.types(); !slices.Equal(got, wantTypes) {
		t.Fatalf("events = %v, want %v", got, wantTypes)
	}
	if got := f.entry(t, event.EventDragLeave).id; got != "target" {
		t.Errorf("dragleave target = %q, want target", got)
	}
}

func TestDragSessionOutboundSwallowsPointerWhileOSRuns(t *testing.T) {
	f, probe := outboundFixture(true)
	f.startOutbound()
	f.log = nil

	if !f.moveAt(geom.Point{X: 260, Y: 60}) {
		t.Error("a move during the OS drag must be consumed")
	}
	if !f.release(260, f.target) {
		t.Error("a release during the OS drag must be consumed")
	}
	if !f.session.Handle(event.NewPointerEvent(event.EventPointerMove, event.PointerEventInit{})) {
		t.Error("a pointer event during the OS drag must be consumed")
	}
	if len(probe.reqs) != 1 {
		t.Errorf("Outbound called %d times, want 1", len(probe.reqs))
	}
	if len(f.log) != 0 {
		t.Errorf("events during the OS drag = %v, want none", f.types())
	}
	if !f.session.Active() {
		t.Error("a release during the OS drag ended the session")
	}
}

func TestDragSessionFinishOutboundFiresDragEnd(t *testing.T) {
	tests := []struct {
		name   string
		effect datatransfer.DropEffect
	}{
		{"copy", datatransfer.DropEffectCopy},
		{"move", datatransfer.DropEffectMove},
		{"none", datatransfer.DropEffectNone},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f, probe := outboundFixture(true)
			f.startOutbound()
			f.log = nil

			probe.finish(tc.effect)

			if got := f.types(); !slices.Equal(got, []event.EventType{event.EventDragEnd}) {
				t.Fatalf("events = %v, want one dragend", got)
			}

			end := f.entry(t, event.EventDragEnd)
			if end.id != "source" {
				t.Errorf("dragend target = %q, want source", end.id)
			}
			if end.mode != datatransfer.ModeProtected {
				t.Errorf("dragend store mode = %v, want protected", end.mode)
			}
			if got := end.data.DropEffect(); got != tc.effect {
				t.Errorf("dragend dropEffect = %q, want %q", got, tc.effect)
			}
			if f.store.Mode() != datatransfer.ModeDisabled {
				t.Errorf("final store mode = %v, want disabled", f.store.Mode())
			}
			if got := end.data.GetData("text/plain"); got != "" {
				t.Errorf("GetData after the drag = %q, want empty", got)
			}
			if f.session.Active() {
				t.Error("session still active after the OS drag finished")
			}
			if _, ok := f.session.Ghost(); ok {
				t.Error("ghost shown after the OS drag finished")
			}
		})
	}
}

func TestDragSessionFinishOutboundSwallowsTheMissedRelease(t *testing.T) {
	f, probe := outboundFixture(true)
	f.startOutbound()
	probe.finish(datatransfer.DropEffectCopy)

	if !f.release(250, f.target) {
		t.Error("the release the OS swallowed must not reach the document")
	}
	if f.moveAt(geom.Point{X: 10, Y: 10}) {
		t.Error("a move after the release must not be consumed")
	}
	if f.session.Active() {
		t.Error("session active after the release")
	}
}

func TestDragSessionFinishOutboundIsOneShot(t *testing.T) {
	f, probe := outboundFixture(true)
	f.startOutbound()
	first := probe.finish
	first(datatransfer.DropEffectCopy)

	f.release(250, f.target)
	f.log = nil

	first(datatransfer.DropEffectMove)

	f.startOutbound()
	if len(probe.reqs) != 2 {
		t.Fatalf("Outbound called %d times, want 2", len(probe.reqs))
	}

	first(datatransfer.DropEffectLink)

	if slices.Contains(f.types(), event.EventDragEnd) {
		t.Fatalf("a stale finish ended the next drag; events = %v", f.types())
	}
	if !f.session.Active() {
		t.Error("a stale finish cleared the next drag")
	}

	probe.finish(datatransfer.DropEffectMove)

	if got := f.entry(t, event.EventDragEnd).data.DropEffect(); got != datatransfer.DropEffectMove {
		t.Errorf("dragend dropEffect = %q, want move", got)
	}
}

func TestDragSessionOutboundRejectedStaysInApp(t *testing.T) {
	f, probe := outboundFixture(false)
	f.startOutbound()

	if len(probe.reqs) != 1 {
		t.Fatalf("Outbound called %d times, want 1", len(probe.reqs))
	}
	if !f.session.Active() {
		t.Fatal("a rejected hand-off ended the drag")
	}
	if _, ok := f.session.Ghost(); !ok {
		t.Error("a rejected hand-off hid the ghost")
	}

	f.hook[event.EventDrop] = func(ev *event.DragEvent) { ev.PreventDefault() }
	f.log = nil
	f.moveAt(geom.Point{X: 60, Y: 60})
	f.release(60, f.target)

	wantTail := []event.EventType{event.EventDrop, event.EventDragEnd}
	got := f.types()
	if len(got) < len(wantTail) || !slices.Equal(got[len(got)-2:], wantTail) {
		t.Fatalf("events = %v, want a drop then dragend at the end", got)
	}
	if got := f.entry(t, event.EventDragEnd).data.DropEffect(); got != datatransfer.DropEffectCopy {
		t.Errorf("dragend dropEffect = %q, want copy", got)
	}
}

func TestDragSessionOutboundNeedsData(t *testing.T) {
	f, probe := outboundFixture(true)
	f.hook[event.EventDragStart] = nil

	f.startOutbound()

	if len(probe.reqs) != 0 {
		t.Errorf("Outbound called %d times for a drag without data, want 0", len(probe.reqs))
	}
	if _, ok := f.session.Ghost(); !ok {
		t.Error("a drag without data lost its in-app ghost")
	}
}

func TestDragSessionOutboundNeedsHostSupport(t *testing.T) {
	tests := []struct {
		name  string
		setup func(*DragSession)
	}{
		{"no outbound", func(s *DragSession) { s.Outbound = nil }},
		{"no viewport", func(s *DragSession) { s.Viewport = nil }},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f, probe := outboundFixture(true)
			tc.setup(f.session)

			f.startOutbound()

			if len(probe.reqs) != 0 {
				t.Errorf("Outbound called %d times, want 0", len(probe.reqs))
			}
			if _, ok := f.session.Ghost(); !ok {
				t.Error("the drag lost its in-app ghost")
			}
		})
	}
}

func TestDragSessionOutboundViewportEdges(t *testing.T) {
	tests := []struct {
		name string
		at   geom.Point
		out  bool
	}{
		{"inside", geom.Point{X: 199, Y: 99}, false},
		{"right edge", geom.Point{X: 200, Y: 50}, true},
		{"bottom edge", geom.Point{X: 50, Y: 100}, true},
		{"left of origin", geom.Point{X: -1, Y: 50}, true},
		{"above origin", geom.Point{X: 50, Y: -1}, true},
		{"origin", geom.Point{}, false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f, probe := outboundFixture(true)
			f.pressAt(geom.Point{X: 15, Y: 25})
			f.moveAt(geom.Point{X: 50, Y: 60})
			f.moveAt(tc.at)

			if got := len(probe.reqs) == 1; got != tc.out {
				t.Errorf("handed to the OS at %v = %v, want %v", tc.at, got, tc.out)
			}
		})
	}
}

func TestDragSessionCancelIgnoresOutboundDrag(t *testing.T) {
	f, probe := outboundFixture(true)
	f.startOutbound()
	f.log = nil

	f.session.Cancel()

	if len(f.log) != 0 {
		t.Errorf("Cancel fired %v during the OS drag, want nothing", f.types())
	}
	if !f.session.Active() {
		t.Error("Cancel ended the OS drag")
	}

	probe.finish(datatransfer.DropEffectNone)

	if f.session.Active() {
		t.Error("the OS drag did not end")
	}
}

// BenchmarkDragSessionMoveOver measures one mouse move of a running drag:
// the session fires drag on the source and dragover on the accepting target.
func BenchmarkDragSessionMoveOver(b *testing.B) {
	f := newDndFixture()
	f.acceptDrops()

	f.press()
	f.moveTo(dndThreshold, f.target)

	moves := [2]*event.MouseEvent{
		dndMouse(event.EventMouseMove, dndThreshold+1, f.target),
		dndMouse(event.EventMouseMove, dndThreshold+2, f.target),
	}

	b.ReportAllocs()
	b.ResetTimer()

	for i := range b.N {
		f.log = f.log[:0]
		f.session.Handle(moves[i%len(moves)])
	}
}

func TestDragSessionOutboundWhenTheFirstMoveLeavesTheViewport(t *testing.T) {
	f, probe := outboundFixture(true)

	f.pressAt(geom.Point{X: 15, Y: 25})
	f.moveAt(geom.Point{X: 250, Y: 60})

	if len(probe.reqs) != 1 {
		t.Fatalf("Outbound called %d times, want 1", len(probe.reqs))
	}

	if _, ok := f.session.Ghost(); ok {
		t.Error("ghost shown while the OS runs the drag")
	}

	probe.finish(datatransfer.DropEffectCopy)

	got := f.types()
	if len(got) == 0 || got[len(got)-1] != event.EventDragEnd {
		t.Errorf("events = %v, want dragend last", got)
	}
}
