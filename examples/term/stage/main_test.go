package main

import (
	"image/color"
	"math"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/term/backend"
	"github.com/masterkeysrd/kite/term/termtest"
	"github.com/masterkeysrd/kite/term/ui/uitest"
)

func TestStagePanelJunctions(t *testing.T) {
	h := uitest.Render(t, App(), termtest.Config{Width: 140, Height: 65})
	h.ExpectScreen().
		CellAt(34, 1).ToHaveContent("├").
		CellAt(34, 55).ToHaveContent("├").
		CellAt(87, 55).ToHaveContent("┬")
}

func TestStageWorkbench(t *testing.T) {
	for _, theme := range []string{"Dark", "Light"} {
		t.Run(theme, func(t *testing.T) {
			h := uitest.Render(t, App(), termtest.Config{Width: 140, Height: 45})
			if theme == "Light" {
				h.User().Click(h.Screen().GetByText("Dark ▾"))
			}
			text := h.DumpText()
			for _, want := range []string{
				"Default › Counter › Basic Counter", theme + " ▾", "Filter (press /)...",
				"SCENES", "CONTROLS", "ACTION LOG", "▾ Default", "▾ Counter",
				"· Basic Counter", "· Progress Bar", "▸ Status Badges", "[−] 0 [+]",
			} {
				if !strings.Contains(text, want) {
					t.Errorf("missing %q", want)
				}
			}
			colors := &darkScene
			if theme == "Light" {
				colors = &lightScene
			}
			frame := h.Env.Backend.LastFrame()
			if frame.Surface == nil {
				t.Fatal("missing framebuffer")
			}
			for _, tc := range []struct {
				x, y   int
				glyph  string
				fg, bg color.Color
			}{
				{81, 16, "C", colors.muted, nil},
				{87, 18, "0", white, purple},
				{83, 20, "L", ink, emerald},
			} {
				cell := frame.Surface.CellAt(tc.x, tc.y)
				wrongFill := tc.bg != nil && cell.Bg != tc.bg
				if cell.Content != tc.glyph || cell.Fg != tc.fg || wrongFill {
					t.Errorf("at (%d,%d) got %+v, want %+v", tc.x, tc.y, cell, tc)
				}
			}
			h.ExpectScreen().Region(84, 18, 7, 1).ToHaveBackground(purple)
			if strings.ContainsAny(text, "📖🛠📋") {
				t.Error("emoji in headers")
			}
			h.ExpectScreen().
				CellAt(6, 6).ToHaveContent("C").CellAt(6, 6).ToHaveAttribute(backend.CellBold).
				CellAt(8, 7).ToHaveContent("B").CellAt(8, 7).ToNotHaveAttribute(backend.CellBold).
				CellAt(8, 8).ToHaveContent("P").CellAt(8, 8).ToNotHaveAttribute(backend.CellBold)

			for _, tc := range []struct {
				click    string
				outlines int
			}{
				{"", 1}, {"[✓]", 0}, {"[ ]", 1},
			} {
				if tc.click != "" {
					h.User().Click(h.Screen().GetByText(tc.click))
				}
				frame := h.DumpText()
				if got := strings.Count(frame, "│                 │"); got != 4*tc.outlines {
					t.Errorf("expected padded rows inside outline, got %d", got)
				}
				for _, edge := range []string{"┌", "┐", "└", "┘", "│  Current Count  │",
					"┌─────────────────┐", "└─────────────────┘", "│    Log Value    │"} {
					if strings.Count(frame, edge) != tc.outlines {
						t.Errorf("after %q: want %d copies of %q", tc.click, tc.outlines, edge)
					}
				}
				if strings.ContainsAny(frame, "╔╗╚╝") {
					t.Error("unexpected double border")
				}
			}
		})
	}
}

