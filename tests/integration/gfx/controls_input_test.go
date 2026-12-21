package gfx_test

import (
	"testing"
	"time"

	"github.com/masterkeysrd/kite/gfx/backend"

	"github.com/masterkeysrd/kite/gfx/ui/uitest"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/gfx/ui"
	"github.com/masterkeysrd/kite/kitex"
)

var accentColor = backend.RGBA8(0x00, 0x66, 0xcc, 0xff)

// fillRect returns the progress fill: the accent quad as tall as the track.
func fillRect(env *gfxtest.Environment) (geom.Rect, bool) {
	for _, q := range env.LastScene().Rects {
		if q.Background == accentColor && q.Bounds.Size.Height == 8 {
			return q.Bounds, true
		}
	}
	return geom.Rect{}, false
}

func TestProgressFillTracksTheValue(t *testing.T) {
	for _, tc := range []struct {
		name  string
		value float32
		max   float32
		want  float32
	}{
		{"empty", 0, 0, 0},
		{"quarter", 0.25, 0, 40},
		{"full", 1, 0, 160},
		{"scaled maximum", 50, 200, 40},
		{"clamped above", 3, 0, 160},
		{"clamped below", -1, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := gfxtest.New(t, gfxtest.Config{
				Headless: gfxtest.WindowConfig{Width: 300, Height: 100},
			})
			bar := element.Progress(tc.value)
			if tc.max > 0 {
				bar.SetMax(tc.max)
			}
			env.Window.Body().AppendChild(element.Box(bar))
			env.Flush()
			track := rectOf(t, bar)
			if track.Size.Width != 160 || track.Size.Height != 8 {
				t.Fatalf("track %+v, want 160×8", track.Size)
			}
			fill, drawn := fillRect(env)
			if tc.want == 0 {
				if drawn && fill.Size.Width > 0 {
					t.Errorf("fill %+v should be empty", fill)
				}
				return
			}
			if !drawn || fill.Size.Width != tc.want || fill.Origin.X != track.Origin.X {
				t.Errorf("fill %+v (drawn=%v), want %gpx from the track's left edge", fill, drawn, tc.want)
			}
		})
	}
}

func TestProgressExposesItsValue(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: 300, Height: 100},
	})
	bar := element.Progress(0.5)
	env.Window.Body().AppendChild(element.Box(bar))
	env.Flush()
	attr := func(name string) string { v, _ := bar.Attribute(name); return v }
	if bar.Role() != "progressbar" || attr("aria-valuenow") != "0.5" || attr("aria-valuemax") != "1" || attr("aria-valuemin") != "0" {
		t.Errorf("role=%q now=%q max=%q min=%q", bar.Role(), attr("aria-valuenow"), attr("aria-valuemax"), attr("aria-valuemin"))
	}
	bar.SetIndeterminate(true)
	if bar.HasAttribute("aria-valuenow") || !bar.Indeterminate() {
		t.Error("an indeterminate bar has no current value")
	}
	if bar.SetValue(0.75).Indeterminate() || attr("aria-valuenow") != "0.75" {
		t.Error("setting a value ends the indeterminate state")
	}
	if bar.SetMax(-5).Max() != 1 {
		t.Error("a non-positive maximum falls back to 1")
	}
}

func TestIndeterminateProgressSlidesAndStops(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: 300, Height: 100},
	})
	bar := element.Progress(0)
	bar.SetIndeterminate(true)
	env.Window.Body().AppendChild(element.Box(bar))
	env.Flush()
	track := rectOf(t, bar)
	start, ok := fillRect(env)
	if !ok || start.Size.Width != 64 {
		t.Fatalf("an indeterminate fill is 40%% of the track (64px), got %+v drawn=%v", start, ok)
	}

	moved := false
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline) && !moved; {
		time.Sleep(20 * time.Millisecond)
		env.Flush()
		if now, _ := fillRect(env); now.Origin.X > start.Origin.X+2 {
			moved = true
			if now.Origin.X+now.Size.Width > track.Origin.X+track.Size.Width+0.5 {
				t.Errorf("the segment %+v left its track %+v", now, track)
			}
		}
	}
	if !moved {
		t.Fatal("the indeterminate segment never moved")
	}

	bar.SetValue(0.5)
	env.Flush()
	time.Sleep(60 * time.Millisecond)
	env.Flush()
	if fill, _ := fillRect(env); fill.Origin.X != track.Origin.X || fill.Size.Width != 80 {
		t.Errorf("a determinate bar fills from the left edge: %+v", fill)
	}
}

