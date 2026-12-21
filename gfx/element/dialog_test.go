package element_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/style"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
)

// dialogScene is a dialog with a focusable child and an outside sibling in a
// headless document.
type dialogScene struct {
	env     *gfxtest.Environment
	doc     dom.Document
	dialog  *element.DialogElement
	inside  *element.ButtonElement
	outside *element.ButtonElement
}

func newDialogScene(t *testing.T) *dialogScene {
	t.Helper()

	env := gfxtest.New(t, gfxtest.Config{})
	doc := env.Window.Document()

	inside := element.Button("inside")
	dialog := element.Dialog(inside)
	outside := element.Button("outside")

	doc.Body().AppendChild(outside)
	doc.Body().AppendChild(dialog)
	env.Flush()

	return &dialogScene{
		env:     env,
		doc:     doc,
		dialog:  dialog,
		inside:  inside,
		outside: outside,
	}
}

func (s *dialogScene) inTopLayer() bool {
	return slices.Contains(slices.Collect(internaldom.TopLayer(s.doc)), dom.Element(s.dialog))
}

func (s *dialogScene) record(types ...event.EventType) *[]string {
	var got []string

	for _, typ := range types {
		s.dialog.AddEventListener(typ, func(ev dom.Event) {
			got = append(got, string(ev.Type()))
		})
	}

	return &got
}

func TestDialogClosedByDefault(t *testing.T) {
	s := newDialogScene(t)

	if s.dialog.Open() {
		t.Error("dialog opened on connect")
	}

	if _, ok := s.dialog.GetBoundingClientRect(); ok {
		t.Error("closed dialog is rendered")
	}

	if s.inTopLayer() {
		t.Error("closed dialog is in the top layer")
	}

	if internaldom.IsInert(s.outside) {
		t.Error("closed dialog made the document inert")
	}
}

func TestDialogShowIsNonModal(t *testing.T) {
	s := newDialogScene(t)
	got := s.record(event.EventBeforeToggle, event.EventToggle)

	s.dialog.Show()
	s.dialog.Show()
	s.env.Flush()

	if !s.dialog.Open() {
		t.Fatal("Show did not open the dialog")
	}

	if _, ok := s.dialog.GetBoundingClientRect(); !ok {
		t.Error("open dialog is not rendered")
	}

	if s.inTopLayer() || internaldom.IsInert(s.outside) || internaldom.IsModalDialog(s.dialog) {
		t.Error("non-modal dialog entered the top layer or made the document inert")
	}

	want := []string{"beforetoggle", "toggle"}
	if !slices.Equal(*got, want) {
		t.Errorf("events = %v, want %v", *got, want)
	}

	if err := s.dialog.ShowModal(); !errors.Is(err, dom.InvalidStateError) {
		t.Errorf("ShowModal on a non-modal dialog = %v, want InvalidStateError", err)
	}
}

func TestDialogShowBeforeToggleVeto(t *testing.T) {
	s := newDialogScene(t)

	s.dialog.AddEventListener(event.EventBeforeToggle, func(ev dom.Event) {
		ev.PreventDefault()
	})

	s.dialog.Show()

	if s.dialog.Open() {
		t.Error("vetoed Show opened the dialog")
	}
}

func TestDialogShowModal(t *testing.T) {
	s := newDialogScene(t)
	got := s.record(event.EventBeforeToggle, event.EventToggle)

	if err := s.dialog.ShowModal(); err != nil {
		t.Fatalf("ShowModal = %v", err)
	}

	if err := s.dialog.ShowModal(); err != nil {
		t.Errorf("second ShowModal = %v, want nil", err)
	}

	s.env.Flush()

	if !s.dialog.Open() || !s.inTopLayer() || !internaldom.IsModalDialog(s.dialog) {
		t.Fatal("modal dialog is not open in the top layer")
	}

	if !internaldom.IsInert(s.outside) {
		t.Error("outside sibling is not inert")
	}

	if internaldom.IsInert(s.inside) {
		t.Error("dialog content is inert")
	}

	scope := s.doc.ActiveScope()
	if scope == nil || scope.Root != dom.Element(s.dialog) {
		t.Error("dialog does not own the focus scope")
	}

	want := []string{"beforetoggle", "toggle"}
	if !slices.Equal(*got, want) {
		t.Errorf("events = %v, want %v", *got, want)
	}
}

