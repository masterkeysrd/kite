---
apiVersion: warp/v1alpha1
kind: Rule
metadata:
  name: ui-authoring
  description: How app and example code built on Kite is laid out and written
spec:
  triggers:
    globs:
      - "examples/**"
      - "wind/**"
      - "flight/**"
      - "form/**"
      - "x/stage/**"
      - "website/wasm/**"
    useWhen: Writing or reviewing UI code that uses Kite (Kitex components or imperative trees)
---
Background and examples: `docs/getting-started/code-style.md`.

**Order:** styles → structure → behavior, then helpers. Files read top-down: for each component
its `<Component>Style` type and value, its props, the component, then the components it uses;
data helpers last.

**Styles**
- One `<Component>Style` struct per component. Its slots are named by role (`Label`, `Done`), not
  by look. The default value is an unexported var (`taskRowStyle`), aliased `s :=` at the top.
- Reusable components take a plain `Style style.Style` prop, like any element, merged into the
  root slot (`s.Row.Merge(p.Style)`). The `<Component>Style` struct is never exposed for overrides.
- Visual states are separate slots chosen in the component. Hover, focus and dark mode go
  through pseudo-states and `Media`, not Go state. Tokens are shared vars, never repeated
  literals.

**Kitex**
- Body order: style alias, hooks, derived values, handlers, one `return` with the whole tree.
- Control flow in the tree: `kitex.If`, `IfElse`/`IfElseFn`, `Map`, `Fragment`. No nil-node
  variables, `append` loops, or spread child slices.
- Anything returning `kitex.Node` is a `kitex.FC`, not a `render*` function. Helpers return data.
- State is immutable: clone, change, set.
- Handlers (named or inline) never go on one line: the body gets its own lines, with a blank line
  between handlers. No `x := func() { call() }` columns, no `func() { a; b }`.
- The props literal opens on the constructor line (`ui.Box(ui.BoxProps{...},`). If it's too
  long, break inside the braces one field per line; never put props on their own line. Children
  always go on their own lines below, even a single `kitex.Text`.
- When the only prop is the style, use the tag shortcut `ui.Box.Style(s.Card, ...)` in both
  ports, never `ui.Box(ui.BoxProps{Style: s.Card}, ...)`.
- No logic in props: props reference values and named handlers. The only inline funcs in a tree
  are `kitex.Map` / `kitex.If` render closures.
- Small components: split when the `return` exceeds a screen, the style struct mixes unrelated
  parts, or a subtree has its own state/handlers. A parent reads like an outline of children.
- State lives in the lowest component that uses it; parents pass data down and `On*` callbacks up.
  State resets on unmount, so state that must survive a `kitex.If` toggle stays one level up.
- List items are components that receive the named handler and call it with their own data.

**Imperative**
- Refs in one `var` block, then the whole tree in one expression with `.Ref(&x)`, then handlers
  on the refs (`OnPress`, `OnEvent`). Update through refs; don't rebuild subtrees.
- Document listeners go in `OnConnect` and are cancelled in `OnDisconnect`. Return the concrete
  element type, except example `App` entry points, which return `dom.Element` or `kitex.Node`
  (the website demo generator requires it).

**Mixing:** one style per component. Kitex touches host elements only via `UseRef` + `Ref` in
`UseLayoutEffect`. Imperative trees host Kitex via `ui.CreateRoot(el)` in both ports.
Unmount roots on app-owned elements. The engine or window unmounts its body root.