func TestProgressDoesNotRestartWhenReRendered(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: 300, Height: 100},
	})
	bar := element.Progress(0)
	bar.SetIndeterminate(true)
	env.Window.Body().AppendChild(element.Box(bar))
	env.Flush()
	var advanced geom.Rect
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); {
		time.Sleep(20 * time.Millisecond)
		env.Flush()
		advanced, _ = fillRect(env)
		if advanced.Origin.X > rectOf(t, bar).Origin.X+10 {
			break
		}
	}
	bar.SetIndeterminate(true)
	bar.FillStyle(style.S().Background(style.Hex("#0066cc")))
	env.Flush()
	after, _ := fillRect(env)
	if after.Origin.X < advanced.Origin.X-1 {
		t.Errorf("re-applying the same props sent the segment back from %g to %g", advanced.Origin.X, after.Origin.X)
	}
}

func TestOffscreenIndeterminateProgressPausesAndResumesOnScroll(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: 300, Height: 120},
	})
	bar := element.Progress(0)
	bar.SetIndeterminate(true)

	spacer := element.Box().Style(style.S().
		Display(style.DisplayBlock).
		Height(style.Px(400)))
	scroller := element.Box(spacer, bar).Style(style.S().
		Display(style.DisplayBlock).
		Width(style.Px(300)).
		Height(style.Px(120)).
		OverflowY(style.OverflowAuto).
		OverflowX(style.OverflowHidden))

	env.Window.Body().AppendChild(scroller)
	env.Flush()

	if _, ok := fillRect(env); ok {
		t.Fatal("offscreen indeterminate progress bar should be culled from scene")
	}
	// While scrolled offscreen, the progress bar must not request further frames.
	if env.Window.StepFrame() {
		t.Fatal("offscreen indeterminate progress bar scheduled an idle frame")
	}

	// Scroll the progress bar into view; it must resume and schedule the next frame.
	scroller.ScrollTo(0, 360)
	env.Flush()
	start, ok := fillRect(env)
	if !ok {
		t.Fatal("scrolled-in indeterminate progress bar was not painted")
	}
	if !env.Window.StepFrame() {
		t.Fatal("visible indeterminate progress bar did not schedule a follow-up frame")
	}
	if bar.IsDirtyStyle() {
		t.Fatal("paint-driven indeterminate tick must not dirty element style")
	}

	moved := false
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline) && !moved; {
		time.Sleep(15 * time.Millisecond)
		env.Window.StepFrame()
		if now, ok := fillRect(env); ok && now.Origin.X > start.Origin.X+1 {
			moved = true
		}
	}
	if !moved {
		t.Fatal("visible indeterminate progress bar did not advance after scrolling into view")
	}

	// Scroll back above the fold; animation must pause again (zero idle frames).
	scroller.ScrollTo(0, 0)
	env.Flush()
	if env.Window.StepFrame() {
		t.Fatal("indeterminate progress bar kept scheduling frames after scrolling offscreen")
	}
}

