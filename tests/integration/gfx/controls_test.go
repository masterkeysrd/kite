package gfx_test

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/offscreen"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/style"
)

func rectOf(t *testing.T, el dom.Element) geom.Rect {
	t.Helper()
	r, ok := el.GetBoundingClientRect()
	if !ok {
		t.Fatalf("no bounds for <%s>", el.TagName())
	}
	return r
}

func clickEl(t *testing.T, env *gfxtest.Environment, el dom.Element) {
	t.Helper()
	r := rectOf(t, el)
	env.Click(r.Origin.X+r.Size.Width/2, r.Origin.Y+r.Size.Height/2)
}

// marks counts the 8px white quads that checkboxes and radios draw when on.
func marks(env *gfxtest.Environment) int {
	n := 0
	for _, q := range env.LastScene().Rects {
		if q.Bounds.Size.Width == 8 && q.Bounds.Size.Height == 8 && q.Background == (backend.Color{R: 1, G: 1, B: 1, A: 1}) {
			n++
		}
	}
	return n
}

func TestSpanFlowsInline(t *testing.T) {
	height := func(children ...any) float32 {
		env := gfxtest.New(t, gfxtest.Config{
			Offscreen: offscreen.Config{Width: 300, Height: 200},
		})
		box := element.Box(children...)
		env.Window.Body().AppendChild(box)
		env.Flush()
		return rectOf(t, box).Size.Height
	}
	one := height(element.Span("alpha"))
	if both := height(element.Span("alpha"), element.Span("beta")); both != one {
		t.Errorf("two spans should share one %gpx line, got %gpx", one, both)
	}
	if one <= 0 {
		t.Error("a span with text has no height")
	}
}

func TestBrEndsTheLine(t *testing.T) {
	height := func(children ...any) float32 {
		env := gfxtest.New(t, gfxtest.Config{
			Offscreen: offscreen.Config{Width: 300, Height: 200},
		})
		box := element.Box(children...)
		env.Window.Body().AppendChild(box)
		env.Flush()
		return rectOf(t, box).Size.Height
	}
	line := height(element.Span("one"), element.Span("two"))
	broken := height(element.Span("one"), element.Br(), element.Span("two"))
	if broken < line*2-1 {
		t.Errorf("<br> should start a second line: %gpx tall, one line is %gpx", broken, line)
	}
	if lines3 := height(element.Span("one"), element.Br(), element.Span("two"), element.Br(), element.Span("three")); lines3 < line*3-1 {
		t.Errorf("two breaks should make three lines, got %gpx", lines3)
	}
	br := element.Br()
	if br.IsFocusable() || !br.IsBr() || br.IsPlaceholderBr() {
		t.Error("a content <br> is a non-focusable newline")
	}
	placeholder := element.NewPlaceholderBr(gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 10, Height: 10},
	}).Window.Document())
	if placeholder.IsBr() || !placeholder.IsPlaceholderBr() {
		t.Error("a placeholder <br> only reserves an empty line and stands for no text")
	}
}

func TestListsDrawMarkersAndStack(t *testing.T) {
	type items struct {
		list dom.Element
		a, b *element.ListItemElement
	}
	build := func(make func(...any) dom.Element) items {
		a, b := element.LI("Alpha"), element.LI("Beta")
		return items{make(a, b), a, b}
	}
	mount := func(it items) *gfxtest.Environment {
		env := gfxtest.New(t, gfxtest.Config{
			Offscreen: offscreen.Config{Width: 300, Height: 200},
		})
		env.Window.Body().AppendChild(it.list)
		env.Flush()
		return env
	}
	bullets := build(func(c ...any) dom.Element { return element.UL(c...) })
	numbered := build(func(c ...any) dom.Element { return element.OL(c...) })
	plain := build(func(c ...any) dom.Element {
		return element.UL(c...).Style(style.S().ListStyleType(style.ListStyleNone))
	})

	plainGlyphs := len(mount(plain).LastScene().Glyphs)
	if plainGlyphs != len("AlphaBeta") {
		t.Fatalf("an unmarked list drew %d glyphs, want one per letter", plainGlyphs)
	}
	bulletEnv := mount(bullets)
	bulletGlyphs := len(bulletEnv.LastScene().Glyphs)
	numberedGlyphs := len(mount(numbered).LastScene().Glyphs)
	if bulletGlyphs <= plainGlyphs || numberedGlyphs <= bulletGlyphs {
		t.Errorf("glyph counts: none=%d bullets=%d numbered=%d; markers should add glyphs, and \"1.\" has two",
			plainGlyphs, bulletGlyphs, numberedGlyphs)
	}

	list, ra, rb := rectOf(t, bullets.list), rectOf(t, bullets.a), rectOf(t, bullets.b)
	if rb.Origin.Y < ra.Origin.Y+ra.Size.Height-0.5 {
		t.Errorf("items overlap: %+v then %+v", ra, rb)
	}
	if ra.Origin.X < list.Origin.X+20 {
		t.Errorf("item content at %g leaves no room for a marker in a list at %g", ra.Origin.X, list.Origin.X)
	}
}

