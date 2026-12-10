# element

Package `element` is terminal-only by design: it provides the Terminal port's high-level logical DOM components (the GFX port has its own in [`gfx/element`](../../gfx/element/)). These components wrap base `dom.Element` and `dom.TextNode` implementations to provide default styles, a declarative API, and fluent builder-style modifiers.

```go
ui := element.Box(
    element.Box("Header").Style(headerStyle),
    element.UL(
        element.LI("First Item"),
        element.LI("Second Item"),
    ),
)
```

Constructors take variadic `...any` children. Strings become text elements, and slices are flattened. Fluent modifiers (`SetID`, `WithClass`, `Style`, `OnEvent`, `CursorNavigable`) return the element for chaining.

## Available elements

| Function | Tag Name | Description |
|----------|----------|-------------|
| `Box` | `box` | A generic container (similar to `<div>`). |
| `Span` | `span` | An inline container (similar to `<span>`). |
| `Text` | `#text` | A leaf node containing text. |
| `Button` | `button` | A clickable button with centered content and interactive states. |
| `Form` | `form` | A container component that gathers child `FormControl` values and manages implicit submission mechanics. |
| `Input` | `input` | A single-line text input field. |
| `TextArea` | `textarea` | A multi-line scrollable text editor. |
| `Select` | `select` | A dropdown selection component with overlay. |
| `Option` | `option` | A data element for Select options. |
| `Checkbox` | `checkbox` | A toggleable checkbox with UA glyphs. |
| `RadioGroup`| `radiogroup`| A container that manages a set of Radio buttons. |
| `Radio` | `radio` | A single radio button within a group. |
| `UL` | `ul` | An unordered list with markers. |
| `OL` | `ol` | An ordered list with numbers. |
| `LI` | `li` | A list item. |
| `Table` | `table` | A table container. |
| `TR` | `tr` | A table row. |
| `TD` | `td` | A table cell. |
| `Overlay` | `overlay` | An anchored overlay with smart flipping. |
| `Dialog` | `dialog` | A full-screen modal container. |

## Implicit adoption

Elements created via functional constructors are initially owned by a global "orphan" document. Mounting the root with `eng.Mount(root)` recursively adopts the whole tree into the engine's document, so no document reference is passed through constructors.

## Examples

- [`examples/term/widgets`](../../examples/term/widgets/): the component gallery (`go run ./examples/term/widgets`).
- [`examples/term/layout`](../../examples/term/layout/): lists, tables, Flexbox and Grid.
- [`examples/term/text`](../../examples/term/text/): inputs, text areas and caret navigation.

## Learn more

- [Terminal elements guide](../../docs/term/elements.md)
- [Terminal styling](../../docs/term/styling.md)
- [Core concepts](../../docs/getting-started/concepts.md)
