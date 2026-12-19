package gfx_test

import (
	"context"
	"errors"
	"image"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/clipboard"

	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/promise"
	"github.com/masterkeysrd/kite/form"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/gfxtest"

	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/gfx/ui"
	"github.com/masterkeysrd/kite/gfx/ui/uitest"
	"github.com/masterkeysrd/kite/internal/gfx/paint"
	"github.com/masterkeysrd/kite/internal/gfx/text"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/internal/render"
	"github.com/masterkeysrd/kite/kites"
	"github.com/masterkeysrd/kite/kitex"
	"golang.org/x/image/font/gofont/gomono"
)

type textClipboard struct{ text string }

var _ gfx.Clipboard = (*textClipboard)(nil)

func (c *textClipboard) ReadText(ctx context.Context) *promise.Promise[string] {
	return promise.Resolved(c.text)
}

func (c *textClipboard) WriteText(ctx context.Context, s string) *promise.Void {
	c.text = s
	return promise.Resolved(promise.None{})
}

func (c *textClipboard) ListFormats(ctx context.Context) *promise.Promise[[]string] {
	return promise.Resolved([]string{"text/plain"})
}

func (c *textClipboard) Read(context.Context, string) *promise.Promise[[]byte] {
	return promise.Resolved([]byte(c.text))
}

func (c *textClipboard) Write(_ context.Context, item clipboard.Item) *promise.Promise[[]string] {
	text, ok := item["text/plain"]
	if !ok {
		return promise.RejectedPromise[[]string](errors.ErrUnsupported)
	}
	c.text = string(text)

	return promise.Resolved([]string{"text/plain"})
}

func TestClipboardRoundTrip(t *testing.T) {
	clip := new(textClipboard)
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{
			Width:     200,
			Height:    60,
			Clipboard: clip,
		},
	})
	field := element.TextInput("blue sky")
	env.Window.Body().AppendChild(field)
	env.Flush()
	field.Focus()
	field.SetSelectionRange(0, 4)
	env.Play("<Cmd+c>")
	if clip.text != "blue" {
		t.Fatalf("copy = %q, want blue", clip.text)
	}
	domtest.Expect(t, field).ToHaveValue("blue sky")
	field.SetSelectionRange(5, 8)
	env.Play("<Cmd+x>")
	if clip.text != "sky" {
		t.Fatalf("cut = %q, want sky", clip.text)
	}
	domtest.Expect(t, field).ToHaveValue("blue ")
	env.Play("<Cmd+v>")
	domtest.Expect(t, field).ToHaveValue("blue sky")
}

func recordGlyphScene(
	t *testing.T,
	p *paint.Painter,
	tree *render.RenderView,
	scale float32,
) gfxtest.SceneSnapshot {
	t.Helper()
	var rec gfxtest.Recorder
	surface := rec.BeginFrame()
	size := geom.Size{Width: 100, Height: 60}
	rec.SetViewport(size, scale)
	p.Scene.SetViewport(size, scale)
	p.Scene.Begin(surface)
	p.Paint(tree, nil)
	p.Scene.End()
	if err := rec.EndFrame(); err != nil {
		t.Fatal(err)
	}
	list, ok := rec.LastList()
	if !ok {
		t.Fatal("missing glyph frame")
	}
	for id, data := range list.Defines() {
		got, found := rec.Definitions()[id]
		if !found || got.Format != data.Format || got.Width != data.Width ||
			got.Height != data.Height || len(got.Pixels) != len(data.Pixels) {
			t.Fatalf("missing or incomplete glyph definition %v", id)
		}
	}
	return rec.LastScene()
}

