package gfx_test

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/offscreen"
	"github.com/masterkeysrd/kite/gfx/style"
	internalDOM "github.com/masterkeysrd/kite/internal/dom"
)

func TestTextInputEditing(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 300, Height: 150},
	})
	input := element.TextInput("").Placeholder("Hint").Password(true)
	env.Window.Body().AppendChild(input)
	env.Flush()
	if input.FirstChild() != nil {
		t.Fatal("public traversal exposed UA content")
	}
	content := func() string {
		for child := range internalDOM.LayoutChildren(input) {
			return child.TextContent()
		}
		return ""
	}
	if got := content(); got != "Hint" {
		t.Fatalf("placeholder = %q", got)
	}
	input.Focus()
	env.Play("aé", "<Shift+Left>")
	start, end := input.SelectionRange()
	if start == end || content() != "••" {
		t.Errorf("selection = (%d,%d), display = %q", start, end, content())
	}
	env.Play("b")
	domtest.Expect(t, input).ToHaveValue("ab")
}

func TestButtonActivation(t *testing.T) {
	for _, tc := range []struct {
		name     string
		disabled bool
		want     int
	}{
		{"enabled", false, 3},
		{"disabled", true, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := gfxtest.New(t, gfxtest.Config{
				Offscreen: offscreen.Config{Width: 200, Height: 100},
			})
			clicks := 0
			button := element.Button("Press").
				Disabled(tc.disabled).
				OnClick(func(*event.MouseEvent) {
					clicks++
				})
			env.Window.Body().AppendChild(button)
			env.Flush()
			env.Click(2, 2)
			env.Play("<Enter>", " ")
			if clicks != tc.want {
				t.Errorf("clicks = %d, want %d", clicks, tc.want)
			}
		})
	}
}

// Regression: focused GFX text inputs painted their text at the top of the
// content box and a fixed 2px caret as tall as the whole line box. The text
// must be vertically centered, and the caret must hug the glyphs and scale
// with the font size.
func TestTextInputTextAndCaretAlignment(t *testing.T) {
	span := func(env *gfxtest.Environment) (text geom.Rect, caret geom.Rect) {
		scene := env.LastScene()
		top, bottom := float32(1e9), float32(-1e9)
		var right float32
		for _, g := range scene.Glyphs {
			top, bottom = min(top, g.Bounds.Origin.Y), max(bottom, g.Bounds.Origin.Y+g.Bounds.Size.Height)
			right = max(right, g.Bounds.Origin.X+g.Bounds.Size.Width)
		}
		text = geom.Rect{Origin: geom.Point{Y: top}, Size: geom.Size{Width: right, Height: bottom - top}}
		for _, q := range scene.DocumentRects() {
			if q.Background.A == 0 {
				continue // the focus ring is an outline, not the caret
			}
			caret = q.Bounds
		}
		return text, caret
	}
	for _, tc := range []struct {
		name  string
		style style.Style
	}{
		{"default", style.S()},
		{"tall", style.S().Height(style.Px(60))},
		{"large font", style.S().FontSize(28)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := gfxtest.New(t, gfxtest.Config{
				Offscreen: offscreen.Config{Width: 300, Height: 150},
			})
			input := element.TextInput("Hello").Style(tc.style)
			env.Window.Body().AppendChild(input)
			env.Flush()
			input.Focus()
			env.Flush()
			box, _ := input.GetBoundingClientRect()
			text, caret := span(env)
			boxMid, textMid := box.Origin.Y+box.Size.Height/2, text.Origin.Y+text.Size.Height/2
			if d := textMid - boxMid; d < -2 || d > 2 {
				t.Errorf("text center %g, input center %g", textMid, boxMid)
			}
			caretMid := caret.Origin.Y + caret.Size.Height/2
			if d := caretMid - textMid; d < -3 || d > 3 {
				t.Errorf("caret center %g, text center %g", caretMid, textMid)
			}
			if caret.Size.Height < text.Size.Height || caret.Size.Height > text.Size.Height*1.6 {
				t.Errorf("caret height %g, text height %g", caret.Size.Height, text.Size.Height)
			}
			if d := caret.Origin.X - text.Size.Width; d < -3 || d > 3 {
				t.Errorf("caret x %g, text end %g", caret.Origin.X, text.Size.Width)
			}
		})
	}

	small, large := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 300, Height: 150},
	}), gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 300, Height: 150},
	})
	for env, size := range map[*gfxtest.Environment]float32{small: 14, large: 40} {
		input := element.TextInput("Hi").Style(style.S().FontSize(size))
		env.Window.Body().AppendChild(input)
		env.Flush()
		input.Focus()
		env.Flush()
	}
	_, a := span(small)
	_, b := span(large)
	if b.Size.Height <= a.Size.Height*2 || b.Size.Width <= a.Size.Width {
		t.Errorf("caret does not scale with font size: %+v vs %+v", a, b)
	}
}

