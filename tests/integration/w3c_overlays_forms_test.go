package integration_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	g "github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	gstyle "github.com/masterkeysrd/kite/gfx/style"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	internalgfx "github.com/masterkeysrd/kite/internal/gfx"
	internalterm "github.com/masterkeysrd/kite/internal/term"
	s "github.com/masterkeysrd/kite/term/element"
	tstyle "github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/term/termtest"
)

const (
	// p5GfxScale is how many GFX pixels one abstract layout unit spans. The
	// terminal uses one cell per unit.
	p5GfxScale = 10

	// p5TermCols and p5TermRows size the terminal viewport in cells.
	p5TermCols = 60
	p5TermRows = 24

	// p5GfxWidth and p5GfxHeight size the GFX viewport in pixels.
	p5GfxWidth  = 400
	p5GfxHeight = 300

	// p5AnchorWidth, p5AnchorHeight, p5AnchorTop and p5AnchorLeft place the
	// anchor box, in layout units.
	p5AnchorWidth  = 8
	p5AnchorHeight = 2
	p5AnchorTop    = 6
	p5AnchorLeft   = 10

	// p5PopoverSize is the square popover size in layout units.
	p5PopoverSize = 4

	// p5FarTop and p5FarLeft push a popover away from the anchor so clicks
	// inside it and outside it stay unambiguous.
	p5FarTop  = 12
	p5FarLeft = 30

	// p5NestedTop offsets a nested popover below its parent.
	p5NestedTop = 18

	// p5FieldMinLength is the minlength the validation scenarios use.
	p5FieldMinLength = "3"
)

// p5Area is the position-area the helpers can request.
type p5Area uint8

const (
	p5AreaNone p5Area = iota
	p5AreaBottomStart
)

// p5Box describes a styled box in layout units. The zero value is an unsized,
// unplaced box.
type p5Box struct {
	width          int
	height         int
	top            int
	left           int
	anchorName     string
	positionAnchor string
	area           p5Area
	flipBlock      bool
	flex           bool
}

// p5Pseudo is the subset of pseudo-states the scenarios read.
type p5Pseudo struct {
	popoverOpen bool
	modal       bool
	open        bool
	valid       bool
	invalid     bool
	userInvalid bool
}

// p5Field is a text input behind the port-neutral validation contract.
type p5Field struct {
	el       dom.Element
	control  dom.Validatable
	setValue func(value string)
}

// p5Port is one port's headless harness for the Phase 5 scenarios.
type p5Port struct {
	name   string
	scale  float32
	doc    dom.Document
	screen domtest.Screen
	user   domtest.User
	flush  func()
	play   func(keys string)
	click  func(x, y float32)
	drag   func(startX, startY, endX, endY float32)
	resize func(width, height int)

	box    func(spec p5Box, children ...any) dom.Element
	button func(label string) dom.Element
	field  func() p5Field
	dialog func(children ...any) dom.Dialog
	pseudo func(el dom.Element) p5Pseudo
}

// forEachP5Port runs fn as a subtest on a fresh harness of every port.
func forEachP5Port(t *testing.T, fn func(t *testing.T, p p5Port)) {
	t.Helper()

	for _, build := range []func(t *testing.T) p5Port{newP5Term, newP5Gfx} {
		p := build(t)
		t.Run(p.name, func(t *testing.T) { fn(t, p) })
	}
}

func newP5Term(t *testing.T) p5Port {
	env := termtest.New(t, termtest.Config{Width: p5TermCols, Height: p5TermRows})

	return p5Port{
		name:   "terminal",
		scale:  1,
		doc:    env.Document(),
		screen: env.Screen(),
		user:   env.User(),
		flush:  env.Flush,
		play:   func(keys string) { env.Play(keys) },
		click:  func(x, y float32) { env.Click(int(x), int(y)) },
		drag: func(startX, startY, endX, endY float32) {
			env.DragAndDrop(int(startX), int(startY), int(endX), int(endY))
		},
		resize: func(width, height int) { env.Resize(width, height) },
		box:    p5TermBox,
		button: func(label string) dom.Element { return s.Button(label) },
		field:  p5TermField,
		dialog: func(children ...any) dom.Dialog { return s.Dialog(children...) },
		pseudo: func(el dom.Element) p5Pseudo {
			state := internalterm.ResolvePseudoState(el, internalterm.StyleSpecOptions{})

			return p5Pseudo{
				popoverOpen: state&tstyle.PseudoPopoverOpen != 0,
				modal:       state&tstyle.PseudoModal != 0,
				open:        state&tstyle.PseudoOpen != 0,
				valid:       state&tstyle.PseudoValid != 0,
				invalid:     state&tstyle.PseudoInvalid != 0,
				userInvalid: state&tstyle.PseudoUserInvalid != 0,
			}
		},
	}
}

