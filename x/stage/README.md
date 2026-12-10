# Kitex Stage

The `stage` package provides an interactive component development playground and sandbox for Kitex applications. It allows you to build, test, and preview components in complete isolation without running your main application.

Stage is split by port. This package is port-neutral: it stores component scenes, controls, decorators and the scene context, and registering them starts no UI. A port-specific viewer renders a `Stage`; today that is [`x/stage/term`](term/) for the Terminal port, so the sample below writes its scenes with `term` tags. A scene is an ordinary Kitex component, so the same scenes can be written with `gfx` tags once a GFX viewer is available.

## Features

- 🎭 **Isolated Scenes**: Register components with different mock scenarios (e.g. Primary, Secondary, Disabled).
- 🛠️ **Dynamic Controls**: Add interactive knobs (`c.Text()`, `c.Bool()`, `c.Select()`, `c.Int()`) to tweak properties and styles in real-time.
- 🌍 **Global Controls**: Register toolbar controls (e.g. Theme, Locale) that affect all components and persist across scene selections.
- 🎨 **Context-Aware Decorators**: Inject global providers (like Theme contexts) or layout wrappers around all scenes, driven by active global settings.
- 📋 **Event Action Log**: Capture and view component actions and callback events locally.
- ⌨️ **Keyboard Navigation**: Use global hotkeys to switch scenes without leaving the keyboard.
- 🔍 **Devtools Integration**: Integrates directly with standard Kite web-inspector devtools (`devtools.Install`) for layout and DOM inspections.

## Usage

Create a standalone playground command file (e.g., `cmd/stage/main.go`) and run it with the terminal viewer:

```go
package main

import (
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/x/stage"
	termstage "github.com/masterkeysrd/kite/x/stage/term"
)

func main() {
	stg := stage.New()

	// 1. Register global controls (toolbar controls)
	stg.GlobalSelect("Theme", []string{"Light", "Dark"}, "Dark")
	stg.GlobalBool("Show Border", true)

	// 2. Wrap all scenes with a context-aware decorator
	stg.WithContextDecorator(framed)

	// 3. Register components and scenes
	stg.Register("Button", []stage.Scene{
		{Name: "Default", Render: buttonScene},
	})
	stg.Register("Counter", []stage.Scene{
		{Name: "Basic", Render: counterScene},
	})

	termstage.Run(stg)
}

// framed wraps a scene in a box driven by the global controls.
func framed(c *stage.Context, node kitex.Node) kitex.Node {
	theme := c.GlobalString("Theme", "Dark")
	showBorder := c.GlobalBool("Show Border", true)

	bgColor := style.Hex("#111827")
	if theme == "Light" {
		bgColor = style.Hex("#f3f4f6")
	}

	border := style.SingleBorder().Color(style.Hex("#4f46e5"))
	frame := style.S().
		Padding(2).
		Background(bgColor).
		When(showBorder, style.S().Border(border))

	return term.Box.Style(frame, node)
}

func buttonScene(c *stage.Context) kitex.Node {
	text := c.Text("Label", "Click Me")
	disabled := c.Bool("Disabled", false)

	click := func() {
		c.Log("Button clicked!")
	}

	return term.Button(term.ButtonProps{
		Disabled: disabled,
		OnPress:  click,
	},
		kitex.Text(text),
	)
}

func counterScene(c *stage.Context) kitex.Node {
	// Integer controls render as steppers (+ / -) in the panel
	count := c.Int("Limit", 10)

	return term.Box(term.BoxProps{},
		kitex.Textf("Limit: %d", count),
	)
}
```

Then run it in your terminal:
```bash
go run cmd/stage/main.go
```

See the [Stage guide](../../docs/ecosystem/stage.md) for more.

## Hotkeys

- **Up / Down Arrow**: Select and switch between different scenes in the sidebar.
- **Tab**: Cycle focus to input fields inside the controls panel.
- **Ctrl+C**: Quit Stage.
- **F12**: Toggles the web-inspector devtools browser dashboard.