func TestStyleTransformMovesPaintedBoxWithoutAffectingLayout(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: 200, Height: 100},
	})
	box := element.Box().Style(style.S().
		Width(style.Px(40)).
		Height(style.Px(20)).
		Background(style.Hex("#0066cc")).
		Transform(style.Translate(style.Px(10), style.Pct(50))))
	env.Window.Body().AppendChild(element.Box(box))
	env.Flush()

	// The client rect follows the paint-time transform of (+10, +10).
	layoutRect := rectOf(t, box)
	if layoutRect.Origin.X != 10 || layoutRect.Origin.Y != 10 {
		t.Fatalf("client rect origin = %+v, want (10, 10)", layoutRect.Origin)
	}
	found := false
	for _, q := range env.LastScene().Rects {
		if q.Background == accentColor {
			found = true
			if q.Bounds.Origin.X != 10 || q.Bounds.Origin.Y != 10 {
				t.Fatalf("transformed quad origin = %+v, want (10, 10)", q.Bounds.Origin)
			}
		}
	}
	if !found {
		t.Fatal("transformed quad was not painted")
	}
}

func dialogApp(cancels *int, closed *bool) kitex.Node {
	return dialogDemo.Props(dialogProps{cancels: cancels, closed: closed})
}

type dialogProps struct {
	cancels *int
	closed  *bool
}

var dialogDemo = kitex.FC("DialogDemo", func(p dialogProps) kitex.Node {
	open, setOpen := kitex.UseState(false)
	card := style.S().Width(style.Px(200)).Height(style.Px(100)).Background(style.White)
	handleCancel := func(e event.Event) {
		*p.cancels++
		if !*p.closed {
			e.PreventDefault()
		}
	}

	handleClose := func(event.Event) {
		setOpen(false)
	}

	var dialog kitex.Node
	if open() {
		dialog = ui.Dialog(ui.DialogProps{
			ID:       "dialog",
			Open:     true,
			Modal:    true,
			ClosedBy: dom.DialogClosedByAny,
			OnCancel: handleCancel,
			OnClose:  handleClose,
		},
			ui.Box(ui.BoxProps{ID: "card", Style: card},
				ui.Button(ui.ButtonProps{ID: "yes"}, kitex.Text("Yes")),
				ui.Button(ui.ButtonProps{ID: "no", OnPress: func() { setOpen(false) }}, kitex.Text("No")),
			),
		)
	}
	return ui.Box(ui.BoxProps{},
		ui.Button(ui.ButtonProps{ID: "open", OnPress: func() { setOpen(true) }}, kitex.Text("Open")),
		ui.Button(ui.ButtonProps{ID: "other"}, kitex.Text("Other")),
		dialog,
	)
})

func focusedID(env *gfxtest.Environment) string {
	if el, ok := env.Window.FocusedTarget().(dom.Element); ok {
		return el.ID()
	}
	return ""
}

func TestDialogCoversTheWindowAndTrapsFocus(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: 400, Height: 300},
	})
	cancels, closeOnCancel := 0, true
	uitest.Mount(t, env, dialogApp(&cancels, &closeOnCancel))
	env.Flush()
	if env.GetNodeByID("dialog") != nil {
		t.Fatal("the dialog is open before it was asked for")
	}
	env.User().Click(env.GetNodeByID("open"))
	dialog := env.GetNodeByID("dialog")
	if dialog == nil {
		t.Fatal("the dialog did not open")
	}
	if r := rectOf(t, dialog); r != (geom.Rect{Size: geom.Size{Width: 400, Height: 300}}) {
		t.Errorf("the dialog should fill the window, got %+v", r)
	}
	if role, _ := dialog.Attribute("role"); role != "dialog" {
		t.Errorf("role = %q", role)
	}
	if got := focusedID(env); got != "dialog" {
		t.Errorf("focus after opening is %q, want the dialog", got)
	}
	card := rectOf(t, env.GetNodeByID("card"))
	if mid := card.Origin.X + card.Size.Width/2; mid < 199 || mid > 201 {
		t.Errorf("the card is centered at x=%g, want 200", mid)
	}

	seen := map[string]bool{}
	for range 6 {
		env.Play("<Tab>")
		seen[focusedID(env)] = true
	}
	if seen["open"] || seen["other"] || !seen["yes"] || !seen["no"] {
		t.Errorf("Tab visited %v; focus must stay among the dialog's own controls", seen)
	}
}

