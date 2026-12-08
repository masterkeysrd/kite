package core

import (
	"fmt"
	"image"
	"image/color"
	"strings"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/website/wasm/gfx/demo"
)

func init() {
	demo.Register(demo.Spec{
		Name:   "doc-elements-form",
		Width:  320,
		Height: 168,
		Node:   func() kitex.Node { return frameNode(NotebookForm()) },
	})
	demo.Register(demo.Spec{
		Name:   "doc-elements-button",
		Width:  320,
		Height: 112,
		Node:   func() kitex.Node { return frameNode(ButtonDemo()) },
	})
	demo.Register(demo.Spec{
		Name:   "doc-elements-input",
		Width:  320,
		Height: 136,
		Node:   func() kitex.Node { return frameNode(TextInputDemo()) },
	})
	demo.Register(demo.Spec{
		Name:   "doc-elements-textarea",
		Width:  340,
		Height: 168,
		Node:   func() kitex.Node { return frameNode(TextAreaDemo()) },
	})
	demo.Register(demo.Spec{
		Name:   "doc-elements-checkbox",
		Width:  320,
		Height: 96,
		Node:   func() kitex.Node { return frameNode(CheckboxDemo()) },
	})
	demo.Register(demo.Spec{
		Name:   "doc-elements-radio",
		Width:  320,
		Height: 108,
		Node:   func() kitex.Node { return frameNode(RadioDemo()) },
	})
	demo.Register(demo.Spec{
		Name:   "doc-elements-select",
		Width:  320,
		Height: 210,
		Node:   func() kitex.Node { return frameNode(SelectDemo()) },
	})
	demo.Register(demo.Spec{
		Name:   "doc-elements-label",
		Width:  320,
		Height: 156,
		Node:   func() kitex.Node { return frameNode(LabelDemo()) },
	})
	demo.Register(demo.Spec{
		Name:   "doc-elements-progress",
		Width:  320,
		Height: 128,
		Node:   func() kitex.Node { return frameNode(ProgressDemo()) },
	})
	demo.Register(demo.Spec{
		Name:   "doc-elements-image",
		Width:  320,
		Height: 148,
		Node:   func() kitex.Node { return frameNode(ImageDemo()) },
	})
	demo.Register(demo.Spec{
		Name:   "doc-elements-lists",
		Width:  340,
		Height: 168,
		Node:   func() kitex.Node { return frameNode(ListsDemo()) },
	})
	demo.Register(demo.Spec{
		Name:   "doc-elements-table",
		Width:  320,
		Height: 164,
		Node:   func() kitex.Node { return frameNode(TableDemo()) },
	})
	demo.Register(demo.Spec{
		Name:   "doc-elements-overlay",
		Width:  320,
		Height: 144,
		Node:   func() kitex.Node { return frameNode(OverlayDemo()) },
	})
	demo.Register(demo.Spec{
		Name:   "doc-elements-dialog",
		Width:  340,
		Height: 184,
		Node:   func() kitex.Node { return frameNode(DialogDemo()) },
	})
}

func frameNode(child kitex.Node) kitex.Node {
	return gfx.View.Style(demo.Default.Container, child)
}

type elementStyles struct {
	Column       style.Style
	Row          style.Style
	MediaRow     style.Style
	RadioGroup   style.Style
	Columns      style.Style
	Primary      style.Style
	Button       style.Style
	Input        style.Style
	CompactInput style.Style
	TextArea     style.Style
	Progress     style.Style
	Label        style.Style
	InlineLabel  style.Style
	Muted        style.Style
	Heading      style.Style
	Accent       style.Style
	ImageFrame   style.Style
	TH           style.Style
	TD           style.Style
	Popover      style.Style
	DialogCard   style.Style
}

