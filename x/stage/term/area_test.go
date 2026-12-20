package term

import (
	"fmt"
	"image/color"
	"strings"
	"testing"
	"testing/synctest"
	"time"
	"unicode/utf8"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/termtest"
	"github.com/masterkeysrd/kite/term/ui"
	"github.com/masterkeysrd/kite/term/ui/uitest"
	"github.com/masterkeysrd/kite/x/stage"
)

func colorWorkbench(t *testing.T, theme string) *uitest.Harness {
	t.Helper()
	stg := stage.New().GlobalSelect("Theme", []string{"Dark", "Light"}, theme)
	count := 0
	scene := func(c *stage.Context) kitex.Node {
		c.Text("User", "Ada")
		c.Bool("Enabled", true)
		c.Int("Total", 42)
		emit := func(*event.MouseEvent) {
			count++
			c.Log(fmt.Sprintf(`save("a b", -2.5, true, null, %d)`, count))
		}

		return ui.Button(ui.ButtonProps{OnClick: emit},
			kitex.Text("Emit"),
		)
	}
	stg.Register("Example", []stage.Scene{
		{Name: "First", Render: scene}, {Name: "Next", Render: scene},
	})
	stg.Register("Other", []stage.Scene{{Name: "Third", Render: scene}})
	return uitest.Render(t, Root(stg), termtest.Config{Width: 140, Height: 45})
}

func checkInk(t *testing.T, h *uitest.Harness, text string, want color.Color) {
	t.Helper()
	frame := h.Env.Backend.LastFrame()
	if frame.Surface == nil {
		t.Fatal("missing framebuffer")
	}
	for y, line := range strings.Split(h.DumpText(), "\n") {
		if before, _, ok := strings.Cut(line, text); ok {
			x := utf8.RuneCountInString(before)
			cell := frame.Surface.CellAt(x, y)
			if cell.Fg != want {
				t.Errorf("%q at (%d,%d): got %v, want %v", text, x, y, cell.Fg, want)
			}
			return
		}
	}
	t.Errorf("missing %q:\n%s", text, h.DumpText())
}

func TestWorkbenchColors(t *testing.T) {
	for theme, c := range map[string]*palette{"Dark": dark, "Light": light} {
		t.Run(theme, func(t *testing.T) {
			h := colorWorkbench(t, theme)
			h.User().Click(h.Screen().GetByText("Emit"))
			frame := h.Env.Backend.LastFrame()
			if frame.Surface == nil {
				t.Fatal("missing framebuffer")
			}
			stamp := frame.Surface.CellAt(92, 39)
			if stamp.Content != ":" || stamp.Fg != c.muted {
				t.Errorf("expected muted timestamp, got %+v", stamp)
			}
			for _, tc := range []struct {
				text string
				ink  color.Color
			}{
				{"Default ›", c.muted}, {"First", c.soft}, {"▾ Default", c.soft},
				{"▸ Other", c.soft}, {"Enabled", c.muted}, {"[✓]", c.green},
				{"Ada", c.green}, {"42 [+]", c.amber}, {theme + " ▾", c.text},
				{"save(", c.accent}, {`"a b"`, c.green}, {"-2.5", c.amber},
				{"true", c.accent}, {"null", c.text},
			} {
				checkInk(t, h, tc.text, tc.ink)
			}
			h.User().Click(h.Screen().GetByText("[✓]"))
			checkInk(t, h, "[ ]", c.muted)
			for range 7 {
				h.User().Click(h.Screen().GetByText("Emit"))
			}
			for _, suffix := range []string{"8)", "7)", "6)"} {
				checkInk(t, h, suffix, c.amber)
			}
		})
	}
}

func TestFeedback(t *testing.T) {
	for theme, c := range map[string]*palette{"Dark": dark, "Light": light} {
		t.Run(theme, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := colorWorkbench(t, theme)
				checkInk(t, h, "ACTION LOG", c.muted)
				for _, target := range []string{"Clear", "· Next", "· First"} {
					h.User().Click(h.Screen().GetByText(target))
					checkInk(t, h, "ACTION LOG", c.amber)
					<-time.After(feedbackDuration - time.Millisecond)
					synctest.Wait()
					h.Flush()
					checkInk(t, h, "ACTION LOG", c.amber)
					<-time.After(2 * time.Millisecond)
					synctest.Wait()
					h.Flush()
					checkInk(t, h, "ACTION LOG", c.muted)
				}
			})
		})
	}
}

