package main

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/offscreen"
	"github.com/masterkeysrd/kite/gfx/ui/uitest"
)

func bounds(t *testing.T, env *gfxtest.Environment, id string) geom.Rect {
	t.Helper()
	el := env.GetNodeByID(id)
	if el == nil {
		t.Fatalf("missing element %q", id)
	}
	r, ok := el.GetBoundingClientRect()
	if !ok {
		t.Fatalf("missing bounds for %q", id)
	}
	return r
}

func click(t *testing.T, env *gfxtest.Environment, id string) {
	t.Helper()
	r := bounds(t, env, id)
	env.Click(r.Origin.X+r.Size.Width/2, r.Origin.Y+r.Size.Height/2)
}

func mount(t *testing.T) *gfxtest.Environment {
	t.Helper()
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 640, Height: 520},
	})
	uitest.Mount(t, env, App())
	return env
}

func caption(t *testing.T, env *gfxtest.Environment, want string) {
	t.Helper()
	domtest.Expect(t, env.GetNodeByID("viewer-caption")).ToHaveTextContent(want)
}

func TestGridListsEveryPhotoAndFilters(t *testing.T) {
	env := mount(t)
	for _, p := range photos {
		if env.GetNodeByID("thumb-"+lower(p.Name)) == nil {
			t.Errorf("thumbnail for %s missing", p.Name)
		}
	}
	domtest.Expect(t, env.GetNodeByID("count")).ToHaveTextContent("9 of 9 photos")

	click(t, env, "filter")
	env.Play("DU")
	domtest.Expect(t, env.GetNodeByID("count")).ToHaveTextContent("2 of 9 photos")
	if env.GetNodeByID("thumb-dunes") == nil ||
		env.GetNodeByID("thumb-dusk") == nil ||
		env.GetNodeByID("thumb-aurora") != nil {
		t.Fatal("the filter should keep only Dunes and Dusk, ignoring case")
	}

	env.Play("zzz")
	domtest.Expect(t, env.GetNodeByID("empty")).ToHaveTextContent("No photos match “DUzzz”.")
	domtest.Expect(t, env.GetNodeByID("count")).ToHaveTextContent("0 of 9 photos")
}

func TestViewerFillsTheWindowAndShowsThePhoto(t *testing.T) {
	env := mount(t)
	if env.GetNodeByID("viewer") != nil {
		t.Fatal("viewer open at startup")
	}
	click(t, env, "thumb-aurora")
	wantViewer := geom.Rect{Size: geom.Size{Width: 640, Height: 520}}
	if got := bounds(t, env, "viewer"); got != wantViewer {
		t.Fatalf("viewer bounds %+v should cover the whole window", got)
	}
	caption(t, env, "Aurora  ·  1 of 9  ·  100%")
	domtest.Expect(t, env.GetNodeByID("viewer-close")).ToBeFocused()
	if img := bounds(t, env, "viewer-image"); img.Size.Width != fitWidth ||
		img.Size.Height != fitHeight {
		t.Fatalf("image size %+v, want %dx%d", img.Size, fitWidth, fitHeight)
	}
}

func TestViewerNavigationWrapsAndRespectsTheFilter(t *testing.T) {
	env := mount(t)
	click(t, env, "thumb-aurora")
	env.Play("<Right>")
	caption(t, env, "Dunes  ·  2 of 9  ·  100%")
	env.Play("<Left>", "<Left>")
	caption(t, env, "Prism  ·  9 of 9  ·  100%")
	click(t, env, "viewer-next")
	caption(t, env, "Aurora  ·  1 of 9  ·  100%")
	click(t, env, "viewer-prev")
	caption(t, env, "Prism  ·  9 of 9  ·  100%")
	env.Play("<Esc>")

	click(t, env, "filter")
	env.Play("du")
	click(t, env, "thumb-dunes")
	env.Play("<Right>")
	caption(t, env, "Dusk  ·  2 of 2  ·  100%")
	env.Play("<Right>")
	caption(t, env, "Dunes  ·  1 of 2  ·  100%")
}