func TestPaintUsesSuppliedGlyphs(t *testing.T) {
	fonts := gfx.NewFontRegistry()
	c := style.DefaultStyle()
	id, face := fonts.ResolveFace(c.FontFamily, c.FontWeight, false)
	gid, ok := face.NominalGlyph('W')
	if !ok {
		t.Fatal("test font has no W")
	}
	line := &text.ShapedLine{AscentPx: 20, Glyphs: []text.PositionedGlyph{
		{FontID: id, GlyphID: uint16(gid)},
		{FontID: id, GlyphID: uint16(gid), X: 36},
	}}
	tree := render.NewRenderView()
	tree.SetComputed(&c)
	tree.SetCachedLayout(layout.ConstraintSpace{}, &layout.Fragment{
		ParentNode: tree, Text: []layout.ShapedCluster{{Bytes: []byte("i")}}, TextShape: line,
	})
	glyphs := recordGlyphScene(t, paint.New(fonts), tree, 1).Glyphs
	if len(glyphs) != 2 {
		t.Fatalf("paint emitted %d glyphs; want the two supplied glyphs", len(glyphs))
	}
	dx := glyphs[1].Bounds.Origin.X - glyphs[0].Bounds.Origin.X
	if dx != 36 || glyphs[0].Texture != glyphs[1].Texture {
		t.Fatalf("supplied glyph positions or atlas reuse lost: %+v", glyphs)
	}
}

func TestTextLeafClipKeepsPartialInk(t *testing.T) {
	fonts := gfx.NewFontRegistry()
	p := paint.New(fonts)
	c := style.DefaultStyle()
	c.OverflowX, c.OverflowY = style.OverflowClip, style.OverflowClip
	id, face := fonts.ResolveFace(c.FontFamily, c.FontWeight, false)
	gid, ok := face.NominalGlyph('W')
	if !ok {
		t.Fatal("test font has no W")
	}
	tree := render.NewRenderView()
	tree.SetComputed(&c)
	leaf := &layout.Fragment{
		ParentNode: tree,
		Text:       []layout.ShapedCluster{{Bytes: []byte("W")}},
		TextShape: &text.ShapedLine{
			AscentPx: 16,
			Glyphs:   []text.PositionedGlyph{{FontID: id, GlyphID: uint16(gid), X: -12.25}},
		},
	}
	for _, scale := range []float32{1, 1.5, 2} {
		for _, tc := range []struct {
			x    layout.Unit
			want int
		}{{40 * 64, 0}, {31*64 + 32, 1}, {40 * 64, 0}} {
			inner := &layout.Fragment{
				Node:     tree,
				Size:     layout.Sz(100*64, 60*64),
				Children: []layout.FragmentLink{{Fragment: leaf, Offset: layout.Pt(tc.x, 0)}},
			}
			outer := &layout.Fragment{
				Node:     tree,
				Size:     layout.Sz(20*64, 60*64),
				Children: []layout.FragmentLink{{Fragment: inner}},
			}
			tree.SetCachedLayout(layout.ConstraintSpace{}, outer)
			for range 2 {
				scene := recordGlyphScene(t, p, tree, scale)
				if got := len(scene.Glyphs); got != tc.want {
					t.Fatalf("scale %g, origin %g: got %d glyphs, want %d",
						scale, float32(tc.x)/64, got, tc.want)
				}
			}
		}
	}
}

func TestTextLeafClipFollowsScroll(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: 120, Height: 100},
	})
	first := element.Box("W").Style(style.S().Height(style.Px(60)).Color(style.RGB(255, 0, 0)))
	last := element.Box("W").Style(style.S().Height(style.Px(60)).Color(style.RGB(0, 0, 255)))
	scroll := element.Box(first, last).Style(style.S().Height(style.Px(40)).OverflowY(style.OverflowScroll))
	env.Window.Body().AppendChild(scroll)
	env.Flush()
	for _, scale := range []float32{1, 1.5, 2} {
		env.Resize(120, 100, scale)
		for _, y := range []float32{0, 60, 0} {
			scroll.ScrollTo(0, y)
			for range 2 {
				env.Flush()
				glyphs := env.LastScene().Glyphs
				if len(glyphs) != 1 || (glyphs[0].Color.R == 1) != (y == 0) {
					t.Fatalf("scale %g scroll %g: unexpected glyphs %+v", scale, y, glyphs)
				}
			}
		}
	}
}