var elemStyles = func() elementStyles {
	c := demo.Default.Colors
	disabled := style.S().Opacity(0.5).Cursor(style.CursorNotAllowed)

	return elementStyles{
		Column: style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			AlignItems(style.AlignStart).
			RowGap(8),
		Row: style.S().
			Display(style.DisplayFlex).
			AlignItems(style.AlignCenter).
			ColumnGap(8),
		MediaRow: style.S().
			Display(style.DisplayFlex).
			AlignItems(style.AlignCenter).
			ColumnGap(14),
		RadioGroup: style.S().
			Display(style.DisplayFlex).
			ColumnGap(16),
		Columns: style.S().
			Display(style.DisplayFlex).
			ColumnGap(24),
		Primary: style.S().
			Padding(6, 12).
			Background(c.Accent).
			Color(style.White).
			Border(style.BorderRounded(1, c.Accent, 6)).
			Cursor(style.CursorPointer).
			Disabled(&disabled),
		Button: style.S().
			Padding(6, 12).
			Background(style.White).
			Color(c.Text).
			Border(style.BorderRounded(1, c.Border, 6)).
			Cursor(style.CursorPointer),
		Input:        style.S().Width(style.Px(220)),
		CompactInput: style.S().Width(style.Px(190)),
		TextArea:     style.S().Width(style.Px(296)).Height(style.Px(88)),
		Progress:     style.S().Width(style.Px(240)).Height(style.Px(10)),
		Label: style.S().
			Display(style.DisplayInlineBlock).
			FontWeight(style.FontWeightMedium).
			Cursor(style.CursorPointer),
		InlineLabel: style.S().
			Display(style.DisplayInlineFlex).
			AlignItems(style.AlignCenter).
			ColumnGap(8).
			Cursor(style.CursorPointer),
		Muted: style.S().Color(c.Muted),
		Heading: style.S().
			FontWeight(style.FontWeightBold).
			MarginBottom(4),
		Accent: style.S().
			Color(c.Accent).
			FontWeight(style.FontWeightBold),
		ImageFrame: style.S().
			Border(style.BorderRounded(1, c.Border, 8)),
		TH: style.S().
			Border(style.BorderAll(1, c.Border)).
			Background(c.Surface).
			Padding(6, 12),
		TD: style.S().
			Border(style.BorderAll(1, c.Border)).
			Background(style.White).
			Padding(6, 12),
		Popover: style.S().
			MarginTop(6).
			Padding(8, 12).
			Background(style.White).
			Color(c.Text).
			Border(style.BorderRounded(1, c.Border, 8)).
			BoxShadow(style.BoxShadow{
				OffsetY: 4,
				Blur:    12,
				Color:   style.RGBA(20, 46, 55, 40),
			}),
		DialogCard: style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			RowGap(12).
			Padding(14, 18).
			Background(style.White).
			Color(c.Text).
			Border(style.BorderRounded(1, c.Border, 10)),
	}
}()

//snippet:start doc-elements-form-reactive
var NotebookForm = kitex.FC("NotebookForm", func(kitex.NoProps) kitex.Node {
	title, setTitle := kitex.UseState("")
	saved, setSaved := kitex.UseState("")

	handleSave := func() { setSaved(title()) }

	return gfx.View.Style(elemStyles.Column,
		gfx.Text(gfx.TextProps{}, kitex.Text("Notebook title")),
		gfx.TextInput(gfx.TextInputProps{
			Style:           elemStyles.Input,
			AccessibleLabel: "Notebook title",
			Placeholder:     "Field notes",
			OnChange:        setTitle,
		}),
		gfx.Button(gfx.ButtonProps{
			Style:    elemStyles.Primary,
			Disabled: title() == "",
			OnPress:  handleSave,
		}, kitex.Text("Save")),
		gfx.Text.Style(elemStyles.Muted,
			kitex.Textf("Saved: %s", saved()),
		),
	)
})

//snippet:end

//snippet:start doc-elements-form-imperative
func NewNotebookForm() *element.ViewElement {
	var (
		input *element.TextInputElement
		save  *element.ButtonElement
		out   *element.TextElement
	)

	root := element.View(elemStyles.Column,
		element.Text("Notebook title"),
		element.TextInput("").
			Style(elemStyles.Input).
			Placeholder("Field notes").
			WithAccessibleLabel("Notebook title").
			Ref(&input),
		element.Button(elemStyles.Primary, "Save").
			Disabled(true).
			Ref(&save),
		element.Text(elemStyles.Muted, "Saved: ").
			Ref(&out),
	)

	input.OnChange(func(v string) {
		save.SetDisabled(v == "")
	})

	save.OnPress(func() {
		out.SetTextf("Saved: %s", input.Value())
	})

	return root
}

//snippet:end

//snippet:start doc-elements-button-reactive
var ButtonDemo = kitex.FC("ButtonDemo", func(kitex.NoProps) kitex.Node {
	count, setCount := kitex.UseState(0)
	locked, setLocked := kitex.UseState(false)

	toggleText := "Disable"
	if locked() {
		toggleText = "Enable"
	}

	handlePress := func() {
		setCount.Update(func(n int) int { return n + 1 })
	}
	handleToggle := func() {
		setLocked.Update(func(v bool) bool { return !v })
	}

	return gfx.View.Style(elemStyles.Column,
		gfx.View.Style(elemStyles.Row,
			gfx.Button(gfx.ButtonProps{
				Style:    elemStyles.Primary,
				Disabled: locked(),
				OnPress:  handlePress,
			}, kitex.Text("Press me")),
			gfx.Button(gfx.ButtonProps{
				Style:   elemStyles.Button,
				OnPress: handleToggle,
			}, kitex.Text(toggleText)),
		),
		gfx.Text.Style(elemStyles.Muted,
			kitex.Textf("Pressed %d times", count()),
		),
	)
})