func TestDialogCancelAndFocusRestore(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: 400, Height: 300},
	})
	cancels, closeOnCancel := 0, true
	uitest.Mount(t, env, dialogApp(&cancels, &closeOnCancel))
	env.Flush()
	env.User().Click(env.GetNodeByID("open"))

	card := rectOf(t, env.GetNodeByID("card"))
	if mid := card.Origin.X + card.Size.Width/2; mid < 199 || mid > 201 {
		t.Fatalf("the card is centered at x=%g, want 200", mid)
	}
	env.User().Click(env.GetNodeByID("card"))
	if cancels != 0 {
		t.Fatal("clicking inside the card must not cancel")
	}

	env.Click(5, 5)
	if cancels != 1 || env.GetNodeByID("dialog") != nil {
		t.Fatalf("clicking the dimmed area: cancels=%d open=%v", cancels, env.GetNodeByID("dialog") != nil)
	}
	if got := focusedID(env); got != "open" {
		t.Errorf("focus after closing is %q, want the button that opened it", got)
	}

	env.User().Click(env.GetNodeByID("open"))
	env.Play("<Esc>")
	if cancels != 2 || env.GetNodeByID("dialog") != nil {
		t.Errorf("Escape: cancels=%d open=%v", cancels, env.GetNodeByID("dialog") != nil)
	}

	closeOnCancel = false
	env.User().Click(env.GetNodeByID("open"))
	env.Play("<Esc>")
	if cancels != 3 || env.GetNodeByID("dialog") == nil {
		t.Error("a cancel event the owner prevents keeps the dialog open")
	}
	env.User().Click(env.GetNodeByID("no"))
	if env.GetNodeByID("dialog") != nil {
		t.Error("the owner can close the dialog from inside it")
	}
}

func TestDialogKeepsWheelInput(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: 400, Height: 300},
	})
	page := element.Box(element.Box().Style(style.S().Height(style.Px(900)))).Style(style.S().
		Width(style.Pct(100)).Height(style.Pct(100)).
		OverflowY(style.OverflowAuto).OverflowX(style.OverflowHidden))
	env.Window.Body().AppendChild(page)
	env.Flush()
	env.Wheel(200, 150, 0, 40)
	if _, y := page.Scroll(); y != 40 {
		t.Fatalf("without a dialog the wheel scrolls the page, offset=%g", y)
	}

	dialog := element.Dialog(element.Box().Style(style.S().Width(style.Px(100)).Height(style.Px(60))))
	page.AppendChild(dialog)
	if err := dialog.ShowModal(); err != nil {
		t.Fatalf("ShowModal = %v", err)
	}
	env.Flush()
	env.Wheel(200, 150, 0, 40)
	env.Wheel(10, 10, 0, 40)
	if _, y := page.Scroll(); y != 40 {
		t.Errorf("the wheel over a dialog must not scroll the page behind it, offset=%g", y)
	}
}

func caretOf(env *gfxtest.Environment) (backend.Rect, bool) {
	for _, q := range env.LastScene().Rects {
		if q.Background.A == 1 && q.Bounds.Size.Width <= 2 && q.Bounds.Size.Height > 10 {
			return q, true
		}
	}
	return backend.Rect{}, false
}

func TestTextAreaEditsAcrossLines(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: 400, Height: 300},
	})
	var changes []string
	area := element.TextArea("").OnChange(func(v string) { changes = append(changes, v) })
	env.Window.Body().AppendChild(element.Box(area))
	env.Flush()
	area.Focus()
	env.Flush()

	env.Play("hello", "<Enter>", "world")
	if area.Value() != "hello\nworld" {
		t.Fatalf("value = %q", area.Value())
	}
	if len(changes) != 11 || changes[len(changes)-1] != "hello\nworld" {
		t.Errorf("OnChange ran %d times, last %q", len(changes), changes[len(changes)-1])
	}
	first := env.LastScene().Glyphs[0].Bounds
	last := env.LastScene().Glyphs[len(env.LastScene().Glyphs)-1].Bounds
	if last.Origin.Y < first.Origin.Y+15 || last.Origin.X > first.Origin.X+60 {
		t.Errorf("the second line should sit below the first: %+v then %+v", first, last)
	}
	caret, ok := caretOf(env)
	if !ok || caret.Bounds.Origin.Y < first.Origin.Y+15 {
		t.Errorf("the caret %+v (drawn=%v) should be on the second line", caret.Bounds, ok)
	}
	if area.FirstChild() != nil {
		t.Error("the UA subtree leaked into the public traversal")
	}
}