func TestSceneContrast(t *testing.T) {
	for _, tc := range []struct {
		colors scenePalette
		canvas color.Color
	}{
		{darkScene, ink}, {lightScene, white},
	} {
		c := tc.colors
		x, y := luminance(c.outline), luminance(tc.canvas)
		if (max(x, y)+0.05)/(min(x, y)+0.05) < 3 {
			t.Errorf("outline %v lacks contrast on %v", c.outline, tc.canvas)
		}
		for _, pair := range [][2]color.Color{
			{c.text, tc.canvas}, {c.muted, tc.canvas}, {white, purple}, {ink, emerald},
			{white, disabledFill}, {white, dangerFill}, {ink, successFill}, {ink, warningFill},
			{c.ocean, tc.canvas}, {c.sunset, tc.canvas}, {c.forest, tc.canvas},
			{c.onCard, c.ocean}, {c.onCard, c.sunset}, {c.onCard, c.forest},
		} {
			a, b := luminance(pair[0]), luminance(pair[1])
			ratio := (max(a, b) + 0.05) / (min(a, b) + 0.05)
			if ratio < 4.5 {
				t.Errorf("%v contrast %.2f, want at least 4.5", pair, ratio)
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

func TestStageTreeExpansion(t *testing.T) {
	for _, method := range []string{"filter click", "filter keyboard", "keyboard"} {
		t.Run(method, func(t *testing.T) {
			h := uitest.Render(t, App(), termtest.Config{Width: 140, Height: 45})
			initial := h.DumpText()
			for _, label := range []string{
				"▾ Default", "▾ Counter", "· Basic Counter", "▸ DesignSystem",
				"▸ Text Input", "▸ Status Badges",
			} {
				if !strings.Contains(initial, label) {
					t.Errorf("missing initial row %q", label)
				}
			}
			h.User().Click(h.Screen().GetByText("▾ Counter"))
			if strings.Contains(h.DumpText(), "· Basic Counter") {
				t.Error("manual collapse did not hide selected scene")
			}
			h.User().Click(h.Screen().GetByText("▸ Counter"))
			if !strings.Contains(h.DumpText(), "· Basic Counter") {
				t.Error("manual expansion did not restore selected scene")
			}
			if method == "keyboard" {
				for range 4 {
					h.KeyPress("j")
				}
			} else {
				h.KeyPress("/")
				h.Type("interactive")
				if method == "filter click" {
					h.User().Click(h.Screen().GetByText("· Interactive Button"))
					h.Env.Click(4, 3)
				} else {
					h.KeyPress("down")
				}
				h.KeyPress("end")
				for range len("interactive") {
					h.KeyPress("backspace")
				}
			}
			text := h.DumpText()
			for _, label := range []string{
				"▾ Default", "▾ Counter", "· Basic Counter",
				"DesignSystem › Buttons › Button › Interactive Button",
				"▾ DesignSystem", "▾ Buttons", "▾ Button ", "· Interactive Button", "▸ Layouts",
			} {
				if !strings.Contains(text, label) {
					t.Errorf("missing %q after %s", label, method)
				}
			}
		})
	}
}

func TestStageStepperAndLog(t *testing.T) {
	const hint = "Actions from the scene appear here."
	for _, tc := range []struct{ button, value string }{{"[−]", "-1"}, {"[+]", "1"}} {
		t.Run(tc.button, func(t *testing.T) {
			h := uitest.Render(t, App(), termtest.Config{Width: 140, Height: 45})
			h.User().Click(h.Screen().GetByText(tc.button))
			if !strings.Contains(h.DumpText(), "[−] "+tc.value+" [+]") {
				t.Errorf("expected compact stepper showing %s", tc.value)
			}
			message := "Count is " + tc.value
			for _, step := range []struct{ click, want, absent string }{
				{"", hint, message}, {"Log Value", message, hint}, {"Clear", hint, message},
			} {
				if step.click != "" {
					h.User().Click(h.Screen().GetByText(step.click))
				}
				text := h.DumpText()
				if !strings.Contains(text, step.want) || strings.Contains(text, step.absent) {
					t.Errorf("after %q: want %q without %q", step.click, step.want, step.absent)
				}
			}
		})
	}
}
