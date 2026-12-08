package main

import (
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
)

const (
	windowWidth  = 960
	windowHeight = 680
)

func boundsOf(t *testing.T, env *gfxtest.Environment, id string) geom.Rect {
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

func clickID(t *testing.T, env *gfxtest.Environment, id string) {
	t.Helper()
	r := boundsOf(t, env, id)
	env.Click(r.Origin.X+r.Size.Width/2, r.Origin.Y+r.Size.Height/2)
	env.Flush()
}

func TestLayoutShowcase_TabsAndInteractiveToggles(t *testing.T) {
	env := gfxtest.New(t, windowWidth, windowHeight)
	env.Render(App())
	env.Flush()

	// 1. Default tab: Flexbox.
	gfxtest.Expect(t, env.GetNodeByID("section-title")).ToHaveTextContent("Flexbox layout")
	clickID(t, env, "flex-justify-center")
	clickID(t, env, "flex-wrap-off")
	if env.GetNodeByID("flex-wrap-stage") == nil {
		t.Fatal("expected flex-wrap-stage")
	}

	// 2. Grid tab: toggling gap increases grid stage height.
	clickID(t, env, "nav-grid")
	gfxtest.Expect(t, env.GetNodeByID("section-title")).ToHaveTextContent("CSS Grid layout")
	clickID(t, env, "grid-gap-8")
	h8 := boundsOf(t, env, "grid-stage").Size.Height
	clickID(t, env, "grid-gap-16")
	h16 := boundsOf(t, env, "grid-stage").Size.Height
	if h16 <= h8 {
		t.Fatalf("expected 16px grid gap height (%g) > 8px height (%g)", h16, h8)
	}

	// 3. Table tab: switching Separate vs Collapse changes row height due to collapsed borders.
	clickID(t, env, "nav-table")
	gfxtest.Expect(t, env.GetNodeByID("section-title")).ToHaveTextContent("Table border collapse")
	collapsedH := boundsOf(t, env, "layout-table").Size.Height
	clickID(t, env, "table-separate")
	separateH := boundsOf(t, env, "layout-table").Size.Height
	if separateH <= collapsedH {
		t.Fatalf("expected BorderSeparate height (%g) > BorderCollapse height (%g)", separateH, collapsedH)
	}
	clickID(t, env, "table-collapse")
	clickID(t, env, "table-rgba")
	clickID(t, env, "table-mixed")

	// 4. Lists tab: switching markers renders interactive & nested UL/OL lists.
	clickID(t, env, "nav-list")
	gfxtest.Expect(t, env.GetNodeByID("section-title")).ToHaveTextContent("List layout & markers")
	for _, id := range []string{"list-circle", "list-square", "list-decimal", "list-none", "list-disc"} {
		clickID(t, env, id)
	}
	if env.GetNodeByID("list-nested-ul") == nil || env.GetNodeByID("list-nested-ol") == nil {
		t.Fatal("expected nested UL and OL lists")
	}

	// 5. Scrollbars tab: switching Classic -> Overlay widens inner content by gutter width,
	// and dragging the vertical thumb scrolls the container.
	clickID(t, env, "nav-scroll")
	gfxtest.Expect(t, env.GetNodeByID("section-title")).ToHaveTextContent("Overflow & scrollbars")
	classicW := boundsOf(t, env, "scroll-vertical-inner").Size.Width
	clickID(t, env, "sb-overlay")
	overlayW := boundsOf(t, env, "scroll-vertical-inner").Size.Width
	if overlayW <= classicW {
		t.Fatalf("expected Overlay content width (%g) > Classic width (%g)", overlayW, classicW)
	}

	clickID(t, env, "sb-amber")
	sbBox := boundsOf(t, env, "scroll-vertical")
	scrollEl := env.GetNodeByID("scroll-vertical")
	// Vertical scrollbar sits flush inside right border (1px border, 12px amber width).
	trackX := sbBox.Origin.X + sbBox.Size.Width - 6
	env.Engine.SendMouse(trackX, sbBox.Origin.Y+15, event.ButtonLeft, false, false)
	env.Engine.SendMouse(trackX, sbBox.Origin.Y+120, event.ButtonLeft, false, true)
	env.Engine.SendMouse(trackX, sbBox.Origin.Y+120, event.ButtonLeft, true, false)
	env.Flush()
	if _, sy := scrollEl.Scroll(); sy <= 0 {
		t.Fatalf("expected thumb drag to scroll vertical container, got scrollY=%g", sy)
	}
}