// Regression: password inputs drew the font's bullet glyph, which is small and
// sits at a font-dependent height, so the dots looked off-center next to a
// full-height caret. Dots are now drawn as discs centered on the font box.
func TestPasswordInputDiscsAreCentered(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 300, Height: 150},
	})
	input := element.TextInput("secret").Password(true).Placeholder("Password")
	env.Window.Body().AppendChild(input)
	env.Flush()
	input.Focus()
	env.Flush()
	scene := env.LastScene()
	if len(scene.Glyphs) != 0 {
		t.Fatalf("password value painted %d glyphs", len(scene.Glyphs))
	}
	var discs []geom.Rect
	var caret geom.Rect
	inputBox, ok := input.GetBoundingClientRect()
	if !ok {
		t.Fatal("missing password bounds")
	}
	for _, q := range scene.DocumentRects() {
		if q.Bounds == inputBox {
			continue
		}
		switch {
		case q.Background.A == 0:
			// The focus ring is an outline, not a dot or the caret.
		case q.Bounds.Size.Width <= 1:
			caret = q.Bounds
		default:
			discs = append(discs, q.Bounds)
		}
	}
	if len(discs) != len("secret") {
		t.Fatalf("got %d discs, want one per character", len(discs))
	}
	caretMid := caret.Origin.Y + caret.Size.Height/2
	for i, d := range discs {
		if d.Size.Width != d.Size.Height {
			t.Errorf("disc %d is not round: %+v", i, d.Size)
		}
		if mid := d.Origin.Y + d.Size.Height/2; mid < caretMid-2 || mid > caretMid+2 {
			t.Errorf("disc %d center %g, caret center %g", i, mid, caretMid)
		}
		if i > 0 && d.Origin.X <= discs[i-1].Origin.X+discs[i-1].Size.Width-1 {
			t.Errorf("disc %d overlaps its neighbor", i)
		}
	}
	if last := discs[len(discs)-1]; caret.Origin.X < last.Origin.X+last.Size.Width {
		t.Errorf("caret %g sits inside the last disc ending at %g", caret.Origin.X, last.Origin.X+last.Size.Width)
	}

	input.SetValue("")
	env.Flush()
	if len(env.LastScene().Glyphs) == 0 {
		t.Error("placeholder must be painted as text, not masked")
	}
}

// Regression: clicking outside every focusable element left the previously
// focused control focused, so its caret kept rendering and it kept receiving keys.
func TestClickOutsideBlursFocusedInput(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 300, Height: 150},
	})
	input := element.TextInput("Hello")
	env.Window.Body().AppendChild(input)
	env.Flush()
	env.User().Click(input)

	domtest.Expect(t, input).ToBeFocused()

	env.Click(280, 140)
	if env.Window.FocusedTarget() != nil && env.Window.FocusedTarget() == dom.Element(input) {
		t.Fatal("input kept focus after clicking outside")
	}
	for _, q := range env.LastScene().DocumentRects() {
		if q.Bounds.Size.Width < 3 {
			t.Fatal("caret still painted after the input lost focus")
		}
	}
	env.Play("x")
	domtest.Expect(t, input).ToHaveValue("Hello")
}

// Regression: the translucent selection highlight was painted over the glyphs,
// tinting selected text blue. It must be drawn under the text it covers.
func TestSelectionHighlightPaintsUnderText(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 300, Height: 150},
	})
	input := element.TextInput("Hello")
	env.Window.Body().AppendChild(input)
	env.Flush()
	input.Focus()
	input.SetSelectionRange(0, 5)
	env.Flush()

	scene := env.LastScene()
	highlight, glyphs := -1, -1
	for i, cmd := range scene.Commands {
		switch cmd.Kind {
		case gfxtest.DrawRect:
			if scene.RectFor(cmd).Background.A == float32(110)/255 {
				highlight = i
			}
		case gfxtest.DrawGlyphs:
			glyphs = i
		}
	}
	if highlight < 0 || glyphs < 0 {
		t.Fatalf("highlight command %d, glyph command %d", highlight, glyphs)
	}
	if highlight > glyphs {
		t.Fatal("selection highlight was painted after the glyphs, tinting the text")
	}
}