func newP5Gfx(t *testing.T) p5Port {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: p5GfxWidth, Height: p5GfxHeight},
	})

	return p5Port{
		name:   "gfx",
		scale:  p5GfxScale,
		doc:    env.Window.Document(),
		screen: env.Screen(),
		user:   env.User(),
		flush:  env.Flush,
		play:   func(keys string) { env.Play(keys) },
		click:  env.Click,
		drag:   env.DragAndDrop,
		resize: func(width, height int) {
			env.Resize(float32(width)*p5GfxScale, float32(height)*p5GfxScale, 1)
		},
		box:    p5GfxBox,
		button: func(label string) dom.Element { return g.Button(label) },
		field:  p5GfxField,
		dialog: func(children ...any) dom.Dialog { return g.Dialog(children...) },
		pseudo: func(el dom.Element) p5Pseudo {
			state := internalgfx.ResolvePseudoState(el, nil)

			return p5Pseudo{
				popoverOpen: state&gstyle.PseudoPopoverOpen != 0,
				modal:       state&gstyle.PseudoModal != 0,
				open:        state&gstyle.PseudoOpen != 0,
				valid:       state&gstyle.PseudoValid != 0,
				invalid:     state&gstyle.PseudoInvalid != 0,
				userInvalid: state&gstyle.PseudoUserInvalid != 0,
			}
		},
	}
}

func p5TermBox(spec p5Box, children ...any) dom.Element {
	st := tstyle.S().Margin(spec.top, 0, 0, spec.left)
	if spec.width > 0 {
		st = st.Width(tstyle.Cells(spec.width)).Height(tstyle.Cells(spec.height))
	}

	if spec.anchorName != "" {
		st = st.AnchorName(spec.anchorName)
	}

	if spec.positionAnchor != "" {
		st = st.PositionAnchor(spec.positionAnchor)
	}

	if spec.area == p5AreaBottomStart {
		st = st.PositionArea(tstyle.PositionAreaBottomStart)
	}

	if spec.flipBlock {
		st = st.PositionTryFallbacks(tstyle.AnchorFallbackFlipBlock)
	}

	if spec.flex {
		st = st.Display(tstyle.DisplayFlex)
	}

	box := s.Box(children...)
	box.SetStyle(st)

	return box
}

func p5GfxBox(spec p5Box, children ...any) dom.Element {
	const scale = p5GfxScale

	st := gstyle.S().Margin(
		float32(spec.top)*scale,
		0,
		0,
		float32(spec.left)*scale,
	)
	if spec.width > 0 {
		st = st.
			Width(gstyle.Px(float32(spec.width) * scale)).
			Height(gstyle.Px(float32(spec.height) * scale))
	}

	if spec.anchorName != "" {
		st = st.AnchorName(spec.anchorName)
	}

	if spec.positionAnchor != "" {
		st = st.PositionAnchor(spec.positionAnchor)
	}

	if spec.area == p5AreaBottomStart {
		st = st.PositionArea(gstyle.PositionAreaBottomStart)
	}

	if spec.flipBlock {
		st = st.PositionTryFallbacks(gstyle.AnchorFallbackFlipBlock)
	}

	if spec.flex {
		st = st.Display(gstyle.DisplayFlex)
	}

	box := g.Box(children...)
	box.SetStyle(st)

	return box
}

func p5TermField() p5Field {
	input := s.Input("")

	return p5Field{
		el:       input,
		control:  input,
		setValue: func(value string) { input.SetValue(value) },
	}
}

func p5GfxField() p5Field {
	input := g.TextInput("")

	return p5Field{
		el:       input,
		control:  input,
		setValue: func(value string) { input.SetValue(value) },
	}
}

// mount appends els to the body and runs a frame.
func (p p5Port) mount(els ...dom.Element) {
	for _, el := range els {
		p.doc.Body().AppendChild(el)
	}

	p.flush()
}

// centerOf returns the middle of el's border box.
func (p p5Port) centerOf(t *testing.T, el dom.Element) (x, y float32) {
	t.Helper()

	rect, ok := el.GetBoundingClientRect()
	if !ok {
		t.Fatalf("%s is not rendered", el.TagName())
	}

	return rect.Origin.X + rect.Size.Width/2, rect.Origin.Y + rect.Size.Height/2
}

// originOf returns the top-left corner of el's border box.
func (p p5Port) originOf(t *testing.T, el dom.Element) (x, y float32) {
	t.Helper()

	rect, ok := el.GetBoundingClientRect()
	if !ok {
		t.Fatalf("%s is not rendered", el.TagName())
	}

	return rect.Origin.X, rect.Origin.Y
}

// show opens popover el, optionally anchored to source, and runs a frame.
func (p p5Port) show(t *testing.T, el, source dom.Element) {
	t.Helper()

	if err := el.ShowPopover(dom.PopoverOptions{Source: source}); err != nil {
		t.Fatalf("ShowPopover = %v", err)
	}

	p.flush()
}

// rendered reports whether el has a box.
func rendered(el dom.Element) bool {
	_, ok := el.GetBoundingClientRect()

	return ok
}

// within reports whether n is root or one of its descendants.
func within(n dom.Node, root dom.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if cur == root {
			return true
		}
	}

	return false
}

// inTopLayer reports whether el is in the document's top layer.
func (p p5Port) inTopLayer(el dom.Element) bool {
	return slices.Contains(slices.Collect(internaldom.TopLayer(p.doc)), el)
}

// record logs the types of the events fired at target.
func record(target dom.EventTarget, types ...event.EventType) *[]string {
	var got []string

	for _, typ := range types {
		target.AddEventListener(typ, func(ev dom.Event) {
			got = append(got, string(ev.Type()))
		})
	}

	return &got
}

// checkInertHitTest asserts no hit-testing query reaches the inert wrapper.
func checkInertHitTest(t *testing.T, p p5Port, wrapper dom.Element, x, y float32) {
	t.Helper()

	if hit := p.doc.ElementFromPoint(x, y); hit != nil && within(hit, wrapper) {
		t.Errorf("inert subtree hit: ElementFromPoint = %v", hit.TagName())
	}

	for _, el := range p.doc.ElementsFromPoint(x, y) {
		if within(el, wrapper) {
			t.Errorf("inert element %s in ElementsFromPoint", el.TagName())
		}
	}
}

