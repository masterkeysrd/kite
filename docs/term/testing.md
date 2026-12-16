---
title: Headless testing
description: Test logical state, rendered cells, and input without a terminal emulator.
platforms: [Terminal]
---

> Testing a GFX app? See [Testing GFX apps](../gfx/testing.md) for `gfxtest`.

Use `term/termtest` for imperative elements. The default viewport is 80×24 cells.
Set `Width`, `Height` and `Caps` in `termtest.Config` to model another terminal.
Mount the tree and flush before reading geometry or screen contents. A value can
exist in the DOM yet be clipped off screen, so check the two separately:

```go
func TestGreeting(t *testing.T) {
    env := termtest.New(t, termtest.Config{Width: 24, Height: 4})
    label := element.Box("Ready")
    env.Mount(label)
    env.Flush()

    domtest.Expect(t, label).ToHaveTextContent("Ready")
    termtest.ExpectScreen(t, env).ToContainText("Ready")
}
```

`core/dom/domtest` supplies both ports' queries and assertions. `env.QueryByText("Ready")`
returns nil on a miss; `env.GetByText(t, "Ready")` stops the test instead.
`env.FindByText(ctx, "Ready")` flushes and retries until a match or cancellation.
Use `domtest.Within(label)` to search just that subtree. `domtest.Expect` stops
immediately on a nil node and reports mismatches without stopping the chain.
Use `termtest.Expect` for terminal layout and `termtest.ExpectCursor` for a local caret.

## Drive input

Focus a control before calling `env.Type("hello")`. Use `env.Play("<Tab>", "<Enter>")`
for key sequences or `env.Click(x, y)` for a mouse interaction in cells. Flush again
before assertions. Attach `domtest.SpyEvents(t, target, eventType)` **before** sending
input, then use `AssertFiredCount` to distinguish one activation from two. For
asynchronous work, use `domtest.Eventually(t, predicate, timeout)` instead of sleeping.

## Diagnose visual regressions

`env.MatchGolden(t, "greeting")` compares the frame with `testdata/greeting.golden`,
creating it if absent. For a deliberate change, run the specific test with
`go test -timeout 30s -run '^TestGreeting$' -update` in its package and inspect the
snapshot diff. `DumpText()` gives a plain grid, `DumpANSI()` preserves terminal styling,
and `DumpHTML()` produces a browser-viewable representation.

## Render a Kitex component

Use `term/ui/uitest` for a Kitex tree backed by a terminal:

```go
h := uitest.Render(t, kitex.Text("Ready"), termtest.Config{})
termtest.ExpectScreen(t, h.Env).ToContainText("Ready")
h.Rerender(kitex.Text("Done"))
h.ExpectScreen().ToContainText("Done")
```

`Render` flushes the first frame and registers cleanup. `Rerender` keeps the root;
`Unmount` removes the tree early. Use `h.Flush()` after changes outside the input
helpers. For hooks or effects that need no terminal, use `kitex/kitextest` instead.
