package term

import (
	"fmt"
	"image/color"
	"math"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/term/ui/uitest"
	"github.com/masterkeysrd/kite/x/stage"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/internal/render"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/backend/headless"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/ui"

	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/term/termtest"
)

func TestStageAppPanelJunctions(t *testing.T) {
	stg := stage.New().GlobalBool("Show Border", true)
	stg.Register("Button", []stage.Scene{{
		Name: "Default",
		Render: func(*stage.Context) kitex.Node {
			return kitex.Text("Button")
		},
	}})

	h := uitest.Render(t, Root(stg), termtest.Config{Width: 140, Height: 65})
	for _, tc := range []struct {
		x, y int
		want string
	}{
		{34, 1, "├"},
		{34, 55, "├"},
		{87, 55, "┬"},
	} {
		h.ExpectScreen().CellAt(tc.x, tc.y).ToHaveContent(tc.want)
	}
}

func TestStageNavigation(t *testing.T) {
	for _, tc := range []struct{ path, prefix string }{
		{"Counter", "Default › Counter"},
		{"Demo/Counter", "Default › Demo › Counter"},
		{"Kit/Demo/Counter", "Kit › Demo › Counter"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			stg := stage.New()
			scene := func(*stage.Context) kitex.Node {
				return kitex.Text("Sample")
			}
			stg.Register(tc.path, []stage.Scene{
				{Name: "Basic", Render: scene}, {Name: "Advanced", Render: scene},
			})
			stg.GlobalSelect("Theme", []string{"Dark", "Light"}, "Dark")
			h := uitest.Render(t, Root(stg), termtest.Config{Width: 140, Height: 45})
			for _, c := range []*palette{dark, light} {
				if c == light {
					h.User().Click(h.Screen().GetByText("Dark ▾"))
				}
				h.ExpectScreen().
					Region(2, 2, 1, 1).ToHaveBackground(c.sidebar).
					Region(2, 3, 1, 1).ToHaveBackground(c.field).
					Region(40, 5, 1, 1).ToHaveBackground(c.canvas).
					Region(40, 38, 1, 1).ToHaveBackground(c.panel)
			}
			for _, step := range []struct{ key, name string }{
				{"", "Basic"}, {"j", "Advanced"}, {"k", "Basic"},
			} {
				if step.key != "" {
					h.KeyPress(step.key)
				}
				want := tc.prefix + " › " + step.name
				if !strings.Contains(h.DumpText(), want) {
					t.Errorf("expected breadcrumb %q", want)
				}
			}
			h.KeyPress("/")
			h.Type("adv")
			if strings.Contains(h.DumpText(), "· Basic") {
				t.Error("filter did not hide Basic")
			}
			h.User().Click(h.Screen().GetByText("· Advanced"))
			if !strings.Contains(h.DumpText(), tc.prefix+" › Advanced") {
				t.Error("click did not update breadcrumb")
			}
		})
	}
}

func TestWorkbenchEdges(t *testing.T) {
	for _, width := range []int{140, 160} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			stg := stage.New()
			stg.Register("Button", []stage.Scene{{
				Name: "Basic",
				Render: func(*stage.Context) kitex.Node {
					return kitex.Text("Example")
				},
			}})
			h := uitest.Render(t, Root(stg), termtest.Config{Width: width, Height: 45})
			divider := width/4 - 1
			h.ExpectScreen().
				Region(divider-1, 3, 1, 1).ToHaveBackground(dark.field).
				Region(divider, 3, 1, 1).ToHaveBackground(dark.field).
				CellAt(divider, 3).ToHaveContent("│").
				Region(divider-1, 7, 2, 1).ToHaveBackground(style.RGB(67, 56, 202)).
				CellAt(divider, 7).ToHaveContent("│").
				Region(divider+1, 34, width-divider-1, 1).ToHaveBackground(dark.canvas).
				Region(divider+1, 35, 1, 1).ToHaveBackground(dark.canvas).
				CellAt(divider, 35).ToHaveContent("├")
		})
	}
}