func TestTextAreaCaretMovesBetweenLines(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: 400, Height: 300},
	})
	area := element.TextArea("one\ntwo\nthree")
	env.Window.Body().AppendChild(element.Box(area))
	env.Flush()
	area.Focus()
	env.Flush()

	if area.CaretOffset() != len("one\ntwo\nthree") {
		t.Fatalf("the caret starts at the end, got %d", area.CaretOffset())
	}
	env.Play("<Up>")
	if got := area.CaretOffset(); got < len("one\n") || got > len("one\ntwo") {
		t.Errorf("Up should land on the second line, got offset %d", got)
	}
	env.Play("<Up>")
	if got := area.CaretOffset(); got > len("one") {
		t.Errorf("Up again should reach the first line, got offset %d", got)
	}
	env.Play("<Down>", "<Down>")
	if got := area.CaretOffset(); got < len("one\ntwo\n") {
		t.Errorf("two Downs should return to the last line, got offset %d", got)
	}
	env.Play("<Home>")
	if got := area.CaretOffset(); got != 0 {
		t.Errorf("Home goes to the start of the text (the shared controller is not line-aware), got %d", got)
	}
	env.Play("<End>")
	if got := area.CaretOffset(); got != len("one\ntwo\nthree") {
		t.Errorf("End goes to the end of the text, got %d", got)
	}
}

func TestTextAreaTrailingNewlineKeepsAnEmptyLine(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: 400, Height: 300},
	})
	area := element.TextArea("abc\n")
	env.Window.Body().AppendChild(element.Box(area))
	env.Flush()
	area.Focus()
	env.Flush()
	glyph := env.LastScene().Glyphs[0].Bounds
	caret, ok := caretOf(env)
	if !ok || caret.Bounds.Origin.Y < glyph.Origin.Y+15 || caret.Bounds.Origin.X > glyph.Origin.X+5 {
		t.Errorf("after a final newline the caret sits at the start of an empty line: caret %+v, text %+v", caret.Bounds, glyph)
	}
}

func TestTextAreaPlaceholderAndNewlineNormalizing(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: 400, Height: 300},
	})
	area := element.TextArea("").Placeholder("Write something")
	env.Window.Body().AppendChild(element.Box(area))
	env.Flush()
	if got := len(env.LastScene().Glyphs); got != len("Write something")-1 {
		t.Errorf("placeholder drew %d glyphs, want one per non-space letter (%d)", got, len("Write something")-1)
	}
	if area.Value() != "" {
		t.Error("the placeholder is never the value")
	}

	area.Focus()
	env.Play("Hi")
	if got := len(env.LastScene().Glyphs); got != 2 {
		t.Errorf("typing should replace the placeholder, glyphs=%d", got)
	}

	env.Window.SendPaste("a\r\nb\rc")
	env.Flush()
	if area.Value() != "Hia\nb\nc" {
		t.Errorf("pasted line endings should become newlines, value = %q", area.Value())
	}
	if area.SetValue("x\r\ny"); area.Value() != "x\ny" {
		t.Errorf("SetValue should normalize line endings, value = %q", area.Value())
	}
	if element.TextArea("p\r\nq").Value() != "p\nq" {
		t.Error("the initial value should be normalized too")
	}
}