func TestControlColumns(t *testing.T) {
	for _, width := range []int{140, 180} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			stg := stage.New()
			stg.Register("Button", []stage.Scene{{
				Name: "Basic",
				Render: func(c *stage.Context) kitex.Node {
					c.Bool("Disabled", false)
					c.Text("Label Text", "Submit")
					c.Int("Size", 0)
					return kitex.Text("Example")
				},
			}})
			h := uitest.Render(t, Root(stg), termtest.Config{Width: width, Height: 45})
			left := width/4 + 2
			value := left + 12
			h.ExpectScreen().
				CellAt(left, 39).ToHaveContent("D").
				Region(value, 39, 5, 1).ToHaveBackground(dark.field).
				Region(left, 40, 36, 1).ToHaveBackground(dark.panel).
				CellAt(left, 41).ToHaveContent("L").
				Region(value-1, 41, 1, 1).ToHaveBackground(dark.panel).
				Region(value, 41, 24, 1).ToHaveBackground(dark.field).
				Region(value+24, 41, 1, 1).ToHaveBackground(dark.panel).
				Region(left, 42, 36, 1).ToHaveBackground(dark.panel).
				CellAt(left, 43).ToHaveContent("S").
				CellAt(value, 43).ToHaveContent("[")
		})
	}
}

func TestStageApp_ReconcilesKnobs(t *testing.T) {
	stg := stage.New()
	stg.Register("Button", []stage.Scene{
		{
			Name: "Default",
			Render: func(c *stage.Context) kitex.Node {
				return kitex.Text(c.Text("Label", "DefaultVal"))
			},
		},
	})

	doc := term.NewDocument()
	container := element.NewBox(doc)

	// Render the stage UI
	mounted := ui.CreateRoot(container)
	mounted.Render(renderUI(stg))
	defer mounted.Unmount()

	// Helper to find the input element in the tree
	var findInput func(dom.Node) *element.InputElement
	var inputCount int
	findInput = func(n dom.Node) *element.InputElement {
		if el, ok := n.(*element.InputElement); ok {
			inputCount++
			if inputCount == 2 {
				return el
			}
		}
		for child := range n.ChildNodes() {
			if found := findInput(child); found != nil {
				return found
			}
		}
		return nil
	}

	// Helper to find a text node with specific content
	var findText func(dom.Node, string) dom.Node
	findText = func(n dom.Node, content string) dom.Node {
		if txt, ok := n.(*element.TextElement); ok && txt.TextContent() == content {
			return txt
		}
		for child := range n.ChildNodes() {
			if found := findText(child, content); found != nil {
				return found
			}
		}
		return nil
	}

	var printTree func(dom.Node, int)
	printTree = func(n dom.Node, depth int) {
		indent := ""
		for range depth {
			indent += "  "
		}
		if el, ok := n.(dom.Element); ok {
			var idStr string
			if el.ID() != "" {
				idStr = fmt.Sprintf(" ID=%q", el.ID())
			}
			println(indent + "<" + el.TagName() + idStr + ">")
		} else if txt, ok := n.(*element.TextElement); ok {
			println(indent + "#text " + fmt.Sprintf("%q", txt.TextContent()))
		} else {
			println(indent + fmt.Sprintf("%T", n))
		}
		for child := range n.ChildNodes() {
			printTree(child, depth+1)
		}
	}

	println("--- TREE BEFORE ---")
	printTree(container, 0)

	// Verify default value is rendered in the Canvas
	defaultText := findText(container, "DefaultVal")
	if defaultText == nil {
		t.Fatal("expected default value 'DefaultVal' to be rendered in Canvas")
	}

	// Find the knob input widget in the Controls panel
	inp := findInput(container)
	if inp == nil {
		t.Fatal("expected to find InputElement in Controls panel")
	}

	// Simulate user typing a new value into the input field
	inp.SetValue("NewVal")
	inp.DispatchEvent(event.NewInput("NewVal"))

	println("--- TREE AFTER ---")
	printTree(container, 0)

	// Verify that the Canvas text node has updated to the new value
	newText := findText(container, "NewVal")
	if newText == nil {
		t.Fatal("expected Canvas text to update to 'NewVal' after input event")
	}
}

func scrollWorkbench(t *testing.T, height int) *uitest.Harness {
	t.Helper()
	stg := stage.New()
	sequence := 0
	for _, tc := range []struct {
		name string
		size int
	}{{"Small", 1}, {"Large", 12}} {
		scene := func(c *stage.Context) kitex.Node {
			for i := range tc.size {
				c.Text(fmt.Sprintf("Field %02d", i+1), fmt.Sprintf("value %02d", i+1))
			}
			emit := func(*event.MouseEvent) {
				sequence++
				c.Log(fmt.Sprintf("event %02d", sequence))
			}

			return ui.Button(ui.ButtonProps{OnClick: emit},
				kitex.Text("Emit"),
			)
		}
		stg.Register(tc.name, []stage.Scene{{Name: tc.name, Render: scene}})
	}
	return uitest.Render(t, Root(stg), termtest.Config{Width: 140, Height: height})
}