//snippet:end

//snippet:start doc-elements-button-imperative
func NewButtonDemo() *element.ViewElement {
	var (
		press  *element.ButtonElement
		toggle *element.ButtonElement
		status *element.TextElement
	)

	root := element.View(elemStyles.Column,
		element.View(elemStyles.Row,
			element.Button(elemStyles.Primary, "Press me").
				Ref(&press),
			element.Button(elemStyles.Button, "Disable").
				Ref(&toggle),
		),
		element.Text(elemStyles.Muted, "Pressed 0 times").
			Ref(&status),
	)

	count := 0

	press.OnPress(func() {
		count++
		status.SetTextf("Pressed %d times", count)
	})

	toggle.OnPress(func() {
		locked := !press.IsDisabled()
		press.SetDisabled(locked)
		if locked {
			toggle.SetText("Enable")
		} else {
			toggle.SetText("Disable")
		}
	})

	return root
}

//snippet:end

//snippet:start doc-elements-input-reactive
var TextInputDemo = kitex.FC("TextInputDemo", func(kitex.NoProps) kitex.Node {
	text, setText := kitex.UseState("")
	masked, setMasked := kitex.UseState(false)

	mode := "Mask"
	if masked() {
		mode = "Show"
	}
	summary := "(empty)"
	if text() != "" {
		summary = text()
	}

	handleToggleMask := func() {
		setMasked.Update(func(v bool) bool { return !v })
	}

	return gfx.View.Style(elemStyles.Column,
		gfx.View.Style(elemStyles.Row,
			gfx.TextInput(gfx.TextInputProps{
				Style:           elemStyles.CompactInput,
				Placeholder:     "Display name",
				AccessibleLabel: "Display name",
				Password:        masked(),
				OnChange:        setText,
			}),
			gfx.Button(gfx.ButtonProps{
				Style:   elemStyles.Button,
				OnPress: handleToggleMask,
			}, kitex.Text(mode)),
		),
		gfx.Text.Style(elemStyles.Muted,
			kitex.Textf("Value: %s", summary),
		),
	)
})

//snippet:end

//snippet:start doc-elements-input-imperative
func NewTextInputDemo() *element.ViewElement {
	var (
		input  *element.TextInputElement
		toggle *element.ButtonElement
		status *element.TextElement
	)

	root := element.View(elemStyles.Column,
		element.View(elemStyles.Row,
			element.TextInput("").
				Style(elemStyles.CompactInput).
				Placeholder("Display name").
				WithAccessibleLabel("Display name").
				Ref(&input),
			element.Button(elemStyles.Button, "Mask").
				Ref(&toggle),
		),
		element.Text(elemStyles.Muted, "Value: (empty)").
			Ref(&status),
	)

	masked := false

	input.OnChange(func(v string) {
		if v == "" {
			status.SetText("Value: (empty)")
			return
		}
		status.SetTextf("Value: %s", v)
	})

	toggle.OnPress(func() {
		masked = !masked
		input.Password(masked)
		if masked {
			toggle.SetText("Show")
		} else {
			toggle.SetText("Mask")
		}
	})

	return root
}

//snippet:end

//snippet:start doc-elements-textarea-reactive
var TextAreaDemo = kitex.FC("TextAreaDemo", func(kitex.NoProps) kitex.Node {
	notes, setNotes := kitex.UseState("First line\nSecond line")
	lines := 0
	if notes() != "" {
		lines = strings.Count(notes(), "\n") + 1
	}

	return gfx.View.Style(elemStyles.Column,
		gfx.TextArea(gfx.TextAreaProps{
			Style:           elemStyles.TextArea,
			Value:           notes(),
			Placeholder:     "Write release notes…",
			AccessibleLabel: "Release notes",
			OnChange:        setNotes,
		}),
		gfx.Text.Style(elemStyles.Muted,
			kitex.Textf("Lines: %d", lines),
		),
	)
})

//snippet:end

//snippet:start doc-elements-textarea-imperative
func NewTextAreaDemo() *element.ViewElement {
	var (
		area   *element.TextAreaElement
		status *element.TextElement
	)

	root := element.View(elemStyles.Column,
		element.TextArea("First line\nSecond line").
			Style(elemStyles.TextArea).
			Placeholder("Write release notes…").
			WithAccessibleLabel("Release notes").
			Ref(&area),
		element.Text(elemStyles.Muted, "Lines: 2").
			Ref(&status),
	)

	area.OnChange(func(v string) {
		lines := 0
		if v != "" {
			lines = strings.Count(v, "\n") + 1
		}
		status.SetTextf("Lines: %d", lines)
	})

	return root
}