func TestTableAlignsColumnsAndSpans(t *testing.T) {
	span := element.TD("Total").SetColSpan(2)
	head := []*element.TableCellElement{element.TH("Name"), element.TH("Qty")}
	row := []*element.TableCellElement{element.TD("Apple"), element.TD("3")}
	table := element.Table(
		element.THead(element.TR(head[0], head[1])),
		element.TBody(
			element.TR(row[0], row[1]),
			element.TR(span),
		),
	)
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 400, Height: 300},
	})
	env.Window.Body().AppendChild(table)
	env.Flush()

	h0, h1, c0, c1, total := rectOf(t, head[0]), rectOf(t, head[1]), rectOf(t, row[0]), rectOf(t, row[1]), rectOf(t, span)
	if h0.Origin.X != c0.Origin.X || h0.Size.Width != c0.Size.Width || h1.Origin.X != c1.Origin.X {
		t.Errorf("columns are misaligned: header %+v %+v, row %+v %+v", h0, h1, c0, c1)
	}
	if want := c1.Origin.X + c1.Size.Width - c0.Origin.X; total.Size.Width != want {
		t.Errorf("a colspan=2 cell is %g wide, want the two columns' %g", total.Size.Width, want)
	}
	if !(c0.Origin.Y > h0.Origin.Y && total.Origin.Y > c0.Origin.Y) {
		t.Errorf("rows should stack: header %g, row %g, total %g", h0.Origin.Y, c0.Origin.Y, total.Origin.Y)
	}
	if span.ColSpan() != 2 || span.RowSpan() != 1 || element.TD().SetColSpan(0).ColSpan() != 1 {
		t.Error("spans default to one and clamp below it")
	}
}

func TestTableRowSpanReservesTheCell(t *testing.T) {
	tall := element.TD("tall").SetRowSpan(2)
	right := []*element.TableCellElement{element.TD("a"), element.TD("b")}
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 400, Height: 300},
	})
	env.Window.Body().AppendChild(element.Table(element.TBody(
		element.TR(tall, right[0]),
		element.TR(right[1]),
	)))
	env.Flush()
	rt, ra, rb := rectOf(t, tall), rectOf(t, right[0]), rectOf(t, right[1])
	if rt.Size.Height < ra.Size.Height+rb.Size.Height-1 {
		t.Errorf("a rowspan=2 cell is %g tall, want both rows (%g + %g)", rt.Size.Height, ra.Size.Height, rb.Size.Height)
	}
	if ra.Origin.X != rb.Origin.X || ra.Origin.X < rt.Origin.X+rt.Size.Width-0.5 {
		t.Errorf("cells beside a rowspan should share the second column: %+v %+v next to %+v", ra, rb, rt)
	}
}

func TestCheckboxTogglesByClickAndSpace(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 200, Height: 100},
	})
	var changes []bool
	box := element.Checkbox(false).OnChange(func(v bool) { changes = append(changes, v) })
	env.Window.Body().AppendChild(element.Box(box))
	env.Flush()
	if marks(env) != 0 {
		t.Fatal("an unchecked box must not draw its mark")
	}

	clickEl(t, env, box)
	if !box.Checked() || box.Value() != true || len(changes) != 1 || !changes[0] {
		t.Fatalf("click: checked=%v changes=%v", box.Checked(), changes)
	}
	domtest.Expect(t, box).ToBeFocused()
	if marks(env) != 1 {
		t.Errorf("a checked box draws one mark, got %d", marks(env))
	}
	if v, _ := box.Attribute("aria-checked"); v != "true" || box.Role() != "checkbox" {
		t.Errorf("role=%q aria-checked=%q", box.Role(), v)
	}

	env.Play(" ")
	if box.Checked() || len(changes) != 2 || changes[1] {
		t.Fatalf("space: checked=%v changes=%v", box.Checked(), changes)
	}
}

func TestCheckboxProgrammaticChangeDoesNotCallOnChange(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 200, Height: 100},
	})
	calls, events := 0, 0
	box := element.Checkbox(false).OnChange(func(bool) { calls++ })
	box.OnEvent(event.EventChange, func(event.Event) { events++ })
	env.Window.Body().AppendChild(element.Box(box))
	env.Flush()
	box.SetChecked(true)
	box.SetChecked(true)
	if calls != 0 || events != 1 || !box.Checked() {
		t.Errorf("calls=%d events=%d checked=%v; want no callback and one change event", calls, events, box.Checked())
	}
}