func TestTextPaintAfterContentAndStyleChange(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: 160, Height: 100},
	})
	label := func(value string, size float32, ink style.Color) kitex.Node {
		s := style.S().WhiteSpace(style.WhiteSpacePre).FontSize(size).Color(ink)
		return ui.Box(ui.BoxProps{Style: s}, kitex.Text(value))
	}
	mounted := uitest.Mount(t, env, label("W", 12, style.RGB(0, 0, 0)))
	first := env.LastScene().Glyphs
	if len(first) != 1 {
		t.Fatalf("initial glyph count = %d; want 1", len(first))
	}
	mounted.Rerender(label("W\nW", 24, style.RGB(255, 0, 0)))
	second := env.LastScene().Glyphs
	if len(second) != 2 {
		t.Fatalf("updated glyph count = %d; want 2", len(second))
	}
	if second[0].Bounds.Size.Height <= first[0].Bounds.Size.Height || second[0].Color.R != 1 || second[0].Color.G != 0 {
		t.Fatalf("font size or color did not update: before %+v, after %+v", first[0], second[0])
	}
	if second[1].Bounds.Origin.Y <= second[0].Bounds.Origin.Y || second[1].Bounds.Origin.X != second[0].Bounds.Origin.X {
		t.Fatalf("glyphs not on separate lines: %+v", second)
	}
}

func TestColumnFlexWrappedTitleMovesNextRow(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: 160, Height: 240},
	})
	title := element.NewTextNode(env.Window.Document(), "short")
	first := element.Box(title)
	next := element.Box("next")
	column := style.S().Display(style.DisplayFlex).FlexDirection(style.FlexColumn)
	env.Window.Body().AppendChild(element.Box(element.Box(first, next).Style(column.Width(style.Px(80)))).Style(column))
	env.Flush()
	bounds := func(row *element.BoxElement) gfx.Rect {
		t.Helper()
		r, ok := row.GetBoundingClientRect()
		if !ok || r.Size.Height <= 0 {
			t.Fatalf("missing row bounds: %+v", r)
		}
		return r
	}
	initialFirst, initialNext := bounds(first), bounds(next)
	for range 2 {
		title.SetData("a longer title that must wrap over several lines")
		env.Flush()
		wrapped, moved := bounds(first), bounds(next)
		if growth := wrapped.Size.Height - initialFirst.Size.Height; growth <= 0 || moved.Origin.Y-initialNext.Origin.Y != growth || moved.Size != initialNext.Size {
			t.Fatalf("wrapped: first %+v → %+v, next %+v → %+v", initialFirst, wrapped, initialNext, moved)
		}
		title.SetData("short")
		env.Flush()
		if a, b := bounds(first), bounds(next); a != initialFirst || b != initialNext {
			t.Fatalf("restored: first %+v, next %+v; want %+v, %+v", a, b, initialFirst, initialNext)
		}
	}
}

func TestTextInputPlaceholderInk(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: 200, Height: 60},
	})
	field := element.TextInput("").Placeholder("X").Style(style.S().Color(style.RGB(255, 0, 0)))
	env.Window.Body().AppendChild(field)
	env.Flush()
	for _, v := range []string{"", "X", ""} {
		field.SetValue(v)
		env.Flush()
		glyphs := env.LastScene().Glyphs
		if len(glyphs) != 1 {
			t.Fatalf("value %q: got %d glyphs, want 1", v, len(glyphs))
		}
		ink := glyphs[0].Color
		red := ink.R == 1 && ink.G == 0 && ink.B == 0
		if red != (v != "") {
			t.Errorf("value %q: glyph ink = %+v; only entered text should inherit red", v, ink)
		}
	}
}