//snippet:end

//snippet:start doc-elements-checkbox-reactive
var CheckboxDemo = kitex.FC("CheckboxDemo", func(kitex.NoProps) kitex.Node {
	subscribed, setSubscribed := kitex.UseState(false)
	state := "off"
	if subscribed() {
		state = "on"
	}

	return gfx.View.Style(elemStyles.Column,
		gfx.Label.Style(elemStyles.InlineLabel,
			gfx.Checkbox(gfx.CheckboxProps{
				AccessibleLabel: "Send release notes",
				Checked:         subscribed(),
				OnChange:        setSubscribed,
			}),
			kitex.Text("Send release notes"),
		),
		gfx.Text.Style(elemStyles.Muted,
			kitex.Textf("Release notes: %s", state),
		),
	)
})

//snippet:end

//snippet:start doc-elements-checkbox-imperative
func NewCheckboxDemo() *element.ViewElement {
	var (
		box    *element.CheckboxElement
		status *element.TextElement
	)

	root := element.View(elemStyles.Column,
		element.Label(elemStyles.InlineLabel,
			element.Checkbox(false).
				WithAccessibleLabel("Send release notes").
				Ref(&box),
			"Send release notes",
		),
		element.Text(elemStyles.Muted, "Release notes: off").
			Ref(&status),
	)

	box.OnChange(func(checked bool) {
		if checked {
			status.SetText("Release notes: on")
			return
		}
		status.SetText("Release notes: off")
	})

	return root
}

//snippet:end

//snippet:start doc-elements-radio-reactive
var RadioDemo = kitex.FC("RadioDemo", func(kitex.NoProps) kitex.Node {
	plan, setPlan := kitex.UseState("free")

	return gfx.View.Style(elemStyles.Column,
		gfx.RadioGroup(gfx.RadioGroupProps{
			Style:    elemStyles.RadioGroup,
			Value:    plan(),
			OnChange: setPlan,
		},
			gfx.Label.Style(elemStyles.InlineLabel,
				gfx.Radio(gfx.RadioProps{
					Value:           "free",
					AccessibleLabel: "Free",
				}),
				kitex.Text("Free"),
			),
			gfx.Label.Style(elemStyles.InlineLabel,
				gfx.Radio(gfx.RadioProps{
					Value:           "pro",
					AccessibleLabel: "Pro",
				}),
				kitex.Text("Pro"),
			),
			gfx.Label.Style(elemStyles.InlineLabel,
				gfx.Radio(gfx.RadioProps{
					Value:           "team",
					AccessibleLabel: "Team",
				}),
				kitex.Text("Team"),
			),
		),
		gfx.Text.Style(elemStyles.Muted,
			kitex.Textf("Selected plan: %s", plan()),
		),
	)
})

//snippet:end

//snippet:start doc-elements-radio-imperative
func NewRadioDemo() *element.ViewElement {
	var (
		group  *element.RadioGroupElement
		status *element.TextElement
	)

	root := element.View(elemStyles.Column,
		element.RadioGroup(elemStyles.RadioGroup,
			element.Label(elemStyles.InlineLabel,
				element.Radio("free").
					WithAccessibleLabel("Free"),
				"Free",
			),
			element.Label(elemStyles.InlineLabel,
				element.Radio("pro").
					WithAccessibleLabel("Pro"),
				"Pro",
			),
			element.Label(elemStyles.InlineLabel,
				element.Radio("team").
					WithAccessibleLabel("Team"),
				"Team",
			),
		).SetValue("free").
			Ref(&group),
		element.Text(elemStyles.Muted, "Selected plan: free").
			Ref(&status),
	)

	group.OnChange(func(v string) {
		status.SetTextf("Selected plan: %s", v)
	})

	return root
}

//snippet:end