// checkInertFocus asserts inert blurred the active element and blocks focus.
func checkInertFocus(t *testing.T, p p5Port, inner dom.Element, blurred *[]string) {
	t.Helper()

	if p.doc.IsElementFocused(inner) || len(*blurred) != 1 {
		t.Errorf("focus stayed in an inert subtree (blur events %v)", *blurred)
	}

	inner.Focus()

	for range 3 {
		p.doc.FocusNext()

		if p.doc.IsElementFocused(inner) {
			t.Fatal("inert element accepted focus")
		}
	}
}

// checkInertQueriesAndDispatch asserts role queries skip the inert button
// while a programmatic dispatch still reaches it.
func checkInertQueriesAndDispatch(t *testing.T, p p5Port, inner dom.Element) {
	t.Helper()

	if p.screen.QueryByRole(dom.RoleButton, "Inner") != nil {
		t.Error("role query returned an inert button")
	}

	if p.screen.QueryByRole(dom.RoleButton, "Other") == nil {
		t.Error("role query lost the non-inert button")
	}

	clicks := record(inner, event.EventClick)
	inner.DispatchEvent(event.NewMouseEvent(
		event.EventClick,
		geom.Point{},
		event.ButtonLeft,
		0,
	))

	if len(*clicks) != 1 {
		t.Errorf("programmatic dispatch delivered %d clicks, want 1", len(*clicks))
	}
}

func TestP5InertSubtree(t *testing.T) {
	forEachP5Port(t, func(t *testing.T, p p5Port) {
		inner := p.button("Inner")
		other := p.button("Other")
		wrapper := p.box(p5Box{}, inner)
		p.mount(wrapper, other)

		x, y := p.centerOf(t, inner)

		if hit := p.doc.ElementFromPoint(x, y); !within(hit, inner) {
			t.Fatalf("before inert: ElementFromPoint = %v, want inner", hit)
		}

		if p.screen.QueryByRole(dom.RoleButton, "Inner") == nil {
			t.Fatal("before inert: role query misses the button")
		}

		inner.Focus()

		if !p.doc.IsElementFocused(inner) {
			t.Fatal("inner did not take focus")
		}

		blurred := record(inner, event.EventBlur)

		wrapper.SetInert(true)
		p.flush()

		checkInertHitTest(t, p, wrapper, x, y)
		checkInertFocus(t, p, inner, blurred)
		checkInertQueriesAndDispatch(t, p, inner)

		wrapper.SetInert(false)
		p.flush()

		if hit := p.doc.ElementFromPoint(x, y); !within(hit, inner) {
			t.Errorf("after clearing inert: ElementFromPoint = %v", hit)
		}
	})
}

func TestP5InertBlocksSelection(t *testing.T) {
	forEachP5Port(t, func(t *testing.T, p p5Port) {
		spec := p5Box{width: p5AnchorWidth * 2, height: p5AnchorHeight}
		text := p.box(spec, "selectable text")
		p.mount(text)

		selectText := func() string {
			x, y := p.originOf(t, text)
			p.drag(x+p.scale/2, y+p.scale/2, x+p.scale*p5AnchorWidth, y+p.scale/2)

			return p.doc.Selection().String()
		}

		if selectText() == "" {
			t.Fatal("baseline drag selected nothing")
		}

		p.doc.Selection().RemoveAllRanges()
		text.SetInert(true)
		p.flush()

		if got := selectText(); got != "" {
			t.Errorf("inert text selected %q", got)
		}
	})
}

func TestP5InertExcludedFromAccessibilityTree(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{})
	doc := env.Window.Document()

	visible := g.Button("Visible")
	hidden := g.Button("Hidden")
	doc.Body().AppendChild(g.Box(visible, hidden))
	env.Flush()

	has := func(name string) bool {
		for _, node := range env.Window.Driver.AccessibilityTree().Nodes {
			if node.Name == name {
				return true
			}
		}

		return false
	}

	if !has("Visible") || !has("Hidden") {
		t.Fatal("buttons are missing from the accessibility tree before inert")
	}

	hidden.SetInert(true)
	env.Flush()

	if !has("Visible") {
		t.Error("non-inert button left the accessibility tree")
	}

	if has("Hidden") {
		t.Error("inert button is still in the accessibility tree")
	}
}

func TestP5CloseWatcherEscape(t *testing.T) {
	tests := []struct {
		name    string
		prevent bool
		want    []string
	}{
		{name: "cancel then close", want: []string{"cancel", "close"}},
		{name: "veto keeps it open", prevent: true, want: []string{"cancel"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			forEachP5Port(t, func(t *testing.T, p p5Port) {
				watcher := p.doc.Host().NewCloseWatcher(dom.CloseWatcherOptions{})
				got := record(watcher, event.EventCancel, event.EventClose)

				watcher.AddEventListener(event.EventCancel, func(ev dom.Event) {
					if tt.prevent {
						ev.PreventDefault()
					}
				})

				p.click(0, 0)
				p.play("<Esc>")
				p.flush()

				if !slices.Equal(*got, tt.want) {
					t.Errorf("events = %v, want %v", *got, tt.want)
				}
			})
		})
	}
}