func TestLiveFontRegistration(t *testing.T) {
	fonts := gfx.NewFontRegistry()
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{
			Width:  240,
			Height: 150,
			App:    gfx.AppConfig{Fonts: fonts},
		},
	})
	label := func() *element.BoxElement {
		return element.Box(element.Text("ii").Style(style.S().FontFamily("live")))
	}
	env.Window.Body().AppendChild(element.Box(label(), element.Overlay(label())))
	env.Flush()
	before := env.LastScene().Glyphs
	if len(before) != 4 {
		t.Fatalf("initial scene has %d glyphs, want 4", len(before))
	}
	if _, err := fonts.RegisterTTF("live", style.FontWeightNormal, false, gomono.TTF); err != nil {
		t.Fatal(err)
	}
	env.Flush()
	after := env.LastScene().Glyphs
	if len(after) != 4 {
		t.Fatalf("updated scene has %d glyphs, want 4", len(after))
	}
	for _, i := range []int{0, 2} {
		oldAdvance := before[i+1].Bounds.Origin.X - before[i].Bounds.Origin.X
		newAdvance := after[i+1].Bounds.Origin.X - after[i].Bounds.Origin.X
		if before[i].Texture == after[i].Texture || newAdvance <= oldAdvance {
			t.Errorf("run %d: texture %v -> %v, advance %g -> %g; want new, wider glyph",
				i/2, before[i].Texture, after[i].Texture, oldAdvance, newAdvance)
		}
	}
}

func TestFrameWake(t *testing.T) {
	e := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: 100, Height: 100},
	}).Window
	e.Flush()
	wakes, frames := 0, 0
	e.SetWaker(func() {
		wakes++
	})
	e.RequestAnimationFrame(func(time.Time) {
		frames++
		e.RequestAnimationFrame(func(time.Time) {
			frames++
		})
	})
	e.RequestFrame()
	if wakes != 1 {
		t.Fatalf("before first frame: wakes = %d, want 1", wakes)
	}

	if !e.StepFrame() {
		t.Fatal("first frame did not run")
	}
	if frames != 1 || wakes != 2 {
		t.Fatalf("after first frame: frames = %d, wakes = %d; want 1, 2", frames, wakes)
	}
	if !e.StepFrame() || frames != 2 {
		t.Fatalf("expected second frame, got %d callbacks", frames)
	}
	if e.StepFrame() {
		t.Fatal("engine should be idle after the second frame")
	}
}

func TestGfxReactiveApp(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: 420, Height: 320},
	})
	counter := kites.Create(0)
	icon := image.NewRGBA(image.Rect(0, 0, 4, 4))
	var field form.API[string]
	app := kitex.FC("Editor", func(kitex.NoProps) kitex.Node {
		field = form.Use(form.Options[string]{})
		increment := func() {
			counter.Set(func(n int) int {
				return n + 1
			})
		}
		return ui.Box(ui.BoxProps{},
			ui.Text(ui.TextProps{ID: "count"},
				kitex.Textf("Count: %d", counter.Use()),
			),
			ui.Button(ui.ButtonProps{
				ID:      "increment",
				OnPress: increment,
			}, kitex.Text("Increment")),
			ui.TextInput(ui.TextInputProps{
				ID:       "field",
				Value:    field.State().Values,
				OnChange: field.SetValue,
			}),
			ui.Box(ui.BoxProps{
				ID:    "scroll",
				Style: style.S().Height(style.Px(30)).OverflowY(style.OverflowAuto).OverflowX(style.OverflowHidden),
			}, ui.Box(ui.BoxProps{Style: style.S().Height(style.Px(100))})),
			ui.Image(ui.ImageProps{Source: icon}),
		)
	})
	uitest.Mount(t, env, app())
	for _, id := range []string{"increment", "field"} {
		el := env.GetNodeByID(id)
		domtest.Expect(t, el).ToHaveID(id)
		env.User().Click(el)
	}
	domtest.Expect(t, env.GetNodeByID("count")).ToHaveExactTextContent("Count: 1")
	env.Play("hello", "<Shift+Left>")
	domtest.Expect(t, env.GetNodeByID("field")).ToHaveValue("hello").ToBeFocused()
	if field.State().Values != "hello" {
		t.Fatalf("form state = %q", field.State().Values)
	}
	scroll := env.GetNodeByID("scroll")
	r, _ := scroll.GetBoundingClientRect()
	env.Wheel(r.Origin.X+2, r.Origin.Y+2, 0, 10)
	if _, y := scroll.Scroll(); y != 10 {
		t.Errorf("scroll offset = %g, want 10", y)
	}
	frame := env.LastScene()
	if len(frame.Glyphs) == 0 {
		t.Error("frame has no glyphs")
	}
	if got := len(frame.Images); got != 1 {
		t.Errorf("frame has %d images, want 1", got)
	}
	if len(frame.Clips) == 0 {
		t.Error("frame has no clips")
	}
	if env.AtlasUploadCount() == 0 {
		t.Error("no atlas uploads recorded")
	}
	var selection, caret bool
	// The caret is hidden while a range is selected.
	for _, quad := range frame.Rects {
		if quad.Background.A == float32(110)/255 && quad.Bounds.Size.Width > 0 {
			selection = true
		}
		if quad.Bounds.Size.Width == 1 && quad.Bounds.Size.Height > 0 {
			caret = true
		}
	}
	if !selection || caret {
		t.Fatalf("selection highlight = %v, visible caret = %v; want highlight without caret", selection, caret)
	}
	snap := env.Window.InspectorTarget().InspectionSnapshot()
	if snap.DOM == nil || snap.Fragments == nil {
		t.Error("missing inspector trees")
	}
	if !strings.Contains(env.DumpSVG(), "clipPath") {
		t.Error("SVG missing clip path")
	}
}