//snippet:start doc-elements-select-reactive
var SelectDemo = kitex.FC("SelectDemo", func(kitex.NoProps) kitex.Node {
	fruit, setFruit := kitex.UseState("")
	choice := "none"
	if fruit() != "" {
		choice = fruit()
	}

	return gfx.View.Style(elemStyles.Column,
		gfx.Select(gfx.SelectProps{
			ID:              "fruit",
			Value:           fruit(),
			Placeholder:     "Pick a fruit",
			AccessibleLabel: "Fruit",
			OnChange:        setFruit,
		},
			gfx.SelectOption(gfx.SelectOptionProps{
				Value: "apple",
				Label: "Apple",
			}),
			gfx.SelectOption(gfx.SelectOptionProps{
				Value: "pear",
				Label: "Pear",
			}),
			gfx.SelectOption(gfx.SelectOptionProps{
				Value: "fig",
				Label: "Fig",
			}),
			gfx.SelectOption(gfx.SelectOptionProps{
				Value:    "durian",
				Label:    "Durian",
				Disabled: true,
			}),
		),
		gfx.Text.Style(elemStyles.Muted,
			kitex.Textf("Value: %s", choice),
		),
	)
})

//snippet:end

//snippet:start doc-elements-select-imperative
func NewSelectDemo() *element.ViewElement {
	var (
		picker *element.SelectElement
		status *element.TextElement
	)

	root := element.View(elemStyles.Column,
		element.Select(
			element.Option("apple", "Apple"),
			element.Option("pear", "Pear"),
			element.Option("fig", "Fig"),
			element.Option("durian", "Durian").Disabled(true),
		).WithID("fruit").
			WithAccessibleLabel("Fruit").
			SetPlaceholder("Pick a fruit").
			Ref(&picker),
		element.Text(elemStyles.Muted, "Value: none").
			Ref(&status),
	)

	picker.OnChange(func(v string) {
		status.SetTextf("Value: %s", v)
	})

	return root
}

//snippet:end

//snippet:start doc-elements-label-reactive
var LabelDemo = kitex.FC("LabelDemo", func(kitex.NoProps) kitex.Node {
	subscribed, setSubscribed := kitex.UseState(false)
	state := "no"
	if subscribed() {
		state = "yes"
	}

	return gfx.View.Style(elemStyles.Column,
		gfx.Label(gfx.LabelProps{For: "email-field", Style: elemStyles.Label},
			kitex.Text("Email (click to focus)"),
		),
		gfx.TextInput(gfx.TextInputProps{
			ID:              "email-field",
			Style:           elemStyles.Input,
			Placeholder:     "you@example.com",
			AccessibleLabel: "Email",
		}),
		gfx.Label.Style(elemStyles.InlineLabel,
			gfx.Checkbox(gfx.CheckboxProps{
				AccessibleLabel: "Subscribe",
				Checked:         subscribed(),
				OnChange:        setSubscribed,
			}),
			kitex.Text("Subscribe"),
		),
		gfx.Text.Style(elemStyles.Muted,
			kitex.Textf("Subscribed: %s", state),
		),
	)
})

//snippet:end

//snippet:start doc-elements-label-imperative
func NewLabelDemo() *element.ViewElement {
	var (
		sub    *element.CheckboxElement
		status *element.TextElement
	)

	root := element.View(elemStyles.Column,
		element.Label(elemStyles.Label, "Email (click to focus)").
			For("email-field"),
		element.TextInput("").
			WithID("email-field").
			Style(elemStyles.Input).
			Placeholder("you@example.com").
			WithAccessibleLabel("Email"),
		element.Label(elemStyles.InlineLabel,
			element.Checkbox(false).
				WithAccessibleLabel("Subscribe").
				Ref(&sub),
			"Subscribe",
		),
		element.Text(elemStyles.Muted, "Subscribed: no").
			Ref(&status),
	)

	sub.OnChange(func(checked bool) {
		if checked {
			status.SetText("Subscribed: yes")
			return
		}
		status.SetText("Subscribed: no")
	})

	return root
}

//snippet:end

//snippet:start doc-elements-progress-reactive
var ProgressDemo = kitex.FC("ProgressDemo", func(kitex.NoProps) kitex.Node {
	val, setVal := kitex.UseState(float32(40))
	busy, setBusy := kitex.UseState(false)

	modeBtn := "Indeterminate"
	status := fmt.Sprintf("%.0f / 100", val())
	if busy() {
		modeBtn = "Determinate"
		status = "Working…"
	}

	handleStep := func() {
		setBusy(false)
		setVal.Update(func(v float32) float32 {
			if v >= 100 {
				return 0
			}
			return v + 20
		})
	}
	handleToggleMode := func() {
		setBusy.Update(func(v bool) bool { return !v })
	}

	return gfx.View.Style(elemStyles.Column,
		gfx.Progress(gfx.ProgressProps{
			Style:           elemStyles.Progress,
			Value:           val(),
			Max:             100,
			Indeterminate:   busy(),
			AccessibleLabel: "Upload progress",
		}),
		gfx.View.Style(elemStyles.Row,
			gfx.Button(gfx.ButtonProps{
				Style:   elemStyles.Primary,
				OnPress: handleStep,
			}, kitex.Text("+20%")),
			gfx.Button(gfx.ButtonProps{
				Style:   elemStyles.Button,
				OnPress: handleToggleMode,
			}, kitex.Text(modeBtn)),
		),
		gfx.Text.Style(elemStyles.Muted, kitex.Text(status)),
	)
})