func TestP5CloseWatcherUnactivatedGroupClosesTogether(t *testing.T) {
	tests := []struct {
		name    string
		vetoTop bool
		want    []string
	}{
		{
			name: "one Escape closes the whole group",
			want: []string{
				"c:cancel", "c:close",
				"b:cancel", "b:close",
				"a:cancel", "a:close",
			},
		},
		{
			name:    "a veto keeps the rest of the group",
			vetoTop: true,
			want:    []string{"c:cancel"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			forEachP5Port(t, func(t *testing.T, p p5Port) {
				var got []string

				watch := func(name string, veto bool) {
					watcher := p.doc.Host().NewCloseWatcher(dom.CloseWatcherOptions{})

					watcher.AddEventListener(event.EventCancel, func(ev dom.Event) {
						got = append(got, name+":cancel")

						if veto {
							ev.PreventDefault()
						}
					})
					watcher.AddEventListener(event.EventClose, func(dom.Event) {
						got = append(got, name+":close")
					})
				}

				watch("a", false)
				watch("b", false)
				watch("c", tt.vetoTop)

				p.play("<Esc>")
				p.flush()

				if !slices.Equal(got, tt.want) {
					t.Errorf("events = %v, want %v", got, tt.want)
				}
			})
		})
	}
}

func TestP5CloseWatcherAbortSignal(t *testing.T) {
	forEachP5Port(t, func(t *testing.T, p p5Port) {
		host := p.doc.Host()

		aborted := host.NewAbortController()
		aborted.Abort(nil)

		live := host.NewAbortController()

		dead := host.NewCloseWatcher(dom.CloseWatcherOptions{Signal: aborted.Signal()})
		torn := host.NewCloseWatcher(dom.CloseWatcherOptions{Signal: live.Signal()})
		gotDead := record(dead, event.EventCancel, event.EventClose)
		gotTorn := record(torn, event.EventCancel, event.EventClose)

		live.Abort(nil)
		p.click(0, 0)
		p.play("<Esc>")

		if len(*gotDead) != 0 || len(*gotTorn) != 0 {
			t.Errorf("destroyed watchers fired %v and %v", *gotDead, *gotTorn)
		}
	})
}

// newPopoverScene mounts an anchor and a popover box and returns them.
func newPopoverScene(
	p p5Port,
	popover p5Box,
	children ...any,
) (anchor, pop dom.Element) {
	anchor = p.box(p5Box{
		width:      p5AnchorWidth,
		height:     p5AnchorHeight,
		top:        p5AnchorTop,
		left:       p5AnchorLeft,
		anchorName: "--a",
	})

	if popover.width == 0 {
		popover.width, popover.height = p5PopoverSize, p5PopoverSize
	}

	pop = p.box(popover, children...)
	pop.SetPopover(dom.PopoverAuto)
	p.mount(anchor, pop)

	return anchor, pop
}

// checkOpenToggleEvents asserts opening fired one cancelable beforetoggle and
// one coalesced toggle reporting closed -> open.
func checkOpenToggleEvents(t *testing.T, before, toggles []*event.ToggleEvent) {
	t.Helper()

	if len(before) != 1 || !before[0].Cancelable() {
		t.Fatalf("beforetoggle events = %d, want one cancelable", len(before))
	}

	if len(toggles) != 1 {
		t.Fatalf("toggle events = %d, want one coalesced event", len(toggles))
	}

	if toggles[0].OldState != event.ToggleStateClosed ||
		toggles[0].NewState != event.ToggleStateOpen {
		t.Errorf("toggle = %v -> %v, want closed -> open",
			toggles[0].OldState, toggles[0].NewState)
	}
}

func TestP5PopoverToggleLifecycle(t *testing.T) {
	forEachP5Port(t, func(t *testing.T, p p5Port) {
		_, pop := newPopoverScene(p, p5Box{top: p5FarTop, left: p5FarLeft})

		if rendered(pop) || p.inTopLayer(pop) || p.pseudo(pop).popoverOpen {
			t.Fatal("closed popover is rendered, in the top layer or :popover-open")
		}

		var before, toggles []*event.ToggleEvent

		pop.AddEventListener(event.EventBeforeToggle, func(ev dom.Event) {
			before = append(before, ev.(*event.ToggleEvent))
		})
		pop.AddEventListener(event.EventToggle, func(ev dom.Event) {
			toggles = append(toggles, ev.(*event.ToggleEvent))
		})

		p.show(t, pop, nil)

		if !rendered(pop) || !p.inTopLayer(pop) {
			t.Fatal("open popover is not rendered in the top layer")
		}

		if state := p.pseudo(pop); !state.popoverOpen || !state.open {
			t.Errorf("open popover pseudo = %+v, want :popover-open and :open", state)
		}

		checkOpenToggleEvents(t, before, toggles)

		if err := pop.HidePopover(); err != nil {
			t.Fatalf("HidePopover = %v", err)
		}

		p.flush()

		if rendered(pop) || p.inTopLayer(pop) {
			t.Error("hidden popover is still rendered or in the top layer")
		}

		if len(toggles) != 2 || toggles[1].NewState != event.ToggleStateClosed {
			t.Errorf("toggle events after hide = %d, want a closing event", len(toggles))
		}

		if before[1].Cancelable() {
			t.Error("closing beforetoggle is cancelable")
		}
	})
}