func TestDialogModalPseudoStates(t *testing.T) {
	modalOnly := style.S().Width(style.Px(123))
	openOnly := style.S().Height(style.Px(77))
	s := newDialogScene(t)

	s.dialog.SetStyle(style.S().Modal(&modalOnly).Open(&openOnly))
	s.dialog.Show()
	s.env.Flush()

	r, _ := s.dialog.GetBoundingClientRect()
	if r.Size.Height != 77 || r.Size.Width == 123 {
		t.Errorf("non-modal size = %v, want :open without :modal", r.Size)
	}

	s.dialog.Close("")
	s.env.Flush()

	if err := s.dialog.ShowModal(); err != nil {
		t.Fatalf("ShowModal = %v", err)
	}

	s.env.Flush()

	r, _ = s.dialog.GetBoundingClientRect()
	if r.Size.Width != 123 || r.Size.Height != 77 {
		t.Errorf("modal size = %v, want :modal and :open applied", r.Size)
	}
}

func TestDialogShowModalErrors(t *testing.T) {
	s := newDialogScene(t)

	detached := element.NewDialog(s.doc)
	if err := detached.ShowModal(); !errors.Is(err, dom.InvalidStateError) {
		t.Errorf("ShowModal disconnected = %v, want InvalidStateError", err)
	}

	popover := element.NewDialog(s.doc)
	popover.SetPopover(dom.PopoverManual)
	s.doc.Body().AppendChild(popover)

	if err := popover.ShowPopover(dom.PopoverOptions{}); err != nil {
		t.Fatalf("ShowPopover = %v", err)
	}

	if err := popover.ShowModal(); !errors.Is(err, dom.InvalidStateError) {
		t.Errorf("ShowModal on a popover = %v, want InvalidStateError", err)
	}
}

func TestDialogClose(t *testing.T) {
	s := newDialogScene(t)
	root := s.doc.ActiveScope()

	if err := s.dialog.ShowModal(); err != nil {
		t.Fatalf("ShowModal = %v", err)
	}

	s.env.Flush()

	got := s.record(event.EventBeforeToggle, event.EventToggle, event.EventClose)

	s.dialog.Close("done")
	s.env.Flush()

	if s.dialog.Open() || s.inTopLayer() || internaldom.IsInert(s.outside) {
		t.Error("closed dialog stays in the top layer or keeps the document inert")
	}

	if s.doc.ActiveScope() != root {
		t.Error("focus scope not restored")
	}

	if s.dialog.ReturnValue() != "done" {
		t.Errorf("ReturnValue = %q, want done", s.dialog.ReturnValue())
	}

	want := []string{"beforetoggle", "close", "toggle"}
	if !slices.Equal(*got, want) {
		t.Errorf("events = %v, want %v", *got, want)
	}

	if err := s.dialog.ShowModal(); err != nil {
		t.Fatalf("reopen ShowModal = %v", err)
	}

	s.dialog.Close("")

	if s.dialog.ReturnValue() != "done" {
		t.Errorf("empty Close changed ReturnValue to %q", s.dialog.ReturnValue())
	}
}

func TestDialogEscapeClosesModal(t *testing.T) {
	tests := []struct {
		name     string
		closedBy dom.DialogClosedBy
		wantOpen bool
	}{
		{name: "auto", closedBy: dom.DialogClosedByAuto, wantOpen: false},
		{name: "any", closedBy: dom.DialogClosedByAny, wantOpen: false},
		{name: "closerequest", closedBy: dom.DialogClosedByCloseRequest, wantOpen: false},
		{name: "none", closedBy: dom.DialogClosedByNone, wantOpen: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newDialogScene(t)
			s.dialog.SetClosedBy(tt.closedBy)

			if err := s.dialog.ShowModal(); err != nil {
				t.Fatalf("ShowModal = %v", err)
			}

			s.env.Flush()
			s.env.Play("<Esc>")
			s.env.Flush()

			if s.dialog.Open() != tt.wantOpen {
				t.Errorf("Open = %t, want %t", s.dialog.Open(), tt.wantOpen)
			}
		})
	}
}

func TestDialogCancelVeto(t *testing.T) {
	s := newDialogScene(t)
	got := s.record(event.EventCancel, event.EventClose)

	s.dialog.AddEventListener(event.EventCancel, func(ev dom.Event) {
		ev.PreventDefault()
	})

	if err := s.dialog.ShowModal(); err != nil {
		t.Fatalf("ShowModal = %v", err)
	}

	s.env.Flush()
	s.env.Play("<Esc>")
	s.env.Flush()

	if !s.dialog.Open() {
		t.Error("vetoed cancel closed the dialog")
	}

	s.dialog.RequestClose("x")

	if !s.dialog.Open() {
		t.Error("vetoed RequestClose closed the dialog")
	}

	if want := []string{"cancel", "cancel"}; !slices.Equal(*got, want) {
		t.Errorf("events = %v, want %v", *got, want)
	}
}