//snippet:end

//snippet:start doc-elements-progress-imperative
func NewProgressDemo() *element.ViewElement {
	var (
		bar    *element.ProgressElement
		step   *element.ButtonElement
		mode   *element.ButtonElement
		status *element.TextElement
	)

	root := element.View(elemStyles.Column,
		element.Progress(40).
			SetMax(100).
			Style(elemStyles.Progress).
			WithAccessibleLabel("Upload progress").
			Ref(&bar),
		element.View(elemStyles.Row,
			element.Button(elemStyles.Primary, "+20%").
				Ref(&step),
			element.Button(elemStyles.Button, "Indeterminate").
				Ref(&mode),
		),
		element.Text(elemStyles.Muted, "40 / 100").
			Ref(&status),
	)

	step.OnPress(func() {
		next := bar.Value() + 20
		if next > 100 {
			next = 0
		}
		bar.SetValue(next)
		mode.SetText("Indeterminate")
		status.SetTextf("%.0f / 100", next)
	})

	mode.OnPress(func() {
		busy := !bar.Indeterminate()
		bar.SetIndeterminate(busy)
		if busy {
			mode.SetText("Determinate")
			status.SetText("Working…")
			return
		}
		mode.SetText("Indeterminate")
		status.SetTextf("%.0f / 100", bar.Value())
	})

	return root
}

//snippet:end

//snippet:start doc-elements-image-reactive
var ImageDemo = kitex.FC("ImageDemo", func(kitex.NoProps) kitex.Node {
	warm, setWarm := kitex.UseState(false)
	src := kitex.UseMemo(func() *image.RGBA {
		img := image.NewRGBA(image.Rect(0, 0, 72, 72))
		for y := range 72 {
			for x := range 72 {
				if warm() {
					img.SetRGBA(x, y, color.RGBA{
						R: uint8(180 + x),
						G: uint8(90 + y*2),
						B: 48,
						A: 255,
					})
				} else {
					img.SetRGBA(x, y, color.RGBA{
						R: uint8(17 + x),
						G: uint8(111 + y),
						B: uint8(115 + x),
						A: 255,
					})
				}
			}
		}
		return img
	}, warm())

	tone := "Teal 72×72 RGBA"
	if warm() {
		tone = "Amber 72×72 RGBA"
	}

	handleSwap := func() {
		setWarm.Update(func(v bool) bool { return !v })
	}

	return gfx.View.Style(elemStyles.MediaRow,
		gfx.Image(gfx.ImageProps{
			Source:          src,
			Style:           elemStyles.ImageFrame,
			AccessibleLabel: tone,
		}),
		gfx.View.Style(elemStyles.Column,
			gfx.Text.Style(elemStyles.Muted, kitex.Text(tone)),
			gfx.Button(gfx.ButtonProps{
				Style:   elemStyles.Button,
				OnPress: handleSwap,
			}, kitex.Text("Swap palette")),
		),
	)
})

//snippet:end

//snippet:start doc-elements-image-imperative
func NewImageDemo() *element.ViewElement {
	makeSwatch := func(warm bool) *image.RGBA {
		img := image.NewRGBA(image.Rect(0, 0, 72, 72))
		for y := range 72 {
			for x := range 72 {
				if warm {
					img.SetRGBA(x, y, color.RGBA{
						R: uint8(180 + x),
						G: uint8(90 + y*2),
						B: 48,
						A: 255,
					})
				} else {
					img.SetRGBA(x, y, color.RGBA{
						R: uint8(17 + x),
						G: uint8(111 + y),
						B: uint8(115 + x),
						A: 255,
					})
				}
			}
		}
		return img
	}

	teal := makeSwatch(false)
	amber := makeSwatch(true)

	var (
		pic    *element.ImageElement
		label  *element.TextElement
		toggle *element.ButtonElement
	)

	root := element.View(elemStyles.MediaRow,
		element.Image(teal).
			Style(elemStyles.ImageFrame).
			WithAccessibleLabel("Teal 72×72 RGBA").
			Ref(&pic),
		element.View(elemStyles.Column,
			element.Text(elemStyles.Muted, "Teal 72×72 RGBA").
				Ref(&label),
			element.Button(elemStyles.Button, "Swap palette").
				Ref(&toggle),
		),
	)

	warm := false

	toggle.OnPress(func() {
		warm = !warm
		if warm {
			pic.SetImage(amber)
			label.SetText("Amber 72×72 RGBA")
			return
		}
		pic.SetImage(teal)
		label.SetText("Teal 72×72 RGBA")
	})

	return root
}