func TestP5PopoverBeforeToggleVetoAndErrors(t *testing.T) {
	forEachP5Port(t, func(t *testing.T, p p5Port) {
		_, pop := newPopoverScene(p, p5Box{})

		pop.AddEventListener(event.EventBeforeToggle, func(ev dom.Event) {
			ev.PreventDefault()
		})

		p.show(t, pop, nil)

		if rendered(pop) || p.inTopLayer(pop) {
			t.Error("vetoed beforetoggle still opened the popover")
		}

		plain := p.box(p5Box{})
		p.mount(plain)

		if err := plain.ShowPopover(dom.PopoverOptions{}); !errors.Is(err, dom.NotSupportedError) {
			t.Errorf("ShowPopover without popover = %v, want NotSupportedError", err)
		}

		detached := p.box(p5Box{})
		detached.SetPopover(dom.PopoverAuto)

		err := detached.ShowPopover(dom.PopoverOptions{})
		if !errors.Is(err, dom.InvalidStateError) {
			t.Errorf("ShowPopover disconnected = %v, want InvalidStateError", err)
		}
	})
}

func TestP5PopoverAutoLightDismiss(t *testing.T) {
	forEachP5Port(t, func(t *testing.T, p p5Port) {
		_, pop := newPopoverScene(p, p5Box{top: p5FarTop, left: p5FarLeft})

		p.show(t, pop, nil)

		x, y := p.centerOf(t, pop)
		p.click(x, y)

		if !rendered(pop) {
			t.Fatal("click inside dismissed the popover")
		}

		p.click(p.scale/2, p.scale/2)

		if rendered(pop) {
			t.Error("click outside left the popover open")
		}

		p.show(t, pop, nil)
		p.play("<Esc>")
		p.flush()

		if rendered(pop) {
			t.Error("Escape left the popover open")
		}
	})
}

func TestP5PopoverDragOutDoesNotDismiss(t *testing.T) {
	forEachP5Port(t, func(t *testing.T, p p5Port) {
		_, pop := newPopoverScene(p, p5Box{top: p5FarTop, left: p5FarLeft})

		p.show(t, pop, nil)

		x, y := p.centerOf(t, pop)
		p.drag(x, y, p.scale/2, p.scale/2)

		if !rendered(pop) {
			t.Error("a drag that started inside dismissed the popover")
		}
	})
}

func TestP5PopoverNestedAndSiblings(t *testing.T) {
	forEachP5Port(t, func(t *testing.T, p p5Port) {
		child := p.box(p5Box{
			width:  p5PopoverSize,
			height: p5PopoverSize,
			top:    p5NestedTop,
			left:   p5FarLeft,
		})
		child.SetPopover(dom.PopoverAuto)

		_, parent := newPopoverScene(p, p5Box{top: p5FarTop, left: p5FarLeft}, child)

		p.show(t, parent, nil)
		p.click(p.centerOf(t, parent))
		p.show(t, child, nil)

		if !rendered(parent) || !rendered(child) {
			t.Fatal("a nested auto popover closed its ancestor")
		}

		p.play("<Esc>")
		p.flush()

		if rendered(child) || !rendered(parent) {
			t.Fatal("Escape did not close only the topmost popover")
		}

		p.show(t, child, nil)
		p.click(p.scale/2, p.scale/2)

		if rendered(child) || rendered(parent) {
			t.Error("click outside left a nested popover open")
		}

		sibling := p.box(p5Box{
			width:  p5PopoverSize,
			height: p5PopoverSize,
			top:    p5NestedTop,
			left:   p5FarLeft,
		})
		sibling.SetPopover(dom.PopoverAuto)
		p.mount(sibling)

		p.show(t, parent, nil)
		p.show(t, sibling, nil)

		if rendered(parent) || !rendered(sibling) {
			t.Error("opening a sibling auto popover did not close the first")
		}
	})
}

func TestP5PopoverManualIgnoresLightDismiss(t *testing.T) {
	forEachP5Port(t, func(t *testing.T, p p5Port) {
		_, pop := newPopoverScene(p, p5Box{top: p5FarTop, left: p5FarLeft})
		pop.SetPopover(dom.PopoverManual)

		p.show(t, pop, nil)
		p.click(p.scale/2, p.scale/2)
		p.play("<Esc>")
		p.flush()

		if !rendered(pop) {
			t.Fatal("light dismiss closed a manual popover")
		}

		if err := pop.HidePopover(); err != nil {
			t.Fatalf("HidePopover = %v", err)
		}

		p.flush()

		if rendered(pop) {
			t.Error("HidePopover left the manual popover open")
		}
	})
}

// topLayerIndex returns el's place in the top layer, counted from the bottom,
// or -1 when it is not there.
func (p p5Port) topLayerIndex(el dom.Element) int {
	return slices.Index(slices.Collect(internaldom.TopLayer(p.doc)), el)
}

// stackingScene is a manual popover with a button and a modal dialog.
type stackingScene struct {
	p       p5Port
	popover dom.Element
	button  dom.Element
	dialog  dom.Dialog
}

func newStackingScene(p p5Port) stackingScene {
	button := p.button("Popover")
	popover := p.box(p5Box{
		width:  p5PopoverSize * 2,
		height: p5PopoverSize,
		top:    p5FarTop,
		left:   p5FarLeft,
	}, button)
	popover.SetPopover(dom.PopoverManual)

	dialog := p.dialog(p.button("Inside"))
	p.mount(popover, dialog)

	return stackingScene{p: p, popover: popover, button: button, dialog: dialog}
}