func TestGfxScaleAndInteraction(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: 300, Height: 150},
	})
	hover := style.RGB(20, 60, 80)
	hoverStyle := style.S().Background(hover)
	focusStyle := style.S().Color(style.RGB(10, 20, 30))
	btn := element.Button("Scale").Style(style.S().Hover(&hoverStyle).Focus(&focusStyle))
	container := style.S().Display(style.DisplayFlex).Padding(0, 7.5)
	env.Window.Body().AppendChild(element.Box(btn).Style(container))
	env.Flush()
	r, _ := btn.GetBoundingClientRect()
	if r.Origin.X != 7.5 {
		t.Errorf("button x = %g, want 7.5", r.Origin.X)
	}
	env.MoveTo(10, 2)
	if c, _ := env.GetComputedStyle(btn); c.Background != hover {
		t.Errorf("hover background = %v", c.Background)
	}
	btn.Focus()
	env.Flush()
	if c, _ := env.GetComputedStyle(btn); c.Color != style.RGB(10, 20, 30) {
		t.Errorf("focus text color = %v", c.Color)
	}
	base := env.LastScene()
	uploads := env.AtlasUploadCount()
	env.Flush()
	if env.AtlasUploadCount() != uploads {
		t.Error("unchanged text uploaded twice")
	}
	env.Resize(300, 150, 2)
	retina := env.LastScene()
	if len(base.Glyphs) == 0 || len(base.Glyphs) != len(retina.Glyphs) {
		t.Fatalf("glyph counts before and after resize: %d, %d", len(base.Glyphs), len(retina.Glyphs))
	}
	if retina.ScaleFactor != 2 {
		t.Errorf("scale factor = %g, want 2", retina.ScaleFactor)
	}
	if env.AtlasUploadCount() <= uploads {
		t.Error("device scale did not refresh the glyph atlas")
	}
	for i, g := range retina.Glyphs {
		lo := base.Glyphs[i]
		low, hasLow := env.Definitions()[lo.Texture]
		hi, hasHigh := env.Definitions()[g.Texture]
		if !hasLow || !hasHigh {
			t.Fatalf("glyph %d has no definition", i)
		}
		if hi.Format.BytesPerPixel() != 1 {
			t.Errorf("glyph %d is not R8", i)
		}
		if hi.Width <= low.Width || hi.Height <= low.Height {
			t.Errorf("glyph %d did not gain raster resolution", i)
		}
		scale := retina.ScaleFactor
		physicalX := g.Bounds.Origin.X * scale
		physicalY := g.Bounds.Origin.Y * scale
		if physicalX != float32(int(physicalX)) || physicalY != float32(int(physicalY)) ||
			g.Bounds.Size.Width*scale != float32(hi.Width) ||
			g.Bounds.Size.Height*scale != float32(hi.Height) {
			t.Errorf("glyph %d not aligned to device texels: %+v", i, g)
		}
		var gutter float32 = 2
		if os.Getenv("KITE_GFX_RASTERIZER") != "go" && runtime.GOOS == "darwin" {
			gutter = 4
		}
		baseGutter := gutter / base.ScaleFactor
		retinaGutter := gutter / scale
		widthDelta := abs((g.Bounds.Size.Width - retinaGutter) - (lo.Bounds.Size.Width - baseGutter))
		heightDelta := abs((g.Bounds.Size.Height - retinaGutter) - (lo.Bounds.Size.Height - baseGutter))
		if widthDelta > 1 || heightDelta > 1 {
			t.Errorf("glyph %d logical bounds changed from %v to %v", i, lo.Bounds, g.Bounds)
		}
	}
}