func TestStageApp_LayoutWidth(t *testing.T) {
	stg := stage.New()
	stg.Register("Button", []stage.Scene{
		{
			Name: "Default",
			Render: func(c *stage.Context) kitex.Node {
				return kitex.Text(c.Text("Label", "DefaultVal"))
			},
		},
	})

	b := headless.New(80, 24)
	eng := term.New(b)
	defer eng.Stop()

	root := element.NewBox(eng.Document())
	root.Style(style.S().Width(style.Pct(100)).Height(style.Pct(100)))
	eng.Mount(root)

	mounted := ui.CreateRoot(root)
	mounted.Render(renderUI(stg))
	defer mounted.Unmount()
	eng.Frame()

	var findInputROs func(ro render.Object) []render.Object
	findInputROs = func(ro render.Object) []render.Object {
		if ro == nil {
			return nil
		}
		var res []render.Object
		if el, ok := ro.EventTarget().(dom.Element); ok && el.TagName() == "input" {
			res = append(res, ro)
		}
		for child := range ro.Children() {
			res = append(res, findInputROs(child)...)
		}
		return res
	}

	rootRO := eng.RenderObject(root)
	inputROs := findInputROs(rootRO)
	if len(inputROs) == 0 {
		t.Fatal("expected to find at least one input element render object")
	}

	for _, ro := range inputROs {
		frag := ro.Fragment()
		var width int
		if frag != nil {
			width = int(frag.Size.Width)
		}
		el := ro.EventTarget().(dom.Element)

		path := el.TagName()
		for p := el.Parent(); p != nil; p = p.Parent() {
			if pel, ok := p.(dom.Element); ok {
				path = pel.TagName() + " > " + path
			}
		}

		t.Logf("Input element DOM path: %s, Width=%d, FragNil=%v", path, width, frag == nil)
		if frag != nil && frag.Size.Width <= 3 {
			t.Errorf("Input element width is too narrow: %d", frag.Size.Width)
		}
	}
}

func TestStageApp_NestedSections(t *testing.T) {
	stg := stage.New()
	empty := func(*stage.Context) kitex.Node {
		return nil
	}
	stg.Register("FlatComp", []stage.Scene{{Name: "Scene1", Render: empty}})
	stg.Register("Suite/Button", []stage.Scene{{Name: "Scene3", Render: empty}})
	stg.Register("Category/Subcat/Comp", []stage.Scene{{Name: "Scene2", Render: empty}})

	doc := dom.NewDocument()
	container := element.NewBox(doc)

	// Render the stage UI
	mounted := ui.CreateRoot(container)
	mounted.Render(renderUI(stg))
	defer mounted.Unmount()

	// Helper to find all text elements
	var textContents []string
	var collectTexts func(dom.Node)
	collectTexts = func(n dom.Node) {
		if txt, ok := n.(*element.TextElement); ok {
			textContents = append(textContents, txt.TextContent())
		}
		if box, ok := n.(*element.BoxElement); ok {
			text := box.TextContent()
			if strings.HasPrefix(text, "▸ ") || strings.HasPrefix(text, "▾ ") {
				textContents = append(textContents, text)
			}
		}
		for child := range n.ChildNodes() {
			collectTexts(child)
		}
	}
	collectTexts(container)

	// Helper to check if any string in slice contains substring
	hasSubstring := func(slice []string, substring string) bool {
		for _, s := range slice {
			if strings.Contains(s, substring) {
				return true
			}
		}
		return false
	}

	// Verify Category and Subcat are rendered as folder nodes
	if !hasSubstring(textContents, "Category") {
		t.Errorf("expected Category folder header in sidebar, got texts: %v", textContents)
	}
	if !hasSubstring(textContents, "Subcat") {
		t.Errorf("expected Subcat folder header in sidebar, got texts: %v", textContents)
	}
	if !hasSubstring(textContents, "Comp") {
		t.Errorf("expected Comp component header in sidebar, got texts: %v", textContents)
	}

	// Verify "Default" is rendered as a closed top-level folder
	if !hasSubstring(textContents, "▸ Default") {
		t.Errorf("expected closed '▸ Default' folder in sidebar, got texts: %v", textContents)
	}

	// FlatComp and Suite/Button should NOT be visible yet since Default is collapsed
	if hasSubstring(textContents, "FlatComp") {
		t.Errorf("FlatComp should not be visible when Default folder is collapsed, "+
			"got texts: %v", textContents)
	}
	if hasSubstring(textContents, "Suite") {
		t.Errorf("Suite folder should not be visible when Default folder is collapsed, "+
			"got texts: %v", textContents)
	}

	// Find the Box/Element containing "▸ Default"
	var defaultBox dom.Node
	var findDefaultBox func(dom.Node)
	findDefaultBox = func(n dom.Node) {
		if box, ok := n.(*element.BoxElement); ok && box.TextContent() == "▸ Default" {
			defaultBox = box
			return
		}
		for child := range n.ChildNodes() {
			findDefaultBox(child)
			if defaultBox != nil {
				return
			}
		}
	}
	findDefaultBox(container)
	if defaultBox == nil {
		t.Fatal("expected to find '▸ Default' in sidebar")
	}

	// Click to expand Default (level 1)
	el, ok := defaultBox.EventTarget().(element.Element)
	if !ok {
		t.Fatal("expected defaultBox to be an element.Element")
	}
	el.DispatchEvent(event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonLeft, 0))

	// Re-collect texts to find "▸ Suite" (level 2) and "▸ FlatComp" (level 2)
	textContents = nil
	collectTexts(container)

	if !hasSubstring(textContents, "▸ Suite") {
		t.Errorf("expected '▸ Suite' folder under Default, got texts: %v", textContents)
	}

	// FlatComp should now be visible directly under Default category!
	if !hasSubstring(textContents, "FlatComp") {
		t.Errorf("expected FlatComp header in sidebar directly under 'Default' category, "+
			"got texts: %v", textContents)
	}
}

