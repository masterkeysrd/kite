---
title: Headless testing
description: Test logical state, rendered cells, and input without a terminal emulator.
platforms: [Terminal]
---

> Testing a GFX app? See [Testing GFX apps](../gfx/testing.md) for `gfxtest`.

Choose a fixed viewport with `termtest.New`, mount the tree, then `Flush` before reading geometry or screen contents. Assert logical state with `Expect` and painted output with `ExpectScreen`: a value can exist in the DOM yet be clipped off screen.

```go
func TestGreeting(t *testing.T) {
    env := termtest.New(t, 24, 4)
    label := element.Box("Ready")

    env.Mount(label)
    env.Flush()

    termtest.Expect(t, label).ToHaveTextContent("Ready")
    termtest.ExpectScreen(t, env).ToContainText("Ready")
}
```

## Drive input

Focus a control before calling `env.Type("hello")`. Use `env.Play("<Tab>", "<Enter>")` for key sequences, or `env.Click(x, y)` for a mouse interaction in terminal cells. Flush again before assertions. Attach `termtest.SpyEvents(t, target, eventType)` **before** sending input, then use `AssertFiredCount` to distinguish one activation from two. For asynchronous work, use `termtest.Eventually(t, predicate, timeout)` rather than sleeping for a fixed delay.

## Diagnose visual regressions

`env.MatchGolden(t, "greeting")` compares the frame with `testdata/greeting.golden`, creating it if absent. For a deliberate change, run the specific test with `go test -timeout 30s -run '^TestGreeting$' -update` in its package and inspect the snapshot diff. `DumpText()` gives a plain grid, `DumpANSI()` preserves terminal styling, and `DumpHTML()` produces a browser-viewable representation.

For Kitex components use `kitex/kitextest` instead of setting up a root yourself:

```go
harness := termtest.Render(t, kitex.Text("Ready"))
termtest.ExpectScreen(t, harness.Env).ToContainText("Ready")
```

`Render` flushes the first frame and arranges cleanup. Use `harness.Rerender(node)` to test new props in the same container.