func (sc stackingScene) showPopover(t *testing.T) {
	t.Helper()

	sc.p.show(t, sc.popover, nil)
}

func (sc stackingScene) showModal(t *testing.T) {
	t.Helper()

	if err := sc.dialog.ShowModal(); err != nil {
		t.Fatalf("ShowModal = %v", err)
	}

	sc.p.flush()
}

func TestP5PopoverOpenedBeforeModalStaysBelow(t *testing.T) {
	forEachP5Port(t, func(t *testing.T, p p5Port) {
		sc := newStackingScene(p)

		sc.showPopover(t)
		sc.showModal(t)

		popoverIndex := p.topLayerIndex(sc.popover)
		dialogIndex := p.topLayerIndex(sc.dialog)

		if popoverIndex < 0 || dialogIndex <= popoverIndex {
			t.Fatalf("top layer indexes popover=%d dialog=%d, want dialog above",
				popoverIndex, dialogIndex)
		}

		x, y := p.centerOf(t, sc.popover)
		if hit := p.doc.ElementFromPoint(x, y); hit != dom.Element(sc.dialog) {
			t.Errorf("ElementFromPoint over the popover = %v, want the modal dialog", hit)
		}

		if !internaldom.IsInert(sc.popover) {
			t.Error("popover opened before the modal is not inert")
		}

		sc.button.Focus()

		if p.doc.IsElementFocused(sc.button) {
			t.Error("a button inside the covered popover accepted focus")
		}
	})
}

func TestP5PopoverOpenedAfterModalStaysAbove(t *testing.T) {
	forEachP5Port(t, func(t *testing.T, p p5Port) {
		sc := newStackingScene(p)

		sc.showModal(t)
		sc.showPopover(t)

		popoverIndex := p.topLayerIndex(sc.popover)
		dialogIndex := p.topLayerIndex(sc.dialog)

		if dialogIndex < 0 || popoverIndex <= dialogIndex {
			t.Fatalf("top layer indexes popover=%d dialog=%d, want popover above",
				popoverIndex, dialogIndex)
		}

		x, y := p.centerOf(t, sc.popover)
		hit := p.doc.ElementFromPoint(x, y)

		if hit == nil || !within(hit, sc.popover) {
			t.Errorf("ElementFromPoint over the popover = %v, want the popover", hit)
		}

		if internaldom.IsInert(sc.popover) {
			t.Error("popover opened after the modal is inert")
		}

		if internaldom.IsInert(sc.button) {
			t.Error("a button inside the popover above the modal is inert")
		}
	})
}

func TestP5AnchorPositioning(t *testing.T) {
	below := p5Box{area: p5AreaBottomStart}

	tests := []struct {
		name     string
		popover  p5Box
		source   bool
		children []any
	}{
		{
			name:    "named anchor",
			popover: p5Box{positionAnchor: "--a", area: p5AreaBottomStart},
		},
		{name: "implicit source on a block popover", popover: below, source: true},
		{
			name:     "implicit source on a flex popover",
			popover:  p5Box{area: p5AreaBottomStart, flex: true},
			source:   true,
			children: []any{"content"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			forEachP5Port(t, func(t *testing.T, p p5Port) {
				anchor, pop := newPopoverScene(p, tt.popover, tt.children...)

				var source dom.Element
				if tt.source {
					source = anchor
				}

				p.show(t, pop, source)

				ax, ay := p.originOf(t, anchor)
				px, py := p.originOf(t, pop)
				wantY := ay + p5AnchorHeight*p.scale

				if px != ax || py != wantY {
					t.Errorf("popover at (%v,%v), want (%v,%v)", px, py, ax, wantY)
				}
			})
		})
	}
}

func TestP5AnchorFallbackFlipsBlock(t *testing.T) {
	forEachP5Port(t, func(t *testing.T, p p5Port) {
		anchor, pop := newPopoverScene(p, p5Box{
			positionAnchor: "--a",
			area:           p5AreaBottomStart,
			flipBlock:      true,
		})

		p.resize(p5TermCols, p5AnchorTop+p5AnchorHeight+p5PopoverSize/2)
		p.show(t, pop, nil)

		_, ay := p.originOf(t, anchor)
		_, py := p.originOf(t, pop)

		if want := ay - p5PopoverSize*p.scale; py != want {
			t.Errorf("popover y = %v, want flipped above the anchor at %v", py, want)
		}
	})
}

// dialogScene is a dialog with a focusable child and an outside opener.
type dialogScene struct {
	p      p5Port
	dialog dom.Dialog
	inside dom.Element
	opener dom.Element
}

func newDialogScene(p p5Port) dialogScene {
	inside := p.button("Inside")
	opener := p.button("Opener")
	dialog := p.dialog(inside)
	p.mount(opener, dialog)

	return dialogScene{p: p, dialog: dialog, inside: inside, opener: opener}
}