func abs(n float32) float32 {
	return max(n, -n)
}

func TestDecorationsOutsideDescendantClip(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: 160, Height: 90},
	})
	ink := style.RGB(40, 80, 120)
	box := style.S().
		Width(style.Px(60)).
		Padding(4).
		Opacity(0.5).
		Background(ink).
		Border(style.BorderRounded(1, ink, 8)).
		BoxShadow(style.BoxShadow{Color: ink, Blur: 6}).
		OverflowY(style.OverflowClip)
	text := element.Text("Ink").Style(style.S().Opacity(0.5))
	env.Window.Body().AppendChild(element.Box(text).Style(box))
	env.Flush()

	frame := env.LastScene()
	want := []gfxtest.CommandKind{
		gfxtest.DrawRect,
		gfxtest.DrawShadow,
		gfxtest.DrawRect,
		gfxtest.DrawGlyphs,
	}
	if len(frame.Commands) != len(want) {
		t.Fatalf("commands = %v, want %v", frame.Commands, want)
	}
	for i, kind := range want {
		if frame.Commands[i].Kind != kind {
			t.Errorf("command %d = %v, want %v", i, frame.Commands[i].Kind, kind)
		}
	}
	for _, c := range frame.Commands[1:3] {
		if c.Clip != backend.NoClip {
			t.Errorf("a decoration of the clipping box is clipped by %v", c.Clip)
		}
	}
	run := frame.Commands[3]
	clip := frame.Clips[run.Clip].Bounds
	if clip.Size.Width != 160 || clip.Origin.Y != 1 || clip.Size.Height != 24 {
		t.Errorf("asymmetric padding clip = %v", clip)
	}
	if len(frame.Glyphs) == 0 {
		t.Fatal("missing text run")
	}
	if alpha := frame.Glyphs[0].Color.A; alpha != 1 {
		t.Errorf("text alpha = %g: opacity must not be multiplied per item", alpha)
	}
	boxLayer := frame.Commands[1].Layer
	chain := frame.LayerChain(run.Layer)
	if boxLayer == backend.NoLayer || frame.Commands[2].Layer != boxLayer {
		t.Fatalf("decoration layers = %v, %v, want one shared layer", boxLayer, frame.Commands[2].Layer)
	}
	if len(chain) != 2 || (chain[0] != boxLayer && chain[1] != boxLayer) {
		t.Fatalf("text layer chain = %v, want the text's own layer nested in the box layer",
			chain)
	}
	for _, id := range chain {
		if got := frame.Layers[id].Options.Transparency; got != 0.5 {
			t.Errorf("layer %v transparency = %g, want 0.5", id, got)
		}
	}
}