//snippet:end

//snippet:start doc-elements-lists-reactive
var ListsDemo = kitex.FC("ListsDemo", func(kitex.NoProps) kitex.Node {
	return gfx.View.Style(elemStyles.Column,
		gfx.View.Style(elemStyles.Columns,
			gfx.View(gfx.ViewProps{},
				gfx.View.Style(elemStyles.Heading,
					kitex.Text("Tasks"),
				),
				gfx.UL(gfx.ULProps{},
					gfx.LI(gfx.LIProps{}, kitex.Text("Draft outline")),
					gfx.LI(gfx.LIProps{}, kitex.Text("Add demos")),
				),
			),
			gfx.View(gfx.ViewProps{},
				gfx.View.Style(elemStyles.Heading,
					kitex.Text("Steps"),
				),
				gfx.OL(gfx.OLProps{},
					gfx.LI(gfx.LIProps{}, kitex.Text("Build")),
					gfx.LI(gfx.LIProps{}, kitex.Text("Verify")),
				),
			),
		),
		gfx.Text(gfx.TextProps{},
			kitex.Text("Use "),
			gfx.Span.Style(elemStyles.Accent, kitex.Text("UL")),
			kitex.Text(" for bullets,"),
			gfx.Br(gfx.BrProps{}),
			kitex.Text("and "),
			gfx.Span.Style(elemStyles.Accent, kitex.Text("OL")),
			kitex.Text(" for ordered steps."),
		),
	)
})

//snippet:end

//snippet:start doc-elements-lists-imperative
func NewListsDemo() *element.ViewElement {
	return element.View(elemStyles.Column,
		element.View(elemStyles.Columns,
			element.View(
				element.View(elemStyles.Heading, "Tasks"),
				element.UL(
					element.LI("Draft outline"),
					element.LI("Add demos"),
				),
			),
			element.View(
				element.View(elemStyles.Heading, "Steps"),
				element.OL(
					element.LI("Build"),
					element.LI("Verify"),
				),
			),
		),
		element.Text(
			"Use ",
			element.Span(elemStyles.Accent, "UL"),
			" for bullets,",
			element.Br(),
			"and ",
			element.Span(elemStyles.Accent, "OL"),
			" for ordered steps.",
		),
	)
}

//snippet:end

//snippet:start doc-elements-table-reactive
var TableDemo = kitex.FC("TableDemo", func(kitex.NoProps) kitex.Node {
	return gfx.Table(gfx.TableProps{Style: style.S().BorderCollapse(style.BorderCollapse)},
		gfx.THead(gfx.TableGroupProps{},
			gfx.TR(gfx.TableRowProps{},
				gfx.TH.Style(elemStyles.TH,
					kitex.Text("Item"),
				),
				gfx.TH.Style(elemStyles.TH,
					kitex.Text("Qty"),
				),
			),
		),
		gfx.TBody(gfx.TableGroupProps{},
			gfx.TR(gfx.TableRowProps{},
				gfx.TD.Style(elemStyles.TD,
					kitex.Text("Pears"),
				),
				gfx.TD.Style(elemStyles.TD,
					kitex.Text("3"),
				),
			),
			gfx.TR(gfx.TableRowProps{},
				gfx.TD.Style(elemStyles.TD,
					kitex.Text("Apples"),
				),
				gfx.TD.Style(elemStyles.TD,
					kitex.Text("5"),
				),
			),
			gfx.TR(gfx.TableRowProps{},
				gfx.TD(gfx.TableCellProps{Style: elemStyles.TD, ColSpan: 2},
					kitex.Text("Fresh today"),
				),
			),
		),
	)
})

//snippet:end

//snippet:start doc-elements-table-imperative
func NewTableDemo() *element.TableElement {
	return element.Table(
		element.THead(
			element.TR(
				element.TH(elemStyles.TH, "Item"),
				element.TH(elemStyles.TH, "Qty"),
			),
		),
		element.TBody(
			element.TR(
				element.TD(elemStyles.TD, "Pears"),
				element.TD(elemStyles.TD, "3"),
			),
			element.TR(
				element.TD(elemStyles.TD, "Apples"),
				element.TD(elemStyles.TD, "5"),
			),
			element.TR(
				element.TD(elemStyles.TD, "Fresh today").SetColSpan(2),
			),
		),
	).Style(style.S().BorderCollapse(style.BorderCollapse))
}

//snippet:end

