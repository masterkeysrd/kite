package engine

import (
	"errors"
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/domtest"
)

// popoverFixture is a document with a popover manager whose macrotasks wait
// for flush, so tests control when toggle events fire.
type popoverFixture struct {
	t        *testing.T
	doc      dom.Document
	host     *domtest.StandaloneHost
	manager  *PopoverManager
	watchers *CloseWatcherManager
	queue    []func()
	log      []string
}

func newPopoverFixture(t *testing.T) *popoverFixture {
	t.Helper()

	doc := internaldom.NewDocument()
	host := domtest.NewStandaloneHost(doc, nil, nil)
	internaldom.BindHost(doc, host)
	host.BindFocus()

	f := &popoverFixture{t: t, doc: doc, host: host}
	f.watchers = NewCloseWatcherManager(host.AssertInTask)
	f.manager = NewPopoverManager(PopoverConfig{
		AssertInTask: host.AssertInTask,
		PostMacro:    func(fn func()) { f.queue = append(f.queue, fn) },
	})
	host.Popovers = f.manager
	host.CloseWatchers = func(opts dom.CloseWatcherOptions) dom.CloseWatcher {
		return f.watchers.New(host, opts)
	}

	return f
}

// popover appends a popover of the given mode under parent and logs its
// toggle events as name:type:old>new.
func (f *popoverFixture) popover(
	name string,
	parent dom.Node,
	mode dom.PopoverMode,
) dom.Element {
	f.t.Helper()

	el := f.doc.CreateElement("div")
	el.SetID(name)
	el.SetPopover(mode)
	parent.AppendChild(el)

	for _, typ := range []event.EventType{event.EventBeforeToggle, event.EventToggle} {
		el.AddEventListener(typ, func(ev dom.Event) {
			te, ok := ev.(*event.ToggleEvent)
			if !ok {
				f.t.Errorf("%s: event %T is not a ToggleEvent", name, ev)

				return
			}

			f.log = append(f.log, name+":"+string(te.Type())+":"+
				te.OldState.String()+">"+te.NewState.String())
		})
	}

	return el
}

func (f *popoverFixture) box(parent dom.Node) dom.Element {
	el := f.doc.CreateElement("div")
	parent.AppendChild(el)

	return el
}

func (f *popoverFixture) show(el dom.Element, source dom.Element) {
	f.t.Helper()

	if err := el.ShowPopover(dom.PopoverOptions{Source: source}); err != nil {
		f.t.Fatalf("ShowPopover(%s) = %v", el.ID(), err)
	}
}

func (f *popoverFixture) hide(el dom.Element) {
	f.t.Helper()

	if err := el.HidePopover(); err != nil {
		f.t.Fatalf("HidePopover(%s) = %v", el.ID(), err)
	}
}

func (f *popoverFixture) flush() {
	queue := f.queue
	f.queue = nil

	for _, fn := range queue {
		fn()
	}
}

func (f *popoverFixture) want(entries ...string) {
	f.t.Helper()

	if !slices.Equal(f.log, entries) {
		f.t.Errorf("events = %v, want %v", f.log, entries)
	}

	f.log = nil
}

func (f *popoverFixture) open(els ...dom.Element) {
	f.t.Helper()

	for _, el := range els {
		if !internaldom.IsPopoverOpen(el) {
			f.t.Errorf("%s is hidden, want showing", el.ID())
		}
	}
}

func (f *popoverFixture) closed(els ...dom.Element) {
	f.t.Helper()

	for _, el := range els {
		if internaldom.IsPopoverOpen(el) {
			f.t.Errorf("%s is showing, want hidden", el.ID())
		}
	}
}