func TestP5DialogClosedByDefaultAndShow(t *testing.T) {
	forEachP5Port(t, func(t *testing.T, p p5Port) {
		sc := newDialogScene(p)
		got := record(sc.dialog, event.EventBeforeToggle, event.EventToggle)

		if sc.dialog.Open() || rendered(sc.dialog) || p.inTopLayer(sc.dialog) {
			t.Fatal("dialog is open, rendered or in the top layer on connect")
		}

		sc.dialog.Show()
		p.flush()

		if !sc.dialog.Open() || !rendered(sc.dialog) {
			t.Fatal("Show did not open the dialog")
		}

		if p.inTopLayer(sc.dialog) || internaldom.IsInert(sc.opener) {
			t.Error("non-modal dialog entered the top layer or made the page inert")
		}

		if state := p.pseudo(sc.dialog); !state.open || state.modal {
			t.Errorf("non-modal pseudo = %+v, want :open without :modal", state)
		}

		if want := []string{"beforetoggle", "toggle"}; !slices.Equal(*got, want) {
			t.Errorf("events = %v, want %v", *got, want)
		}

		if err := sc.dialog.ShowModal(); !errors.Is(err, dom.InvalidStateError) {
			t.Errorf("ShowModal on a non-modal dialog = %v, want InvalidStateError", err)
		}
	})
}

func TestP5DialogShowModalTrapsFocus(t *testing.T) {
	forEachP5Port(t, func(t *testing.T, p p5Port) {
		sc := newDialogScene(p)
		sc.opener.Focus()

		if err := sc.dialog.ShowModal(); err != nil {
			t.Fatalf("ShowModal = %v", err)
		}

		p.flush()

		if !p.inTopLayer(sc.dialog) || !internaldom.IsModalDialog(sc.dialog) {
			t.Fatal("modal dialog is not in the top layer")
		}

		if !internaldom.IsInert(sc.opener) || internaldom.IsInert(sc.inside) {
			t.Error("modal dialog did not make only the outside inert")
		}

		if state := p.pseudo(sc.dialog); !state.open || !state.modal {
			t.Errorf("modal pseudo = %+v, want :open and :modal", state)
		}

		for range 3 {
			p.user.Tab()

			if active := p.doc.ActiveElement(); !within(active, sc.dialog) {
				t.Fatalf("Tab left the dialog: active = %v", active.TagName())
			}
		}

		sc.opener.Focus()

		if p.doc.IsElementFocused(sc.opener) {
			t.Error("inert opener accepted focus while the dialog is modal")
		}
	})
}

func TestP5DialogCloseReturnValueAndFocusRestore(t *testing.T) {
	forEachP5Port(t, func(t *testing.T, p p5Port) {
		sc := newDialogScene(p)
		sc.opener.Focus()

		if err := sc.dialog.ShowModal(); err != nil {
			t.Fatalf("ShowModal = %v", err)
		}

		p.flush()

		got := record(sc.dialog, event.EventClose)

		sc.dialog.Close("confirm")
		p.flush()

		if sc.dialog.Open() || p.inTopLayer(sc.dialog) || internaldom.IsInert(sc.opener) {
			t.Error("closed dialog stays open, in the top layer or keeps the page inert")
		}

		if sc.dialog.ReturnValue() != "confirm" {
			t.Errorf("ReturnValue = %q, want confirm", sc.dialog.ReturnValue())
		}

		if want := []string{"close"}; !slices.Equal(*got, want) {
			t.Errorf("events = %v, want %v", *got, want)
		}

		if !p.doc.IsElementFocused(sc.opener) {
			t.Error("focus did not return to the opener")
		}
	})
}

func TestP5DialogEscapeAndCancelVeto(t *testing.T) {
	forEachP5Port(t, func(t *testing.T, p p5Port) {
		sc := newDialogScene(p)
		got := record(sc.dialog, event.EventCancel, event.EventClose)
		prevent := true

		sc.dialog.AddEventListener(event.EventCancel, func(ev dom.Event) {
			if prevent {
				ev.PreventDefault()
			}
		})

		if err := sc.dialog.ShowModal(); err != nil {
			t.Fatalf("ShowModal = %v", err)
		}

		p.flush()
		p.click(p.centerOf(t, sc.inside))
		p.play("<Esc>")
		p.flush()

		if !sc.dialog.Open() {
			t.Fatal("vetoed cancel closed the dialog")
		}

		prevent = false

		sc.dialog.RequestClose("done")

		if sc.dialog.Open() || sc.dialog.ReturnValue() != "done" {
			t.Errorf("Open = %t, ReturnValue = %q", sc.dialog.Open(), sc.dialog.ReturnValue())
		}

		if want := []string{"cancel", "cancel", "close"}; !slices.Equal(*got, want) {
			t.Errorf("events = %v, want %v", *got, want)
		}
	})
}

func TestP5DialogEscapeHonorsClosedBy(t *testing.T) {
	tests := []struct {
		name     string
		closedBy dom.DialogClosedBy
		wantOpen bool
	}{
		{name: "auto", closedBy: dom.DialogClosedByAuto},
		{name: "any", closedBy: dom.DialogClosedByAny},
		{name: "closerequest", closedBy: dom.DialogClosedByCloseRequest},
		{name: "none", closedBy: dom.DialogClosedByNone, wantOpen: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			forEachP5Port(t, func(t *testing.T, p p5Port) {
				sc := newDialogScene(p)
				sc.dialog.SetClosedBy(tt.closedBy)

				if err := sc.dialog.ShowModal(); err != nil {
					t.Fatalf("ShowModal = %v", err)
				}

				p.flush()
				p.play("<Esc>")
				p.flush()

				if sc.dialog.Open() != tt.wantOpen {
					t.Errorf("Open = %t, want %t", sc.dialog.Open(), tt.wantOpen)
				}
			})
		})
	}
}