type MyTestProps struct {
	Label    string `stage:"label:Custom Label;default:Hello"`
	Disabled bool   `stage:"default:true"`
	Padding  int    `stage:"default:3;min:0;max:10"`
	Theme    string `stage:"select:light,dark;default:light"`
}

func TestStageApp_ReflectionAndRegistry(t *testing.T) {
	reg := stage.NewRegistry()

	stage.Register(reg, stage.ComponentConfig[MyTestProps]{
		Name: "ReflectedComponent",
		DefaultProps: MyTestProps{
			Label:    "InitialHello",
			Disabled: true,
			Padding:  5,
			Theme:    "dark",
		},
		Render: func(c *stage.Context, props MyTestProps) kitex.Node {
			println("RENDERING SCENE PROPS:", props.Label, props.Disabled, props.Padding, props.Theme)
			return kitex.Text(fmt.Sprintf("%s-%v-%d-%s",
				props.Label, props.Disabled, props.Padding, props.Theme,
			))
		},
		Controls: map[string]stage.ControlOverride{
			"Label": {
				Label: "Override Label",
			},
		},
		Scenes: []stage.SceneConfig[MyTestProps]{
			{
				Name: "Variation1",
				Props: MyTestProps{
					Label:    "VarHello",
					Disabled: true,
					Padding:  8,
					Theme:    "light",
				},
			},
		},
	})

	stg := stage.New()
	stg.Merge("NestedFolder", reg)

	doc := dom.NewDocument()
	container := element.NewBox(doc)

	// Render the stage UI
	mounted := ui.CreateRoot(container)
	mounted.Render(renderUI(stg))
	defer mounted.Unmount()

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

	// Helper to find all text elements
	var collectTexts func(dom.Node, *[]string)
	collectTexts = func(n dom.Node, res *[]string) {
		if txt, ok := n.(*element.TextElement); ok {
			*res = append(*res, txt.TextContent())
		}
		for child := range n.ChildNodes() {
			collectTexts(child, res)
		}
	}
	var textContents []string
	collectTexts(container, &textContents)
	t.Logf("Rendered text nodes: %v", textContents)

	// Verify the default scene rendered correctly with the default props values
	// Our initial values: "InitialHello", true, 5, "dark"
	// So text should be "InitialHello-true-5-dark"
	if txt := findText(container, "InitialHello-true-5-dark"); txt == nil {
		t.Fatal("expected default scene to render initial props text")
	}

	// Verify the controls labels are rendered correctly (with the override)
	if txt := findText(container, "Override Label"); txt == nil {
		t.Error("expected 'Override Label' control label to be rendered")
	}
	if txt := findText(container, "Disabled"); txt == nil {
		t.Error("expected 'Disabled' control label to be rendered")
	}
	if txt := findText(container, "Padding"); txt == nil {
		t.Error("expected 'Padding' control label to be rendered")
	}
	if txt := findText(container, "Theme"); txt == nil {
		t.Error("expected 'Theme' control label to be rendered")
	}

	// Find the Variation1 scene item in the sidebar and click it
	var variation1Item dom.Node
	var findVariation1 func(dom.Node)
	findVariation1 = func(n dom.Node) {
		if txt, ok := n.(*element.TextElement); ok && txt.TextContent() == "· Variation1" {
			variation1Item = n.Parent()
			return
		}
		for child := range n.ChildNodes() {
			findVariation1(child)
			if variation1Item != nil {
				return
			}
		}
	}
	findVariation1(container)
	if variation1Item == nil {
		t.Fatal("expected to find scene item '· Variation1' in sidebar")
	}

	// Click the variation scene
	el, ok := variation1Item.EventTarget().(element.Element)
	if !ok {
		t.Fatal("expected variation1Item to be an element.Element")
	}
	t.Logf("variation1Item type: %T, tag: %s, Listeners: %v", el, el.TagName(), el.Listeners())
	el.DispatchEvent(event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonLeft, 0))

	// Re-collect texts
	textContents = nil
	collectTexts(container, &textContents)
	t.Logf("Rendered text nodes after click: %v", textContents)

	// Verify that the Canvas text node has updated to the Variation1 props values:
	// "VarHello-true-8-light"
	if txt := findText(container, "VarHello-true-8-light"); txt == nil {
		t.Fatal("expected scene to render Variation1 props text after clicking it")
	}
}

