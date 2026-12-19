---
apiVersion: warp/v1alpha1
kind: Skill
metadata:
  name: kite-testing
  description: Test Kite DOM state, headless terminal and GFX runtimes, and Kitex components.
  displayName: Kite Testing
---

# Testing Kite

Choose the smallest layer that can observe the behavior. Use Go's `testing` package.
Run focused tests with `GOFLAGS=-modcacherw go test -timeout 60s ./path/to/package`.

## Public DOM and events

Use `core/dom/domtest` with either port. Both runtime environments embed `domtest.Queries`.
Search public nodes, never private UA children. Use `domtest.Within(node)` for a subtree.

- `env.GetNodeByID(id)` returns nil on a miss. `domtest.ByID[dom.Element](t, env, id)`
  requires a match of the specified type before you use it.
- `env.QueryByText(text)` is optional. `env.GetByText(t, text)` requires a match.
  `QueryAllByText` and `GetAllByText` return multiple matches. Text queries prefer
  deepest elements and rank exact trimmed matches ahead of partial matches.
- `env.FindByText(ctx, text)` flushes and retries. Supply a bounded context and check
  the error. Use the `ByTextMatch` variants with a compiled regular expression.
- `domtest.Expect(t, node)` stops on nil. Other mismatches report errors and continue.
  Check ID, class, text content, child count, children text, checked or disabled state,
  value, and focus (`ToBeFocused`, `ToNotBeFocused`). Use `ToHaveValueContaining` for
  a substring instead of exact `ToHaveValue` equality. State checks read the
  capabilities of the node given to the assertion. Use an explicit fatal check before
  dependent operations.

Attach listeners before the action. Use `domtest.ExpectEvent(t, target, kind).ToFireWhen(action)`
for one action or record a sequence until cleanup:

```go
spy := domtest.SpyEvents(t, target, kind)
action()
env.Flush()
spy.AssertFiredCount(1)
```

Use `domtest.Eventually(t, predicate, timeout)` instead of sleeping. Flush inside the
predicate if the change depends on a frame.

## Imperative runtime tests

Use `term/termtest` with `term/element` for terminal cells and input. Configure the
viewport and backend capabilities with `termtest.Config`; defaults are 80×24 cells.

```go
env := termtest.New(t, termtest.Config{Width: 32, Height: 4})
label := element.Box("Ready")
env.Mount(label)
env.Flush()
domtest.Expect(t, label).ToHaveTextContent("Ready")
termtest.ExpectScreen(t, env).ToContainText("Ready")
```

Prefer `screen, user := env.Screen(), env.User()` in both ports and UI harnesses.
Query by `screen.GetByRole(dom.RoleButton, "Save")`, then label, text or ID. Scope
with `screen.Within(el)`. Use `Query` for optional results, `Find` with a context
for eventual matches, and `All` for multiple results. Check absence with
`domtest.ExpectNone(t, node)`. `ToHaveTextContent` matches a substring; use
`ToHaveExactTextContent` for equality. Check connection, geometry and names with
`ToBeInTheDocument`, `ToBeVisible` and `ToHaveAccessibleName`.

`user.Click(el)`, `DoubleClick`, `ContextClick`, `Hover`, `Type(el, text)`,
`Keyboard("{Ctrl>}a{/Ctrl}")` and `Tab` settle without an extra flush. Use `TryClick`
for expected errors. Reserve raw coordinates for positional tests. Click menu items
through `env.ContextMenu()` or `env.AppMenu()`; only native projections skip hit-testing.
Use `env.PaintOf(el).Background` or `env.Canvas().Background`, not rectangle indices.
For live GFX tests call `fp.EnablePopupWindows()` before opening and use
`fp.Harness(win)` for queries and actions on the owning loop. `fp.WaitForIdle()`
settles immediate work after external changes. Production loops never wait.

`termtest.New` and `Bind` with a nil app install a single-format memory clipboard. Seed
and inspect it with `env.MemoryClipboard()`; `Config.Clipboard` or an existing app wins.

Flush after setup before inspecting output. Use `termtest.Expect` for layout and scroll,
`termtest.ExpectCursor` for a local caret, `env.DumpText()` for diagnostics and
`env.MatchGolden(t, name)` for stable snapshots. Review golden diffs before accepting.

Use `gfx/gfxtest` and `gfx/element` for a window in logical pixels. `gfxtest.New`
steps the document on the test goroutine, so direct DOM access is valid there:

```go
env := gfxtest.New(t, gfxtest.Config{
    Headless: gfxtest.WindowConfig{Width: 320, Height: 120, ScaleFactor: 2},
})
field := element.TextInput("")
env.Window.Body().AppendChild(field)
env.Flush()
field.Focus()
env.Play("notes", "<Backspace>")
domtest.Expect(t, field).ToHaveValue("note").ToBeFocused()
```

Stepped GFX windows install an all-format memory clipboard. Seed and inspect it with
`env.Window.Clipboard()` (a `*clipboard.Memory`: `Seed`, `Item`, `Calls`, `Fail`);
supply `WindowConfig.Clipboard` to override it or `NoClipboard` to simulate an
unavailable provider.

GFX input helpers flush automatically. Inspect `env.LastScene()` for drawing commands,
`env.Definitions()` for texture data, and `env.DumpSVG()` for visual diagnostics.
Use `gfxtest.NewTrayPanel(t, cfg)` for a hidden panel or `gfxtest.NewDriver()` and
`gfxtest.NewApp` for multiple surfaces; `NewApp` shares one memory clipboard across
them (`driver.Clipboard()`) unless `AppConfig.Clipboard` is set. In live apps, direct
DOM access requires a posted task on the owning loop.

## Kitex

Use `kitex/kitextest` for hooks, effects and context without a port. For real input or
painting, import the chosen port's `ui/uitest` package and pass its runtime config:

```go
h := uitest.Render(t, kitex.Text("Ready"), termtest.Config{})
h.ExpectScreen().ToContainText("Ready")
h.Rerender(kitex.Text("Done"))
h.ExpectScreen().ToContainText("Done")
```

The terminal harness exposes `h.Env` and flushes after `h.Type` and `h.Play`.
For GFX, `h := uitest.Render(t, node, gfxtest.Config{})` embeds the environment.
If setup must precede rendering, use `h := uitest.Mount(t, env, node)` on an existing
GFX window. Both ports flush the initial render and register automatic unmount.
Use `h.Rerender(next)` to preserve the root, `h.Flush()` after external changes,
and `h.Unmount()` to test teardown.

## References

- [Testing layers](../../docs/architecture/kitex-and-tooling.md)
- [Terminal testing](../../docs/term/testing.md)
- [GFX testing](../../docs/gfx/testing.md)