func TestTextAreaWrapsAndScrollsToTheCaret(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: 400, Height: 300},
	})
	long := element.TextArea("")
	env.Window.Body().AppendChild(element.Box(long))
	env.Flush()
	long.Focus()
	env.Flush()
	env.Window.SendPaste("alpha beta gamma delta epsilon zeta eta theta iota kappa lambda mu nu xi omicron")
	env.Flush()
	rows := map[float32]bool{}
	for _, g := range env.LastScene().Glyphs {
		rows[g.Bounds.Origin.Y] = true
	}
	if len(rows) < 3 {
		t.Errorf("a long line should wrap inside the field, glyph rows: %d", len(rows))
	}

	tall := element.TextArea("")
	env2 := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: 400, Height: 300},
	})
	env2.Window.Body().AppendChild(element.Box(tall))
	env2.Flush()
	tall.Focus()
	env2.Flush()
	for range 12 {
		env2.Play("line", "<Enter>")
	}
	env2.Flush()
	if _, y := tall.Scroll(); y <= 0 {
		t.Errorf("typing past the bottom should scroll the caret into view, scroll=%g", y)
	}
	if caret, ok := caretOf(env2); !ok || caret.Bounds.Origin.Y > rectOf(t, tall).Origin.Y+rectOf(t, tall).Size.Height {
		t.Errorf("the caret %+v must stay inside the field (drawn=%v)", caret.Bounds, ok)
	}
}

func TestTextAreaSelectionAndDisabled(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: 400, Height: 300},
	})
	area := element.TextArea("first\nsecond")
	env.Window.Body().AppendChild(element.Box(area))
	env.Flush()
	area.Focus()
	env.Flush()

	env.Play("<Shift+Left>", "<Shift+Left>")
	start, end := area.SelectionRange()
	if start != len("first\nsecond") || end != start-2 {
		t.Errorf("selection = (%d,%d)", start, end)
	}
	if _, drawn := caretOf(env); drawn {
		t.Error("the caret is hidden while text is selected")
	}

	area.SetSelectionRange(len("first\nsecond"), len("first\nsecond"))
	area.Disabled(true)
	env.Play("x")
	if area.Value() != "first\nsecond" || area.IsFocusable() {
		t.Errorf("a disabled field ignores typing: value=%q", area.Value())
	}
}

func TestDeclarativeControlsFollowTheirProps(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: 400, Height: 400},
	})
	var (
		checked  = false
		radio    = "b"
		text     = "seed"
		progress = float32(0.5)
	)
	var rerender func()
	App := kitex.FC("Controls", func(kitex.NoProps) kitex.Node {
		tick, setTick := kitex.UseState(0)
		rerender = func() { setTick(tick() + 1) }
		return ui.Box(ui.BoxProps{},
			ui.Checkbox(ui.CheckboxProps{ID: "box", Checked: checked, OnChange: func(v bool) { checked = v }}),
			ui.RadioGroup(ui.RadioGroupProps{ID: "group", Value: radio, OnChange: func(v string) { radio = v }},
				ui.Radio(ui.RadioProps{ID: "ra", Value: "a"}),
				ui.Radio(ui.RadioProps{ID: "rb", Value: "b"}),
			),
			ui.TextArea(ui.TextAreaProps{ID: "area", Value: text, OnChange: func(v string) { text = v }}),
			ui.Progress(ui.ProgressProps{ID: "bar", Value: progress}),
			ui.Label(ui.LabelProps{ID: "label", For: "box", Style: style.S().Display(style.DisplayInlineBlock)}, kitex.Text("Agree")),
		)
	})
	uitest.Mount(t, env, App())
	env.Flush()

	box := env.GetNodeByID("box").(*element.CheckboxElement)
	group := env.GetNodeByID("group").(*element.RadioGroupElement)
	area := env.GetNodeByID("area").(*element.TextAreaElement)
	bar := env.GetNodeByID("bar").(*element.ProgressElement)
	if box.Role() != "checkbox" || group.Role() != "radiogroup" || bar.Role() != "progressbar" {
		t.Errorf("default roles must survive prop application: %q %q %q", box.Role(), group.Role(), bar.Role())
	}
	if group.Value() != "b" || !env.GetNodeByID("rb").(*element.RadioElement).Checked() {
		t.Fatalf("the group should start with b selected, value=%q", group.Value())
	}
	if area.Value() != "seed" || bar.Value() != 0.5 {
		t.Fatalf("initial props: area=%q bar=%v", area.Value(), bar.Value())
	}

	env.User().Click(env.GetNodeByID("label"))
	if !checked || !box.Checked() {
		t.Error("clicking the label should toggle the declarative checkbox and report it")
	}
	env.User().Click(env.GetNodeByID("ra"))
	if radio != "a" || group.Value() != "a" {
		t.Errorf("selecting a radio should report it: radio=%q group=%q", radio, group.Value())
	}
	area.Focus()
	env.Play("!")
	if text != "seed!" {
		t.Errorf("typing should report through OnChange, got %q", text)
	}

	// Props overwrite the state only when they change. Re-render once so the
	// app's own state catches up with what the user did, then change it.
	rerender()
	env.Flush()
	if !box.Checked() || group.Value() != "a" || area.Value() != "seed!" {
		t.Fatalf("an unchanged-by-the-app render keeps the user's choices: checked=%v group=%q area=%q",
			box.Checked(), group.Value(), area.Value())
	}
	checked, radio, text, progress = false, "b", "reset", 0.9
	rerender()
	env.Flush()
	if box.Checked() || group.Value() != "b" || area.Value() != "reset" || bar.Value() != 0.9 {
		t.Errorf("new props should win: checked=%v group=%q area=%q bar=%v", box.Checked(), group.Value(), area.Value(), bar.Value())
	}
}

