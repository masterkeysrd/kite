# element

Package `element` builds GFX widget trees from DOM elements. Each constructor wraps a `core/dom` element with default styles, a declarative variadic API and fluent modifiers. Keep a reference to a widget to update it directly: an event handler can change a field without rebuilding the view that contains it. The terminal port has the same shape in [`term/element`](../../term/element/); Kitex components reach these widgets through the tags in [`gfx`](../).

## Declarative API

Constructors such as `View` and `Button` take `...any` children. Strings become text nodes, slices are flattened, and a `style.Style` argument is merged into the element's style, so a tree reads like markup with its CSS next to it.

```go
package main

import (
	"context"
	"log"

	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
)

// NotebookStyle holds the styles of Notebook.
type NotebookStyle struct {
	Page style.Style
}

var notebookStyle = NotebookStyle{
	Page: style.S().Padding(16),
}

// Notebook builds a title field with a button that clears it.
func Notebook() *element.ViewElement {
	s := notebookStyle
	var (
		field *element.TextInputElement
		reset *element.ButtonElement
	)

	root := element.View(s.Page,
		element.TextInput("Field notes").
			WithAccessibleLabel("Notebook title").
			Ref(&field),
		element.Button("Reset").Ref(&reset),
	)

	reset.OnPress(func() {
		field.SetValue("")
		field.Focus()
	})

	return root
}

func main() {
	cfg := gfx.WindowConfig{Title: "Notebook", Width: 400, Height: 160}
	err := gfx.Run(context.Background(), cfg, func(w *gfx.WindowHandle) {
		w.Engine().Mount(Notebook())
	})
	if err != nil {
		log.Fatal(err)
	}
}
```

Declare the refs you need in one `var` block, build the whole tree in one expression with `.Ref(&x)`, then attach handlers to the refs. Use the `New` constructors, such as `NewView` and `NewButton`, when creating widgets in a specific document.

## Available elements

| Constructors | Description |
| --- | --- |
| `View`, `Span`, `Text`, `Br`, `Label` | Containers, inline text and form labels. |
| `Button`, `TextInput`, `TextArea`, `Checkbox`, `Radio`, `RadioGroup`, `Select`, `Option` | Interactive controls with focus, keyboard and accessibility support. |
| `UL`, `OL`, `LI` | Lists with markers. |
| `Table`, `THead`, `TBody`, `TFoot`, `TR`, `TH`, `TD` | Tables. |
| `Image`, `Progress` | Raster images and progress bars. |
| `Overlay`, `Dialog` | Anchored popups and modal dialogs. |

## Learn more

- [GFX elements guide](../../docs/gfx/elements.md)
- [GFX quickstart](../../docs/getting-started/gfx.md)
- [Live demos](https://masterkeysrd.github.io/kite/) and the [component gallery example](../../examples/gfx/widgets/)