func TestP5DialogBackdropClickUnderClosedByAny(t *testing.T) {
	tests := []struct {
		name     string
		closedBy dom.DialogClosedBy
		wantOpen bool
	}{
		{name: "auto", closedBy: dom.DialogClosedByAuto, wantOpen: true},
		{name: "any", closedBy: dom.DialogClosedByAny},
		{name: "closerequest", closedBy: dom.DialogClosedByCloseRequest, wantOpen: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			forEachP5Port(t, func(t *testing.T, p p5Port) {
				sc := newDialogScene(p)
				sc.dialog.SetClosedBy(tt.closedBy)

				if err := sc.dialog.ShowModal(); err != nil {
					t.Fatalf("ShowModal = %v", err)
				}

				p.flush()
				p.click(p.centerOf(t, sc.inside))

				if !sc.dialog.Open() {
					t.Fatal("click inside the dialog closed it")
				}

				sc.dialog.DispatchEvent(event.NewMouseEvent(
					event.EventClick,
					geom.Point{},
					event.ButtonLeft,
					0,
				))

				if sc.dialog.Open() != tt.wantOpen {
					t.Errorf("Open = %t, want %t", sc.dialog.Open(), tt.wantOpen)
				}
			})
		})
	}
}

func TestP5ConstraintValidationAttributes(t *testing.T) {
	tests := []struct {
		name  string
		attrs map[string]string
		value string
		want  dom.ValidityState
	}{
		{
			name:  "required",
			attrs: map[string]string{"required": ""},
			want:  dom.ValidityState{ValueMissing: true},
		},
		{
			name:  "minlength",
			attrs: map[string]string{"minlength": p5FieldMinLength},
			value: "ab",
			want:  dom.ValidityState{TooShort: true},
		},
		{
			name:  "pattern",
			attrs: map[string]string{"pattern": "[0-9]+"},
			value: "a1",
			want:  dom.ValidityState{PatternMismatch: true},
		},
		{
			name:  "email",
			attrs: map[string]string{"type": "email"},
			value: "nope",
			want:  dom.ValidityState{TypeMismatch: true},
		},
		{
			name:  "valid email",
			attrs: map[string]string{"type": "email"},
			value: "me@example.com",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			forEachP5Port(t, func(t *testing.T, p p5Port) {
				field := p.field()
				p.mount(field.el)

				for name, value := range tt.attrs {
					field.el.SetAttribute(name, value)
				}

				field.setValue(tt.value)

				if got := field.control.Validity(); got != tt.want {
					t.Errorf("Validity() = %+v, want %+v", got, tt.want)
				}

				if field.control.Validity().Valid() != tt.want.Valid() {
					t.Error("Valid() disagrees with the flags")
				}
			})
		})
	}
}

func TestP5ConstraintValidationCheckAndCustom(t *testing.T) {
	forEachP5Port(t, func(t *testing.T, p p5Port) {
		field := p.field()
		field.el.SetAttribute("required", "")
		p.mount(field.el)

		var invalid []dom.Event

		field.el.AddEventListener(event.EventInvalid, func(ev dom.Event) {
			invalid = append(invalid, ev)
		})

		if field.control.CheckValidity() {
			t.Fatal("CheckValidity() = true for an empty required field")
		}

		if len(invalid) != 1 || invalid[0].Bubbles() || !invalid[0].Cancelable() {
			t.Fatalf("invalid events = %d, want one cancelable non-bubbling", len(invalid))
		}

		if field.control.ValidationMessage() == "" {
			t.Error("ValidationMessage() is empty for an invalid field")
		}

		field.setValue("ok")

		if !field.control.CheckValidity() {
			t.Fatalf("filled field invalid: %+v", field.control.Validity())
		}

		field.control.SetCustomValidity("Name is taken")

		if !field.control.Validity().CustomError ||
			field.control.ValidationMessage() != "Name is taken" ||
			field.control.CheckValidity() {
			t.Errorf("custom validity not reported: %+v", field.control.Validity())
		}

		field.control.SetCustomValidity("")

		if !field.control.Validity().Valid() {
			t.Error("clearing the custom message left the field invalid")
		}
	})
}

func TestP5ConstraintValidationReportFocusAndPseudoStates(t *testing.T) {
	forEachP5Port(t, func(t *testing.T, p p5Port) {
		first := p.field()
		second := p.field()
		second.el.SetAttribute("required", "")
		p.mount(p.box(p5Box{}, first.el, second.el))

		first.el.Focus()

		state := p.pseudo(second.el)
		if !state.invalid || state.valid || state.userInvalid {
			t.Fatalf("untouched invalid field pseudo = %+v, want :invalid only", state)
		}

		if second.control.ReportValidity() {
			t.Fatal("ReportValidity() = true for an empty required field")
		}

		if !p.doc.IsElementFocused(second.el) {
			t.Error("ReportValidity did not focus the first invalid control")
		}

		if state := p.pseudo(second.el); !state.invalid || !state.userInvalid {
			t.Errorf("reported pseudo = %+v, want :invalid and :user-invalid", state)
		}

		second.setValue("filled")

		state = p.pseudo(second.el)
		if !state.valid || state.invalid || state.userInvalid {
			t.Errorf("valid field pseudo = %+v, want :valid only", state)
		}

		second.setValue("")
		first.el.Focus()
		second.el.AddEventListener(event.EventInvalid, func(ev dom.Event) {
			ev.PreventDefault()
		})

		second.control.ReportValidity()

		if p.doc.IsElementFocused(second.el) {
			t.Error("a prevented invalid event still moved focus")
		}
	})
}