func TestControlsDarkThemeContrastAndLiveColorSchemeSwitch(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{
			Width:       400,
			Height:      300,
			ColorScheme: gfx.ColorSchemeLight,
		},
	})
	input := element.TextInput("InputText")
	area := element.TextArea("AreaText")
	sel := element.Select(element.Option("a", "SelectText"))
	sel.SetValue("a")

	// Mount inside a container with light inherited ink (like a dark card).
	root := element.Box(input, area, sel).Style(style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		RowGap(8).
		Color(style.Hex("#f1f5f9")).
		Background(style.Hex("#0f172a")))
	env.Window.Body().AppendChild(root)
	env.Flush()

	luminance := func(c backend.Color) float32 {
		return 0.2126*c.R + 0.7152*c.G + 0.0722*c.B
	}
	checkContrast := func(mode string) {
		t.Helper()
		for _, tc := range []struct {
			name string
			el   dom.Element
		}{
			{"TextInput", input},
			{"TextArea", area},
			{"Select", sel},
		} {
			comp, ok := env.GetComputedStyle(tc.el)
			if !ok {
				t.Fatalf("%s: missing computed style for %s", mode, tc.name)
			}
			bgLum := luminance(backend.Color{R: float32(comp.Background.R) / 255, G: float32(comp.Background.G) / 255, B: float32(comp.Background.B) / 255})
			fgLum := luminance(backend.Color{R: float32(comp.Color.R) / 255, G: float32(comp.Color.G) / 255, B: float32(comp.Color.B) / 255})
			diff := bgLum - fgLum
			if diff < 0 {
				diff = -diff
			}
			if diff < 0.5 {
				t.Fatalf("%s %s: low contrast bg=%v fg=%v (lum diff=%.2f)", mode, tc.name, comp.Background, comp.Color, diff)
			}
		}
	}

	checkContrast("light")
	inLight, _ := env.GetComputedStyle(input)

	env.Window.SetColorScheme(gfx.ColorSchemeDark)
	env.Flush()
	checkContrast("dark")
	inDark, _ := env.GetComputedStyle(input)

	if inDark.Background == inLight.Background {
		t.Fatalf("TextInput background did not adapt to ColorSchemeDark: %v", inDark.Background)
	}
	if luminance(backend.Color{R: float32(inDark.Background.R) / 255, G: float32(inDark.Background.G) / 255, B: float32(inDark.Background.B) / 255}) >= 0.3 {
		t.Fatalf("TextInput dark background should be dark, got %v", inDark.Background)
	}
}
