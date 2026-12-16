package main

import (
	"runtime"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/examples/gfx/demoutil"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/offscreen"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/gfx/ui"
	"github.com/masterkeysrd/kite/gfx/ui/uitest"
)

func TestTypographyShowcaseMountsAndLaysOut(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{
			Width:       920,
			Height:      700,
			ScaleFactor: 2,
		},
	})
	uitest.Mount(t, env, App())

	for _, id := range []string{
		"typography-page",
		"section-sandbox",
		"section-scripts",
		"section-emoji",
		"section-weights",
		"mixed-paragraph",
		"ime-input",
		"ime-textarea",
	} {
		el := env.GetNodeByID(id)
		if el == nil {
			t.Fatalf("missing element %q", id)
		}
		rect, ok := el.GetBoundingClientRect()
		if !ok || rect.Size.Width <= 0 || rect.Size.Height <= 0 {
			t.Fatalf("element %q has empty bounds: %+v (ok=%t)", id, rect, ok)
		}
	}

	domtest.Expect(t, env.GetNodeByID("ime-input")).ToBeFocused()
	domtest.Expect(t, env.GetNodeByID("ime-input")).ToHaveValue(initialInputText)
	domtest.Expect(t, env.GetNodeByID("ime-textarea")).ToHaveValue(initialAreaText)

	scene := env.LastScene()
	if len(scene.Glyphs) == 0 {
		t.Fatal("expected shaped glyphs in rendered showcase frame")
	}
	if env.AtlasUploadCount() == 0 {
		t.Fatal("expected glyph texture definitions")
	}
}

func TestTextColorsFollowColorScheme(t *testing.T) {
	lightOnly := map[style.Color]string{
		demoutil.Ink:    "Ink",
		demoutil.Muted:  "Muted",
		demoutil.Accent: "Accent",
	}
	for _, tc := range []struct {
		name      string
		scheme    gfx.ColorScheme
		wantLight bool
	}{
		{"light", gfx.ColorSchemeLight, true},
		{"dark", gfx.ColorSchemeDark, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := gfxtest.New(t, gfxtest.Config{
				Offscreen: offscreen.Config{
					Width:       920,
					Height:      700,
					ColorScheme: tc.scheme,
				},
			})
			uitest.Mount(t, env, App())
			env.Flush()
			texts, light := 0, 0
			var walk func(n dom.Node)
			walk = func(n dom.Node) {
				for child := range n.ChildNodes() {
					if child.Kind() == dom.KindText {
						el, ok := n.(dom.Element)
						if !ok {
							continue
						}
						c, ok := style.ComputedFor(el)
						if !ok {
							continue
						}
						texts++
						if name, ok := lightOnly[c.Color]; ok {
							light++
							if !tc.wantLight {
								t.Errorf("<%s id=%q> text uses light-mode %s in dark mode",
									el.TagName(), el.ID(), name)
							}
						}
						continue
					}
					walk(child)
				}
			}
			walk(env.Window.Document())
			if texts == 0 {
				t.Fatal("no text elements found")
			}
			if tc.wantLight && light == 0 {
				t.Error("light mode found no light-mode text colors; the check can't detect any")
			}
		})
	}
}

func TestTypographySandboxInteraction(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 920, Height: 700},
	})
	uitest.Mount(t, env, App())

	// Input is focused on mount; typing appends text and updates the live stats.
	env.Play(" ✓")
	wantInput := initialInputText + " ✓"
	domtest.Expect(t, env.GetNodeByID("ime-input")).ToHaveValue(wantInput)
	statsEl := env.GetNodeByID("ime-input-stats")
	if statsEl == nil || !strings.Contains(statsEl.TextContent(), "Input:") {
		t.Fatalf("unexpected input stats element: %v", statsEl)
	}

	// Clicking reset restores the initial sample text.
	resetBtn := env.GetNodeByID("sandbox-reset")
	r, ok := resetBtn.GetBoundingClientRect()
	if !ok {
		t.Fatal("missing bounds for sandbox-reset")
	}
	env.Click(r.Origin.X+r.Size.Width/2, r.Origin.Y+r.Size.Height/2)
	domtest.Expect(t, env.GetNodeByID("ime-input")).ToHaveValue(initialInputText)

	// Clicking the textarea focuses it and accepts typed input.
	areaEl := env.GetNodeByID("ime-textarea")
	ar, ok := areaEl.GetBoundingClientRect()
	if !ok {
		t.Fatal("missing bounds for ime-textarea")
	}
	env.Click(ar.Origin.X+16, ar.Origin.Y+16)
	domtest.Expect(t, areaEl).ToBeFocused()
	env.Play("!")
	domtest.Expect(t, areaEl).
		ToHaveValueContaining("!", "expected textarea to contain typed character")
}