func TestDisabledCheckboxIgnoresInput(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 200, Height: 100},
	})
	box := element.Checkbox(false).Disabled(true)
	env.Window.Body().AppendChild(element.Box(box))
	env.Flush()
	clickEl(t, env, box)
	env.Play(" ")
	if box.Checked() || box.IsFocusable() {
		t.Error("a disabled checkbox must not toggle or take focus")
	}
}

func TestLabelActivatesItsControl(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 400, Height: 200},
	})
	// Inline elements have no box to click, so the test gives the labels one.
	block := style.S().Display(style.DisplayInlineBlock)
	byID := element.Checkbox(false).WithID("agree")
	forLabel := element.Label("I agree").For("agree").Style(block)

	wrapped := element.Checkbox(false)
	caption := element.Span("Remember me").Style(block)
	wrapper := element.Label(wrapped, caption).Style(block)

	field := element.TextInput("").WithID("name")
	fieldLabel := element.Label("Name").For("name").Style(block)

	off := element.Checkbox(false).WithID("off").Disabled(true)
	offLabel := element.Label("Off").For("off").Style(block)

	env.Window.Body().AppendChild(element.Box(
		element.Box(byID, forLabel), element.Box(wrapper),
		element.Box(fieldLabel, field), element.Box(off, offLabel),
	))
	env.Flush()

	clickEl(t, env, forLabel)
	if !byID.Checked() {
		t.Error("clicking <label for> should toggle the checkbox it names")
	}
	domtest.Expect(t, byID).ToBeFocused()

	clickEl(t, env, caption)
	if !wrapped.Checked() {
		t.Error("clicking text inside a wrapping label should toggle its checkbox")
	}
	clickEl(t, env, wrapped)
	if wrapped.Checked() {
		t.Error("clicking the checkbox inside its label must toggle it once, not twice")
	}

	clickEl(t, env, fieldLabel)
	domtest.Expect(t, field).ToBeFocused()

	clickEl(t, env, offLabel)
	if off.Checked() {
		t.Error("a label must not activate a disabled control")
	}
	if forLabel.ForID() != "agree" || wrapper.Control() != element.Element(wrapped) {
		t.Errorf("Control lookup: for=%q wrapped=%v", forLabel.ForID(), wrapper.Control())
	}
}

func TestRadioGroupSelectsOneAndNavigatesWithArrows(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 300, Height: 200},
	})
	a, b, c := element.Radio("a"), element.Radio("b"), element.Radio("c")
	var picked []string
	group := element.RadioGroup(element.Box(a, b, c)).OnChange(func(v string) { picked = append(picked, v) })
	env.Window.Body().AppendChild(group)
	env.Flush()
	if group.Value() != "" || a.Checked() || marks(env) != 0 {
		t.Fatal("no radio is selected at first")
	}

	clickEl(t, env, b)
	if group.Value() != "b" || !b.Checked() || a.Checked() || len(picked) != 1 || picked[0] != "b" {
		t.Fatalf("click: value=%q picked=%v", group.Value(), picked)
	}
	if marks(env) != 1 {
		t.Errorf("exactly one radio draws a mark, got %d", marks(env))
	}
	if b.Role() != "radio" || group.Role() != "radiogroup" {
		t.Errorf("roles: radio=%q group=%q", b.Role(), group.Role())
	}

	env.Play("<Down>")
	domtest.Expect(t, c).ToBeFocused()
	if group.Value() != "c" {
		t.Errorf("Down should select the next radio, value=%q", group.Value())
	}
	env.Play("<Right>")
	if group.Value() != "a" {
		t.Errorf("selection should wrap to the first radio, value=%q", group.Value())
	}
	env.Play("<Up>")
	if group.Value() != "c" {
		t.Errorf("Up from the first radio should wrap to the last, value=%q", group.Value())
	}
	if len(picked) != 4 {
		t.Errorf("picked=%v, want one callback per user selection", picked)
	}

	group.SetValue("a")
	if len(picked) != 4 || !a.Checked() || c.Checked() {
		t.Errorf("SetValue must update the radios without a callback: picked=%v", picked)
	}
}

func TestDisabledRadioGroupIgnoresInput(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 300, Height: 200},
	})
	a, b := element.Radio("a"), element.Radio("b")
	group := element.RadioGroup(a, b).Disabled(true)
	env.Window.Body().AppendChild(group)
	env.Flush()
	clickEl(t, env, a)
	if group.Value() != "" || a.IsFocusable() {
		t.Error("a disabled group must not select or take focus")
	}
	group.Disabled(false)
	b.Disabled(true)
	clickEl(t, env, b)
	if group.Value() != "" {
		t.Error("a disabled radio must not select")
	}
	clickEl(t, env, a)
	if group.Value() != "a" {
		t.Error("an enabled radio should select")
	}
}