func TestPopoverAttributeReflection(t *testing.T) {
	tests := []struct {
		name  string
		value string
		set   bool
		want  dom.PopoverMode
	}{
		{name: "absent", want: dom.PopoverNone},
		{name: "empty is auto", set: true, want: dom.PopoverAuto},
		{name: "auto", value: "auto", set: true, want: dom.PopoverAuto},
		{name: "auto ignores case", value: "AuTo", set: true, want: dom.PopoverAuto},
		{name: "manual", value: "manual", set: true, want: dom.PopoverManual},
		{name: "unknown is manual", value: "hint", set: true, want: dom.PopoverManual},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newPopoverFixture(t)
			el := f.box(f.doc.Body())

			if tt.set {
				el.SetAttribute("popover", tt.value)
			}

			if got := el.Popover(); got != tt.want {
				t.Errorf("Popover() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestPopoverSetPopover(t *testing.T) {
	f := newPopoverFixture(t)
	el := f.box(f.doc.Body())

	el.SetPopover(dom.PopoverManual)
	if got, _ := el.Attribute("popover"); got != "manual" {
		t.Errorf("manual attribute = %q", got)
	}

	el.SetPopover(dom.PopoverAuto)
	if got, _ := el.Attribute("popover"); got != "auto" {
		t.Errorf("auto attribute = %q", got)
	}

	el.SetPopover(dom.PopoverNone)
	if el.HasAttribute("popover") {
		t.Error("PopoverNone left the attribute behind")
	}
}

func TestPopoverErrors(t *testing.T) {
	f := newPopoverFixture(t)
	plain := f.box(f.doc.Body())
	detached := f.doc.CreateElement("div")
	detached.SetPopover(dom.PopoverAuto)

	tests := []struct {
		name string
		call func() error
		want error
	}{
		{
			name: "show non-popover",
			call: func() error { return plain.ShowPopover(dom.PopoverOptions{}) },
			want: dom.NotSupportedError,
		},
		{
			name: "hide non-popover",
			call: plain.HidePopover,
			want: dom.NotSupportedError,
		},
		{
			name: "toggle non-popover",
			call: func() error {
				_, err := plain.TogglePopover(dom.TogglePopoverOptions{})

				return err
			},
			want: dom.NotSupportedError,
		},
		{
			name: "show disconnected",
			call: func() error { return detached.ShowPopover(dom.PopoverOptions{}) },
			want: dom.InvalidStateError,
		},
		{
			name: "toggle disconnected",
			call: func() error {
				_, err := detached.TogglePopover(dom.TogglePopoverOptions{})

				return err
			},
			want: dom.InvalidStateError,
		},
		{
			name: "hide disconnected is a no-op",
			call: detached.HidePopover,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.call()
			if !errors.Is(err, tt.want) {
				t.Errorf("error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestPopoverShowHideEvents(t *testing.T) {
	f := newPopoverFixture(t)
	pop := f.popover("a", f.doc.Body(), dom.PopoverAuto)

	f.show(pop, nil)
	f.want("a:beforetoggle:closed>open")
	f.open(pop)

	f.flush()
	f.want("a:toggle:closed>open")

	f.show(pop, nil)
	f.flush()
	f.want()

	f.hide(pop)
	f.want("a:beforetoggle:open>closed")
	f.closed(pop)

	f.flush()
	f.want("a:toggle:open>closed")

	f.hide(pop)
	f.flush()
	f.want()
}

func TestPopoverBeforeToggleCancelability(t *testing.T) {
	f := newPopoverFixture(t)
	pop := f.doc.CreateElement("div")
	pop.SetPopover(dom.PopoverAuto)
	f.doc.Body().AppendChild(pop)

	cancelable := map[string]bool{}
	pop.AddEventListener(event.EventBeforeToggle, func(ev dom.Event) {
		te, _ := ev.(*event.ToggleEvent)
		cancelable[te.NewState.String()] = ev.Cancelable()
		ev.PreventDefault()
	})

	f.show(pop, nil)
	f.closed(pop)
	f.flush()

	if !cancelable["open"] {
		t.Error("opening beforetoggle is not cancelable")
	}
}

func TestPopoverBeforeToggleCloseIsNotCancelable(t *testing.T) {
	f := newPopoverFixture(t)
	pop := f.popover("a", f.doc.Body(), dom.PopoverAuto)
	f.show(pop, nil)

	var cancelable, prevented bool
	pop.AddEventListener(event.EventBeforeToggle, func(ev dom.Event) {
		cancelable = ev.Cancelable()
		ev.PreventDefault()
		prevented = true
	})

	f.hide(pop)

	if cancelable {
		t.Error("closing beforetoggle is cancelable")
	}

	if !prevented {
		t.Fatal("listener did not run")
	}

	f.closed(pop)
}

func TestPopoverToggleEventCarriesSource(t *testing.T) {
	f := newPopoverFixture(t)
	invoker := f.box(f.doc.Body())
	pop := f.doc.CreateElement("div")
	pop.SetPopover(dom.PopoverManual)
	f.doc.Body().AppendChild(pop)

	var source dom.Element
	pop.AddEventListener(event.EventBeforeToggle, func(ev dom.Event) {
		te, _ := ev.(*event.ToggleEvent)
		source = te.Source
	})

	f.show(pop, invoker)

	if source != invoker {
		t.Errorf("beforetoggle Source = %v, want invoker", source)
	}

	if got := internaldom.PopoverSource(pop); got != invoker {
		t.Errorf("PopoverSource = %v, want invoker", got)
	}
}

func TestPopoverToggleCoalescing(t *testing.T) {
	tests := []struct {
		name string
		run  func(f *popoverFixture, pop dom.Element)
		want []string
	}{
		{
			name: "open then close keeps first oldState",
			run: func(f *popoverFixture, pop dom.Element) {
				f.show(pop, nil)
				f.hide(pop)
			},
			want: []string{
				"a:beforetoggle:closed>open",
				"a:beforetoggle:open>closed",
				"a:toggle:closed>closed",
			},
		},
		{
			name: "open close open fires one event",
			run: func(f *popoverFixture, pop dom.Element) {
				f.show(pop, nil)
				f.hide(pop)
				f.show(pop, nil)
			},
			want: []string{
				"a:beforetoggle:closed>open",
				"a:beforetoggle:open>closed",
				"a:beforetoggle:closed>open",
				"a:toggle:closed>open",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newPopoverFixture(t)
			pop := f.popover("a", f.doc.Body(), dom.PopoverManual)

			tt.run(f, pop)
			f.flush()
			f.want(tt.want...)
		})
	}
}

func TestPopoverToggle(t *testing.T) {
	f := newPopoverFixture(t)
	pop := f.popover("a", f.doc.Body(), dom.PopoverManual)

	tests := []struct {
		name  string
		force dom.ToggleForce
		want  bool
	}{
		{name: "auto opens", force: dom.ToggleForceAuto, want: true},
		{name: "auto closes", force: dom.ToggleForceAuto, want: false},
		{name: "force open", force: dom.ToggleForceOpen, want: true},
		{name: "force open again", force: dom.ToggleForceOpen, want: true},
		{name: "force close", force: dom.ToggleForceClose, want: false},
		{name: "force close again", force: dom.ToggleForceClose, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := pop.TogglePopover(dom.TogglePopoverOptions{Force: tt.force})
			if err != nil {
				t.Fatalf("TogglePopover = %v", err)
			}

			if got != tt.want || internaldom.IsPopoverOpen(pop) != tt.want {
				t.Errorf("open = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestPopoverAutoNestingAndSiblings(t *testing.T) {
	f := newPopoverFixture(t)
	parent := f.popover("parent", f.doc.Body(), dom.PopoverAuto)
	child := f.popover("child", parent, dom.PopoverAuto)
	sibling := f.popover("sibling", f.doc.Body(), dom.PopoverAuto)
	manual := f.popover("manual", f.doc.Body(), dom.PopoverManual)

	f.show(parent, nil)
	f.show(child, nil)
	f.open(parent, child)

	f.show(manual, nil)
	f.show(sibling, nil)
	f.closed(parent, child)
	f.open(sibling, manual)
}

func TestPopoverNestsUnderSourceAncestor(t *testing.T) {
	f := newPopoverFixture(t)
	menu := f.popover("menu", f.doc.Body(), dom.PopoverAuto)
	item := f.box(menu)
	submenu := f.popover("submenu", f.doc.Body(), dom.PopoverAuto)

	f.show(menu, nil)
	f.show(submenu, item)
	f.open(menu, submenu)

	f.hide(menu)
	f.closed(menu, submenu)
}

func TestPopoverHidingParentHidesOpenedAbove(t *testing.T) {
	f := newPopoverFixture(t)
	a := f.popover("a", f.doc.Body(), dom.PopoverAuto)
	b := f.popover("b", a, dom.PopoverAuto)
	f.show(a, nil)
	f.show(b, nil)
	f.flush()
	f.log = nil

	f.hide(a)
	f.want("b:beforetoggle:open>closed", "a:beforetoggle:open>closed")
	f.closed(a, b)

	f.flush()
	f.want("b:toggle:open>closed", "a:toggle:open>closed")
}

func TestPopoverTopLayerStacksNewestOnTop(t *testing.T) {
	f := newPopoverFixture(t)
	a := f.popover("a", f.doc.Body(), dom.PopoverManual)
	b := f.popover("b", f.doc.Body(), dom.PopoverManual)

	f.show(a, nil)
	f.show(b, nil)

	order := slices.Collect(internaldom.TopLayer(f.doc))
	if !slices.Equal(order, []dom.Element{a, b}) {
		t.Errorf("top layer = %v, want [a b]", order)
	}

	f.hide(a)
	f.show(a, nil)

	order = slices.Collect(internaldom.TopLayer(f.doc))
	if !slices.Equal(order, []dom.Element{b, a}) {
		t.Errorf("after reopening a, top layer = %v, want [b a]", order)
	}

	f.hide(a)
	f.hide(b)

	if got := slices.Collect(internaldom.TopLayer(f.doc)); len(got) != 0 {
		t.Errorf("top layer = %v, want empty", got)
	}
}

func TestPopoverLightDismiss(t *testing.T) {
	tests := []struct {
		name     string
		down     func(f *popoverFixture) dom.Node
		up       func(f *popoverFixture) dom.Node
		wantOpen []string
	}{
		{
			name: "click outside closes",
			down: func(f *popoverFixture) dom.Node { return f.doc.Body() },
			up:   func(f *popoverFixture) dom.Node { return f.doc.Body() },
		},
		{
			name:     "click inside stays",
			down:     func(f *popoverFixture) dom.Node { return f.doc.GetElementByID("inner") },
			up:       func(f *popoverFixture) dom.Node { return f.doc.GetElementByID("inner") },
			wantOpen: []string{"outer", "inner"},
		},
		{
			name:     "drag from inside to outside stays",
			down:     func(f *popoverFixture) dom.Node { return f.doc.GetElementByID("inner") },
			up:       func(f *popoverFixture) dom.Node { return f.doc.Body() },
			wantOpen: []string{"outer", "inner"},
		},
		{
			name:     "drag from outside to inside stays",
			down:     func(f *popoverFixture) dom.Node { return f.doc.Body() },
			up:       func(f *popoverFixture) dom.Node { return f.doc.GetElementByID("inner") },
			wantOpen: []string{"outer", "inner"},
		},
		{
			name:     "click on the outer popover closes only the inner",
			down:     func(f *popoverFixture) dom.Node { return f.doc.GetElementByID("outer") },
			up:       func(f *popoverFixture) dom.Node { return f.doc.GetElementByID("outer") },
			wantOpen: []string{"outer"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newPopoverFixture(t)
			outer := f.popover("outer", f.doc.Body(), dom.PopoverAuto)
			inner := f.popover("inner", outer, dom.PopoverAuto)
			f.show(outer, nil)
			f.show(inner, nil)

			f.manager.LightDismissDown(tt.down(f))
			f.manager.LightDismissUp(tt.up(f))

			for _, id := range []string{"outer", "inner"} {
				want := slices.Contains(tt.wantOpen, id)
				got := internaldom.IsPopoverOpen(f.doc.GetElementByID(id))

				if got != want {
					t.Errorf("%s open = %v, want %v", id, got, want)
				}
			}
		})
	}
}

func TestPopoverLightDismissIgnoresManual(t *testing.T) {
	f := newPopoverFixture(t)
	manual := f.popover("m", f.doc.Body(), dom.PopoverManual)
	f.show(manual, nil)

	f.manager.LightDismissDown(f.doc.Body())
	f.manager.LightDismissUp(f.doc.Body())
	f.open(manual)

	if f.manager.HasOpenAuto() {
		t.Error("manual popover counted as auto")
	}
}

func TestPopoverInvokerPressDoesNotDismiss(t *testing.T) {
	f := newPopoverFixture(t)
	button := f.box(f.doc.Body())
	pop := f.popover("a", f.doc.Body(), dom.PopoverAuto)
	f.show(pop, button)

	f.manager.LightDismissDown(button)
	f.manager.LightDismissUp(button)
	f.open(pop)
}

func TestPopoverEscapeClosesTopmostAuto(t *testing.T) {
	f := newPopoverFixture(t)
	a := f.popover("a", f.doc.Body(), dom.PopoverAuto)
	b := f.popover("b", f.doc.Body(), dom.PopoverAuto)
	manual := f.popover("m", f.doc.Body(), dom.PopoverManual)
	f.show(a, nil)
	f.show(manual, nil)

	if !f.watchers.HasActive() {
		t.Fatal("auto popover registered no close watcher")
	}

	f.watchers.NotifyUserActivation()
	f.watchers.RequestCloseTop()
	f.closed(a)
	f.open(manual)

	if f.watchers.HasActive() {
		t.Error("close watcher outlived its popover")
	}

	f.show(b, nil)
	f.hide(b)

	if f.watchers.HasActive() {
		t.Error("hiding left the close watcher active")
	}
}

func TestPopoverManualIgnoresEscape(t *testing.T) {
	f := newPopoverFixture(t)
	manual := f.popover("m", f.doc.Body(), dom.PopoverManual)
	f.show(manual, nil)

	if f.watchers.RequestCloseTop() {
		t.Error("Escape reached a manual popover")
	}

	f.open(manual)
}

func TestPopoverDisconnectCleansUp(t *testing.T) {
	f := newPopoverFixture(t)
	wrapper := f.box(f.doc.Body())
	pop := f.popover("a", wrapper, dom.PopoverAuto)
	f.show(pop, nil)
	f.flush()
	f.log = nil

	wrapper.Remove()
	f.flush()

	f.closed(pop)
	f.want()

	if got := slices.Collect(internaldom.TopLayer(f.doc)); len(got) != 0 {
		t.Errorf("top layer = %v after removal", got)
	}

	if f.watchers.HasActive() {
		t.Error("removal left the close watcher active")
	}

	f.doc.Body().AppendChild(wrapper)
	f.closed(pop)
	f.show(pop, nil)
	f.open(pop)
}

func TestPopoverBeforeToggleDisconnectAbortsShow(t *testing.T) {
	f := newPopoverFixture(t)
	pop := f.doc.CreateElement("div")
	pop.SetPopover(dom.PopoverAuto)
	f.doc.Body().AppendChild(pop)
	pop.AddEventListener(event.EventBeforeToggle, func(dom.Event) { pop.Remove() })

	f.show(pop, nil)
	f.closed(pop)
}

func TestPopoverModeChangeHidesOpenPopover(t *testing.T) {
	tests := []struct {
		name   string
		change func(el dom.Element)
	}{
		{name: "SetPopover none", change: func(el dom.Element) { el.SetPopover(dom.PopoverNone) }},
		{
			name:   "SetPopover manual",
			change: func(el dom.Element) { el.SetPopover(dom.PopoverManual) },
		},
		{name: "remove attribute", change: func(el dom.Element) { el.RemoveAttribute("popover") }},
		{
			name:   "set attribute",
			change: func(el dom.Element) { el.SetAttribute("popover", "manual") },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newPopoverFixture(t)
			pop := f.popover("a", f.doc.Body(), dom.PopoverAuto)
			f.show(pop, nil)

			tt.change(pop)
			f.closed(pop)
		})
	}

	t.Run("same mode keeps it open", func(t *testing.T) {
		f := newPopoverFixture(t)
		pop := f.popover("a", f.doc.Body(), dom.PopoverAuto)
		f.show(pop, nil)

		pop.SetAttribute("popover", "AUTO")
		f.open(pop)
	})
}

func TestPopoverHideRestoresFocus(t *testing.T) {
	f := newPopoverFixture(t)
	opener := f.box(f.doc.Body())
	opener.SetTabIndex(0)
	pop := f.popover("a", f.doc.Body(), dom.PopoverAuto)
	field := f.box(pop)
	field.SetTabIndex(0)

	opener.Focus()
	if f.doc.ActiveElement() != opener {
		t.Skip("fixture cannot focus plain elements")
	}

	f.show(pop, nil)
	field.Focus()
	if f.doc.ActiveElement() != field {
		t.Fatalf("ActiveElement = %v, want field", f.doc.ActiveElement())
	}

	f.hide(pop)

	if got := f.doc.ActiveElement(); got != opener {
		t.Errorf("ActiveElement = %v, want opener", got)
	}
}

func TestPopoverHideKeepsFocusElsewhere(t *testing.T) {
	f := newPopoverFixture(t)
	other := f.box(f.doc.Body())
	other.SetTabIndex(0)
	pop := f.popover("a", f.doc.Body(), dom.PopoverAuto)
	f.show(pop, nil)

	other.Focus()
	if f.doc.ActiveElement() != other {
		t.Skip("fixture cannot focus plain elements")
	}

	f.hide(pop)

	if f.doc.ActiveElement() != other {
		t.Error("hiding moved focus that was outside the popover")
	}
}

func TestClosedPopoverRendersNone(t *testing.T) {
	f := newPopoverFixture(t)
	pop := f.popover("a", f.doc.Body(), dom.PopoverAuto)
	plain := f.box(f.doc.Body())

	if !internaldom.IsClosedPopover(pop) {
		t.Error("closed popover is not reported closed")
	}

	if internaldom.IsClosedPopover(plain) {
		t.Error("plain element reported as a closed popover")
	}

	f.show(pop, nil)

	if internaldom.IsClosedPopover(pop) || !internaldom.IsPopoverNodeOpen(pop) {
		t.Error("showing popover is reported closed")
	}
}