func TestDialogRequestClose(t *testing.T) {
	s := newDialogScene(t)
	got := s.record(event.EventCancel, event.EventClose)

	s.dialog.RequestClose("ignored")

	if len(*got) != 0 {
		t.Errorf("RequestClose on a closed dialog fired %v", *got)
	}

	s.dialog.Show()
	s.dialog.RequestClose("ok")

	if s.dialog.Open() || s.dialog.ReturnValue() != "ok" {
		t.Errorf("Open = %t, ReturnValue = %q", s.dialog.Open(), s.dialog.ReturnValue())
	}

	if want := []string{"cancel", "close"}; !slices.Equal(*got, want) {
		t.Errorf("events = %v, want %v", *got, want)
	}
}

func TestDialogBackdropClick(t *testing.T) {
	tests := []struct {
		name     string
		closedBy dom.DialogClosedBy
		wantOpen bool
	}{
		{name: "auto", closedBy: dom.DialogClosedByAuto, wantOpen: true},
		{name: "any", closedBy: dom.DialogClosedByAny, wantOpen: false},
		{name: "closerequest", closedBy: dom.DialogClosedByCloseRequest, wantOpen: true},
		{name: "none", closedBy: dom.DialogClosedByNone, wantOpen: true},
	}

	click := func(target dom.Element) {
		target.DispatchEvent(event.NewMouseEvent(
			event.EventClick,
			geom.Point{},
			event.ButtonLeft,
			0,
		))
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newDialogScene(t)
			s.dialog.SetClosedBy(tt.closedBy)

			if err := s.dialog.ShowModal(); err != nil {
				t.Fatalf("ShowModal = %v", err)
			}

			click(s.inside)

			if !s.dialog.Open() {
				t.Fatal("click inside the dialog closed it")
			}

			click(s.dialog)

			if s.dialog.Open() != tt.wantOpen {
				t.Errorf("Open = %t, want %t", s.dialog.Open(), tt.wantOpen)
			}
		})
	}
}

func TestDialogClosedByAttribute(t *testing.T) {
	s := newDialogScene(t)

	for _, mode := range []dom.DialogClosedBy{
		dom.DialogClosedByAny,
		dom.DialogClosedByCloseRequest,
		dom.DialogClosedByNone,
		dom.DialogClosedByAuto,
	} {
		s.dialog.SetClosedBy(mode)

		if s.dialog.ClosedBy() != mode {
			t.Errorf("ClosedBy = %v, want %v", s.dialog.ClosedBy(), mode)
		}
	}

	if s.dialog.HasAttribute("closedby") {
		t.Error("auto left the closedby attribute behind")
	}
}

func TestDialogDisconnectCleansUp(t *testing.T) {
	s := newDialogScene(t)
	root := s.doc.ActiveScope()

	if err := s.dialog.ShowModal(); err != nil {
		t.Fatalf("ShowModal = %v", err)
	}

	s.env.Flush()
	s.doc.Body().RemoveChild(s.dialog)

	if s.inTopLayer() || internaldom.IsInert(s.outside) || s.doc.ActiveScope() != root {
		t.Error("removed dialog left the top layer, modal stack or focus scope behind")
	}

	s.env.Play("<Esc>")
	s.env.Flush()
}

func TestDialogSetPresented(t *testing.T) {
	s := newDialogScene(t)
	fresh := element.NewDialog(s.doc)

	fresh.SetPresented(true, true)

	if fresh.Open() {
		t.Fatal("disconnected dialog opened")
	}

	s.doc.Body().AppendChild(fresh)

	if !fresh.Open() || !internaldom.IsModalDialog(fresh) {
		t.Fatal("pending modal dialog did not open on connect")
	}

	fresh.SetPresented(true, false)

	if !fresh.Open() || internaldom.IsModalDialog(fresh) {
		t.Error("dialog did not reopen non-modally")
	}

	fresh.SetPresented(false, false)

	if fresh.Open() {
		t.Error("SetPresented(false) left the dialog open")
	}
}

func TestDialogScrollTrapping(t *testing.T) {
	d := element.Dialog(element.Box())

	ev := event.NewWheelEvent(geom.Point{X: 10, Y: 10}, 0, 1, 0)
	d.OnWheel(ev)

	if !ev.PropagationStopped() {
		t.Error("expected wheel event to be stopped by the dialog")
	}
}