func TestColorEmojiPainterUploadsRGBA8WithWhiteTint(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("verifies macOS Apple Color Emoji RGBA8 painter definition end-to-end")
	}
	recorder := new(gfxtest.Recorder)
	engine := offscreen.New(offscreen.Config{
		Width:       920,
		Height:      700,
		ScaleFactor: 2,
		Fonts:       gfx.NewSystemFontRegistry(),
		Frames:      recorder,
	})
	defer engine.Close()
	ui.CreateRoot(engine.Document().Body()).Render(App())
	engine.Flush()
	if err := engine.Err(); err != nil {
		t.Fatal(err)
	}

	scene := recorder.LastScene()
	colorGlyphs := 0
	for _, g := range scene.Glyphs {
		if !g.IsColor {
			continue
		}
		colorGlyphs++
		if recorder.Definitions()[g.Texture].Format.BytesPerPixel() != 4 {
			t.Fatalf(
				"color glyph defined with %d bpp, want 4 (FormatRGBA8)",
				recorder.Definitions()[g.Texture].Format.BytesPerPixel(),
			)
		}
		if g.Color.R != 1 || g.Color.G != 1 || g.Color.B != 1 || g.Color.A <= 0 {
			t.Fatalf("color glyph has tint %+v, want white (1,1,1,alpha)", g.Color)
		}
	}
	if colorGlyphs == 0 {
		t.Fatal("expected at least one RGBA8 color emoji glyph in showcase scene")
	}

	rgbaDefinitions := 0
	for _, u := range recorder.Definitions() {
		if u.Format.BytesPerPixel() == 4 && len(u.Pixels) == int(u.Width)*int(u.Height)*4 {
			rgbaDefinitions++
		}
	}
	if rgbaDefinitions == 0 {
		t.Fatal("expected FormatRGBA8 texture definitions for color emoji glyphs")
	}
}

func TestTypographyShowcaseSelectsLaunchAccurately(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 920, Height: 700},
	})
	uitest.Mount(t, env, App())
	env.Flush()

	scroller := env.GetNodeByID("content-scroll")
	emojiSection := env.GetNodeByID("section-emoji")
	if scroller == nil || emojiSection == nil {
		t.Fatal("missing content-scroll or section-emoji")
	}
	secRect, ok := emojiSection.GetBoundingClientRect()
	if !ok {
		t.Fatal("missing section-emoji bounds")
	}
	// Scroll the Color Emoji section into view past the TextInput/TextArea/wrapped paragraph.
	scroller.ScrollTo(0, secRect.Origin.Y-80)
	env.Flush()

	// Locate the 32px Launch text element (the tallest "Launch ..." row inside section-emoji).
	var target dom.Element
	var maxH float32
	var walk func(n dom.Node)
	walk = func(n dom.Node) {
		if el, ok := n.(dom.Element); ok && strings.HasPrefix(el.TextContent(), "Launch ") {
			if r, ok := el.GetBoundingClientRect(); ok && r.Size.Height > maxH {
				maxH = r.Size.Height
				target = el
			}
		}
		for c := range n.ChildNodes() {
			walk(c)
		}
	}
	walk(emojiSection)
	if target == nil {
		t.Fatal("could not find 32px Launch text element")
	}
	r, ok := target.GetBoundingClientRect()
	if !ok {
		t.Fatal("missing Launch bounding rect")
	}

	// Drag from the upper-left of 'L' across "Launch" (above the
	// vertically-centered [32px] badge's top!).
	y := r.Origin.Y + 4
	env.DragAndDrop(r.Origin.X+1, y, r.Origin.X+90, y)
	got := env.Window.Document().Selection().String()
	if !strings.HasPrefix(got, "L") ||
		!strings.Contains(got, "Laun") ||
		strings.Contains(got, "32px") {
		t.Fatalf("selected %q when dragging across 'Launch' at y=%g (rect=%+v), "+
			"want prefix 'L' / 'Laun' without '32px'", got, y, r)
	}
}