func TestPanelGeometry(t *testing.T) {
	for _, tc := range []struct{ height, divider int }{{45, 35}, {16, 8}, {12, 6}} {
		t.Run(fmt.Sprint(tc.height), func(t *testing.T) {
			h := scrollWorkbench(t, tc.height)
			canvas := h.GetByText("Emit").ParentElement()
			if canvas == nil {
				t.Fatal("missing canvas")
			}
			want, ok := canvas.GetBoundingClientRect()
			if !ok || want.Origin.Y != 2 || want.Size.Height != float32(tc.divider-2) {
				t.Fatalf("unexpected canvas: %+v", want)
			}
			for index, name := range []string{"Large", "Small"} {
				if index != 0 {
					h.Press("j")
				}
				if !strings.Contains(h.DumpText(), " › "+name+" › "+name) {
					t.Fatalf("expected scene %s", name)
				}
				for i := range 51 {
					if i > 0 {
						h.User().Click(h.Screen().GetByText("Emit"))
						latest := fmt.Sprintf("event %02d", index*50+i)
						if !strings.Contains(h.DumpText(), latest) {
							t.Fatalf("missing newest entry %q", latest)
						}
					}
					h.ExpectScreen().CellAt(34, tc.divider).ToHaveContent("├").
						CellAt(87, tc.divider).ToHaveContent("┬")
					parent := h.GetByText("Emit").ParentElement()
					if parent == nil {
						t.Fatal("lost canvas")
					}
					if got, ok := parent.GetBoundingClientRect(); !ok || got != want {
						t.Fatalf("after %d actions: canvas %+v, want %+v", i, got, want)
					}
				}
			}
		})
	}
}

func TestPanelScroll(t *testing.T) {
	h := scrollWorkbench(t, 45)
	h.ExpectScreen().CellAt(84, 39).ToHaveContent("┃").CellAt(137, 39).ToHaveContent(" ")
	for range 12 {
		h.User().Click(h.Screen().GetByText("Emit"))
	}
	for _, tc := range []struct {
		x, dy       int
		field, log  string
		left, right string
	}{
		{0, 0, "Field 01", "event 12", "┃", "┃"},
		{40, 30, "Field 12", "event 12", "│", "┃"},
		{105, 30, "Field 12", "event 01", "│", "│"},
		{40, -30, "Field 01", "event 01", "┃", "│"},
	} {
		if tc.dy != 0 {
			h.Env.Wheel(tc.x, 41, 0, tc.dy)
			h.Flush()
		}
		h.ExpectScreen().CellAt(37, 37).ToHaveContent("C").
			CellAt(90, 37).ToHaveContent("A").CellAt(133, 37).ToHaveContent("C").
			CellAt(84, 39).ToHaveContent(tc.left).CellAt(137, 39).ToHaveContent(tc.right)
		text := h.DumpText()
		if !strings.Contains(text, tc.field) || !strings.Contains(text, tc.log) {
			t.Fatalf("missing %s or %s after wheel at %d", tc.field, tc.log, tc.x)
		}
	}
	h.User().Click(h.Screen().GetByText("Emit"))
	if !strings.Contains(h.DumpText(), "event 01") {
		t.Error("new action moved the reader away from the oldest entry")
	}
	h.User().Click(h.Screen().GetByText("Clear"))
	h.Press("j")
	h.ExpectScreen().CellAt(84, 39).ToHaveContent(" ").CellAt(137, 39).ToHaveContent(" ")
}

func TestControlTabScroll(t *testing.T) {
	h := scrollWorkbench(t, 45)
	if strings.Contains(h.DumpText(), "Field 12") {
		t.Fatal("last field already visible")
	}
	h.User().Click(h.Screen().GetByText("Emit"))
	for i := range 12 {
		h.Press("tab")
		input, ok := h.Env.ActiveElement().(*element.InputElement)
		want := fmt.Sprintf("value %02d", i+1)
		if !ok || input.Value() != want || !strings.Contains(h.DumpText(), want) {
			t.Fatalf("expected visible focused %s, focus %T", want, h.Env.ActiveElement())
		}
	}
}