func TestViewerZoomScalesTheImageAndStopsAtTheLimits(t *testing.T) {
	env := mount(t)
	click(t, env, "thumb-ember")
	for i, want := range []float32{1.5, 2, 3} {
		env.Play("+")
		if got := bounds(t, env, "viewer-image").Size.Width; got != fitWidth*want {
			t.Fatalf("zoom step %d: image width %g, want %g", i+1, got, fitWidth*want)
		}
	}
	caption(t, env, "Ember  ·  4 of 9  ·  300%")
	env.Play("+")
	caption(t, env, "Ember  ·  4 of 9  ·  300%")
	domtest.Expect(t, env.GetNodeByID("viewer-zoom-in")).ToBeDisabled(true)

	env.Play("-")
	caption(t, env, "Ember  ·  4 of 9  ·  200%")
	domtest.Expect(t, env.GetNodeByID("viewer-zoom-in")).ToBeDisabled(false)
	click(t, env, "viewer-zoom-out")
	click(t, env, "viewer-zoom-out")
	domtest.Expect(t, env.GetNodeByID("viewer-zoom-out")).ToBeDisabled(true)

	env.Play("+", "<Right>")
	caption(t, env, "Moss  ·  5 of 9  ·  100%")
}

func TestViewerClosesAndReturnsFocus(t *testing.T) {
	for name, closeIt := range map[string]func(t *testing.T, env *gfxtest.Environment){
		"escape": func(t *testing.T, env *gfxtest.Environment) { env.Play("<Esc>") },
		"button": func(t *testing.T, env *gfxtest.Environment) { click(t, env, "viewer-close") },
		"backdrop": func(t *testing.T, env *gfxtest.Environment) {
			env.Click(6, 6)
		},
	} {
		t.Run(name, func(t *testing.T) {
			env := mount(t)
			click(t, env, "thumb-tidepool")
			if env.GetNodeByID("viewer") == nil {
				t.Fatal("viewer did not open")
			}
			closeIt(t, env)
			if env.GetNodeByID("viewer") != nil {
				t.Fatal("viewer stayed open")
			}
			domtest.Expect(t, env.GetNodeByID("thumb-tidepool")).ToBeFocused()
		})
	}
}

func TestPhotosAreDistinctAndDrawn(t *testing.T) {
	seen := map[[3]uint8]string{}
	for _, p := range photos {
		b := p.Image.Bounds()
		if b.Dx() != photoWidth || b.Dy() != photoHeight {
			t.Fatalf("%s is %v, want %dx%d", p.Name, b, photoWidth, photoHeight)
		}
		r, g, bl, _ := p.Image.At(photoWidth/2, photoHeight/2).RGBA()
		key := [3]uint8{uint8(r >> 8), uint8(g >> 8), uint8(bl >> 8)}
		if other, dup := seen[key]; dup {
			t.Errorf("%s and %s have the same center pixel", p.Name, other)
		}
		seen[key] = p.Name
	}
	env := mount(t)
	row := bounds(t, env, "thumb-aurora").Origin.Y
	perRow := 0
	for _, p := range photos[:6] {
		if bounds(t, env, "thumb-"+lower(p.Name)).Origin.Y == row {
			perRow++
		}
	}
	if perRow != 3 {
		t.Errorf("%d thumbnails per row, want 3 in the 640px window", perRow)
	}
	if got := len(env.LastScene().Images); got < 2*perRow {
		t.Errorf("frame drew %d images, want at least the two visible rows (%d)", got, 2*perRow)
	}
}

func lower(s string) string {
	out := []byte(s)
	for i, c := range out {
		if c >= 'A' && c <= 'Z' {
			out[i] = c + 32
		}
	}
	return string(out)
}