//snippet:start doc-elements-overlay-reactive
var OverlayDemo = kitex.FC("OverlayDemo", func(kitex.NoProps) kitex.Node {
	open, setOpen := kitex.UseState(false)
	btnRef := kitex.UseRef[*element.ButtonElement](nil)

	handleToggle := func() {
		setOpen.Update(func(v bool) bool { return !v })
	}

	return gfx.View.Style(elemStyles.Column,
		gfx.Button(gfx.ButtonProps{
			Ref:     btnRef,
			Style:   elemStyles.Primary,
			OnPress: handleToggle,
		}, kitex.Text("Info")),
		gfx.Text.Style(elemStyles.Muted,
			kitex.Text("Click Info to toggle the overlay."),
		),
		kitex.If(open(), func() kitex.Node {
			return gfx.Overlay(gfx.OverlayProps{
				Style: elemStyles.Popover,
				Config: element.OverlayConfig{
					Anchor:    btnRef.Current,
					Placement: geom.PlacementBottom,
					Flip:      true,
				},
			}, gfx.Text(gfx.TextProps{},
				kitex.Text("Anchored below the button."),
			))
		}),
	)
})

//snippet:end

//snippet:start doc-elements-overlay-imperative
func NewOverlayDemo() *element.ViewElement {
	var btn *element.ButtonElement

	root := element.View(elemStyles.Column,
		element.Button(elemStyles.Primary, "Info").
			Ref(&btn),
		element.Text(elemStyles.Muted, "Click Info to toggle the overlay."),
	)

	tip := element.Overlay(elemStyles.Popover,
		element.Text("Anchored below the button."),
	).SetConfig(element.OverlayConfig{
		Anchor:    btn,
		Placement: geom.PlacementBottom,
		Flip:      true,
	})

	btn.OnPress(func() {
		if tip.IsConnected() {
			root.RemoveChild(tip)
			return
		}
		root.AddChild(tip)
	})

	return root
}

//snippet:end

//snippet:start doc-elements-dialog-reactive
var DialogDemo = kitex.FC("DialogDemo", func(kitex.NoProps) kitex.Node {
	open, setOpen := kitex.UseState(false)
	status, setStatus := kitex.UseState("Draft active")

	handleOpen := func() { setOpen(true) }
	handleKeep := func() {
		setOpen(false)
		setStatus("Kept draft")
	}
	handleDiscard := func() {
		setOpen(false)
		setStatus("Changes discarded")
	}

	return gfx.View.Style(elemStyles.Column,
		gfx.Button(gfx.ButtonProps{
			Style:   elemStyles.Primary,
			OnPress: handleOpen,
		}, kitex.Text("Discard…")),
		gfx.Text.Style(elemStyles.Muted, kitex.Text(status())),
		kitex.If(open(), func() kitex.Node {
			return gfx.Dialog(gfx.DialogProps{OnCancel: handleKeep},
				gfx.View.Style(elemStyles.DialogCard,
					gfx.Text(gfx.TextProps{},
						kitex.Text("Discard changes?"),
					),
					gfx.View.Style(elemStyles.Row,
						gfx.Button(gfx.ButtonProps{
							Style:   elemStyles.Primary,
							OnPress: handleDiscard,
						}, kitex.Text("Discard")),
						gfx.Button(gfx.ButtonProps{
							Style:   elemStyles.Button,
							OnPress: handleKeep,
						}, kitex.Text("Keep")),
					),
				),
			)
		}),
	)
})

//snippet:end

//snippet:start doc-elements-dialog-imperative
func NewDialogDemo() *element.ViewElement {
	var (
		open    *element.ButtonElement
		discard *element.ButtonElement
		keep    *element.ButtonElement
		status  *element.TextElement
	)

	root := element.View(elemStyles.Column,
		element.Button(elemStyles.Primary, "Discard…").
			Ref(&open),
		element.Text(elemStyles.Muted, "Draft active").
			Ref(&status),
	)

	dialog := element.Dialog(
		element.View(elemStyles.DialogCard,
			element.Text("Discard changes?"),
			element.View(elemStyles.Row,
				element.Button(elemStyles.Primary, "Discard").
					Ref(&discard),
				element.Button(elemStyles.Button, "Keep").
					Ref(&keep),
			),
		),
	)

	cancel := func() {
		root.RemoveChild(dialog)
		status.SetText("Kept draft")
	}

	open.OnPress(func() {
		root.AddChild(dialog)
	})

	discard.OnPress(func() {
		root.RemoveChild(dialog)
		status.SetText("Changes discarded")
	})

	keep.OnPress(cancel)

	dialog.OnCancel(cancel)

	return root
}

//snippet:end
