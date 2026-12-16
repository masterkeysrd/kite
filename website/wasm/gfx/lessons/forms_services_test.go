package lessons

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/offscreen"
	"github.com/masterkeysrd/kite/gfx/ui/uitest"
)

func TestGfxGuideSignupForm(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 520, Height: 300},
	})
	uitest.Mount(t, env, signupForm())
	field := formsServicesVisible(t, env, "signup-name")
	notes := formsServicesVisible(t, env, "signup-notes")
	submit := formsServicesVisible(t, env, "signup-submit")
	feedback := formsServicesVisible(t, env, "signup-feedback")

	domtest.Expect(t, field).ToBeFocused()
	env.Play("  ", "<Enter>")
	domtest.Expect(t, feedback).ToHaveTextContent("Please enter your name first.")

	env.Play("Ada  ", "<Enter>")
	domtest.Expect(t, field).ToHaveValue("  Ada  ")
	domtest.Expect(t, feedback).ToHaveTextContent("Welcome, Ada!")

	env.Play("<Tab>")
	domtest.Expect(t, notes).ToBeFocused().ToHaveTextContent("Release notes: Off")
	env.Play("<Enter>")
	domtest.Expect(t, notes).ToHaveTextContent("Release notes: On")
	env.Play("<Tab>")
	domtest.Expect(t, submit).ToBeFocused()
	env.Play("<Enter>")
	domtest.Expect(t, feedback).ToHaveTextContent("Welcome, Ada! Release notes enabled.")
}

func TestGfxGuideServiceTable(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 520, Height: 300},
	})
	env.Window.Body().AppendChild(serviceTable())
	env.Flush()

	ids := [...]string{"gateway", "worker", "cache"}
	initial := [...]string{"12 ms", "88 ms", "4 ms"}
	var rows [len(ids)]*element.BoxElement
	var latencies [len(ids)]dom.Element
	var textNodes [len(ids)]dom.Node
	for i, id := range ids {
		row := formsServicesVisible(t, env, "service-row-"+id)
		var ok bool
		rows[i], ok = row.(*element.BoxElement)
		if !ok {
			t.Fatalf("%s row has type %T, want a GFX view", id, row)
		}
		latencies[i] = formsServicesVisible(t, env, "service-latency-"+id)
		domtest.Expect(t, latencies[i]).ToHaveTextContent(initial[i])
		textNodes[i] = latencies[i].FirstChild()
	}
	summary := formsServicesVisible(t, env, "service-summary")
	summaryText := summary.FirstChild()
	assertView := func(hidden [len(ids)]bool, message string) {
		t.Helper()
		for i, id := range ids {
			row := rows[i]
			if env.GetNodeByID("service-row-"+id) != row || row.IsHidden() != hidden[i] {
				t.Errorf("%s should retain its row and have hidden=%t", id, hidden[i])
			}
			if !hidden[i] {
				formsServicesVisible(t, env, "service-row-"+id)
			}
		}
		if summary.FirstChild() != summaryText {
			t.Error("summary text node was replaced")
		}
		domtest.Expect(t, summary).ToHaveTextContent(message)
	}

	assertView([3]bool{}, "Sample 1  ·  Showing 3 of 3  ·  Avg 34 ms")
	formsServicesClick(t, env, "service-filter-healthy")
	assertView([3]bool{false, true, false}, "Sample 1  ·  Showing 2 of 3  ·  Avg 8 ms")
	formsServicesClick(t, env, "service-filter-degraded")
	assertView([3]bool{true, false, true}, "Sample 1  ·  Showing 1 of 3  ·  Avg 88 ms")
	formsServicesClick(t, env, "service-refresh")
	assertView([3]bool{true, false, true}, "Sample 2  ·  Showing 1 of 3  ·  Avg 96 ms")
	formsServicesClick(t, env, "service-filter-all")
	assertView([3]bool{}, "Sample 2  ·  Showing 3 of 3  ·  Avg 39 ms")

	for i, want := range [3]string{"16 ms", "96 ms", "7 ms"} {
		latency := env.GetNodeByID("service-latency-" + ids[i])
		if latency != latencies[i] || latencies[i].FirstChild() != textNodes[i] {
			t.Errorf("%s latency should retain its element and text node", ids[i])
		}
		domtest.Expect(t, latency).ToHaveTextContent(want)
	}
}

func formsServicesVisible(t *testing.T, env *gfxtest.Environment, id string) dom.Element {
	t.Helper()
	el := env.GetNodeByID(id)
	if el == nil {
		t.Fatalf("missing %s", id)
	}
	r, ok := el.GetBoundingClientRect()
	if !ok || r.Size.Width <= 0 || r.Size.Height <= 0 || r.Origin.X < 0 || r.Origin.Y < 0 ||
		r.Origin.X+r.Size.Width > 520 || r.Origin.Y+r.Size.Height > 300 {
		t.Fatalf("%s is not fully visible in the 520×300 viewport: %+v", id, r)
	}
	return el
}

func formsServicesClick(t *testing.T, env *gfxtest.Environment, id string) {
	t.Helper()
	el := formsServicesVisible(t, env, id)
	r, _ := el.GetBoundingClientRect()
	env.Click(float32(r.Origin.X+r.Size.Width/2), float32(r.Origin.Y+r.Size.Height/2))
}
