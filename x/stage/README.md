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
func main() {
	stg := stage.New()
	stg.GlobalSelect("Theme", []string{"Light", "Dark"}, "Dark")

	stg.Register("Button", []stage.Scene{
		{Name: "Default", Render: buttonScene},
	})

	termstage.Run(stg)
}

func buttonScene(c *stage.Context) kitex.Node {
	text := c.Text("Label", "Click Me")
	disabled := c.Bool("Disabled", false)

	return term.Button(term.ButtonProps{Disabled: disabled},
		kitex.Text(text),
	)
}
```

## Examples

- [`examples/term/stage`](../../examples/term/stage/): scenes, controls, global controls and decorators (`go run ./examples/term/stage`).

## Learn more

- [Stage guide](../../docs/ecosystem/stage.md)
- [Ecosystem overview](../../docs/ecosystem/index.md)

## Hotkeys

- **Up / Down Arrow**: Select and switch between different scenes in the sidebar.
- **Tab**: Cycle focus to input fields inside the controls panel.
- **Ctrl+C**: Quit Stage.
- **F12**: Toggles the web-inspector devtools browser dashboard.