func TestPersistentGroups(t *testing.T) {
	for _, method := range []string{"click", "down"} {
		t.Run(method, func(t *testing.T) {
			stg := stage.New()
			scene := func(*stage.Context) kitex.Node {
				return kitex.Text("Preview")
			}
			stg.Register("Alpha", []stage.Scene{{Name: "First", Render: scene}})
			stg.Register("Beta", []stage.Scene{
				{Name: "Second", Render: scene}, {Name: "Third", Render: scene},
			})
			h := uitest.Render(t, Root(stg), termtest.Config{Width: 140, Height: 45})
			check := func(alpha, beta, selected string) {
				t.Helper()
				text := h.DumpText()
				for _, want := range []string{alpha + " Alpha", beta + " Beta", " › " + selected} {
					if !strings.Contains(text, want) {
						t.Fatalf("missing %q with selection %s", want, selected)
					}
				}
			}
			check("▾", "▸", "First")
			h.User().Click(h.Screen().GetByText("▸ Beta"))
			h.User().Click(h.Screen().GetByText("· Second"))
			check("▾", "▾", "Second")
			h.User().Click(h.Screen().GetByText("▾ Alpha"))
			h.KeyPress("down")
			check("▸", "▾", "Third")
			h.KeyPress("up")
			h.KeyPress("up")
			check("▸", "▾", "Second")
			h.KeyPress("/")
			h.Type("first")
			if method == "click" {
				h.User().Click(h.Screen().GetByText("· First"))
				h.Env.Click(4, 3)
			} else {
				h.KeyPress("down")
			}
			h.KeyPress("end")
			for range len("first") {
				h.KeyPress("backspace")
			}
			check("▾", "▾", "First")
			h.KeyPress("escape")
			h.KeyPress("left")
			check("▸", "▾", "First")
			h.KeyPress("right")
			check("▾", "▾", "First")
		})
	}
}

func TestPaletteContrast(t *testing.T) {
	for theme, c := range map[string]*palette{"Dark": dark, "Light": light} {
		for _, surface := range []color.Color{c.canvas, c.sidebar, c.panel} {
			a, b := luminance(c.line), luminance(surface)
			if (max(a, b)+0.05)/(min(a, b)+0.05) < 3 {
				t.Errorf("%s: divider lacks contrast on %v", theme, surface)
			}
		}
		for _, pair := range [][2]color.Color{
			{c.text, c.canvas}, {c.text, c.field}, {c.text, c.sidebar}, {c.text, c.panel},
			{c.muted, c.field}, {c.muted, c.sidebar}, {c.muted, c.panel},
			{c.green, c.field}, {c.green, c.panel}, {c.amber, c.panel},
			{c.soft, c.panel}, {c.soft, c.sidebar}, {c.accent, c.panel},
			{light.canvas, selection},
		} {
			a, b := luminance(pair[0]), luminance(pair[1])
			ratio := (max(a, b) + 0.05) / (min(a, b) + 0.05)
			if ratio < 4.5 {
				t.Errorf("%s: %v contrast %.2f, want at least 4.5", theme, pair, ratio)
			}
		}
	}
}

func luminance(c color.Color) float64 {
	linear := func(channel uint32) float64 {
		v := float64(channel) / 65535
		if v <= 0.04045 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	r, g, b, _ := c.RGBA()
	return 0.2126*linear(r) + 0.7152*linear(g) + 0.0722*linear(b)
}