// Regression: a focus style that changed border width resized the focused
// control, moving its text and every element laid out after it. Focus rings
// must be outlines, which are painted outside the box and take no layout space.
func TestFocusDoesNotShiftLayout(t *testing.T) {
	ring := style.S().Outline(style.Outline{Width: 2, Offset: 1, Color: style.Hex("#f1ae58")})
	button := element.Button("Save").Style(style.S().
		Padding(8, 14).
		Border(style.BorderRounded(1, style.Hex("#116f73"), 7)).
		FocusVisible(&ring))
	neighbor := element.Button("Next")
	input := element.TextInput("Hello")
	below := element.Box("below")

	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 400, Height: 200},
	})
	env.Window.Body().AppendChild(element.Box(element.Box(button, neighbor), input, below))
	env.Flush()

	type layout struct {
		button, neighbor, input, below geom.Rect
		firstGlyph, lastGlyph          geom.Point
	}
	measure := func() layout {
		rect := func(el dom.Element) geom.Rect { r, _ := el.GetBoundingClientRect(); return r }
		glyphs := env.LastScene().Glyphs
		return layout{
			rect(button), rect(neighbor), rect(input), rect(below),
			glyphs[0].Bounds.Origin, glyphs[len(glyphs)-1].Bounds.Origin,
		}
	}

	env.Click(390, 190)
	rest := measure()
	for name, focus := range map[string]func(){
		"button via keyboard": func() { env.Play("<Tab>") },
		"input via keyboard":  func() { env.Play("<Tab>", "<Tab>") },
		"input via pointer": func() {
			env.User().Click(input)

		},
	} {
		t.Run(name, func(t *testing.T) {
			env.Click(390, 190)
			focus()
			if got := measure(); got != rest {
				t.Errorf("focusing moved the layout:\n  unfocused %+v\n  focused   %+v", rest, got)
			}
		})
	}
}

func TestOutlineIsPaintedOutsideTheBoxAndAboveNeighbors(t *testing.T) {
	red := style.Hex("#ff0000")
	outlined := element.Box().Style(style.S().
		Width(style.Px(100)).Height(style.Px(40)).
		Margin(20).
		Background(style.Hex("#ffffff")).
		Border(style.BorderRounded(1, style.Hex("#000000"), 8)).
		Outline(style.Outline{Width: 2, Offset: 1, Color: red}))
	overlapping := element.Box().Style(style.S().
		Width(style.Px(100)).Height(style.Px(40)).
		Margin(-22, 20, 0, 20).
		Background(style.Hex("#00ff00")))
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 300, Height: 200},
	})
	env.Window.Body().AppendChild(element.Box(outlined, overlapping))
	env.Flush()

	scene := env.LastScene()
	ring, later := -1, -1
	for i, cmd := range scene.Commands {
		if cmd.Kind != gfxtest.DrawRect {
			continue
		}
		q := scene.RectFor(cmd)
		switch {
		case q.Background.A == 0 && q.BorderColor.R == 1 && q.BorderColor.A == 1:
			ring = i
			want := geom.Rect{Origin: geom.Point{X: 17, Y: 17}, Size: geom.Size{Width: 106, Height: 46}}
			if q.Bounds != want {
				t.Errorf("ring bounds %+v, want %+v (box grown by offset+width)", q.Bounds, want)
			}
			if q.CornerRadii.TopLeft != 11 {
				t.Errorf("ring radius %g, want the border radius grown by offset+width = 11", q.CornerRadii.TopLeft)
			}
		case q.Background.G == 1 && q.Background.R == 0:
			later = i
		}
	}
	if ring < 0 || later < 0 {
		t.Fatalf("ring command %d, neighbor command %d", ring, later)
	}
	if ring < later {
		t.Error("the outline was painted under a later sibling instead of above it")
	}
	if r, _ := outlined.GetBoundingClientRect(); r.Size != (geom.Size{Width: 100, Height: 40}) {
		t.Errorf("outline changed the box size to %+v", r.Size)
	}
}

func TestOutlineIsClippedByScrollContainers(t *testing.T) {
	inner := element.Box().Style(style.S().
		Width(style.Px(60)).Height(style.Px(30)).
		Outline(style.Outline{Width: 3, Color: style.Hex("#ff0000")}))
	frame := element.Box(inner).Style(style.S().
		Width(style.Px(60)).Height(style.Px(30)).
		Margin(20).
		OverflowX(style.OverflowHidden).OverflowY(style.OverflowHidden).
		Outline(style.Outline{Width: 3, Color: style.Hex("#0000ff")}))
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 200, Height: 120},
	})
	env.Window.Body().AppendChild(element.Box(frame))
	env.Flush()

	scene := env.LastScene()
	innerRing, frameRing := backend.ClipID(0), backend.ClipID(0)
	var sawInner, sawFrame bool
	for _, cmd := range scene.Commands {
		if cmd.Kind != gfxtest.DrawRect {
			continue
		}
		q := scene.RectFor(cmd)
		switch {
		case q.Background.A != 0:
		case q.BorderColor.R == 1:
			innerRing, sawInner = cmd.Clip, true
		case q.BorderColor.B == 1:
			frameRing, sawFrame = cmd.Clip, true
		}
	}
	if !sawInner || !sawFrame {
		t.Fatalf("rings painted: inner %v, frame %v", sawInner, sawFrame)
	}
	if innerRing == backend.NoClip {
		t.Error("a child's ring is not clipped: the frame must clip it")
	}
	if frameRing != backend.NoClip {
		t.Errorf("the frame's own ring is clipped by %v: its clip must not hide its own outline", frameRing)
	}
}
