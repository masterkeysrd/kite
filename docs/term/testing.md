---
title: Headless testing
description: Test logical state, rendered cells, and input without a terminal emulator.
platforms: [Terminal]
---

> Testing a GFX app? See [Testing GFX apps](../gfx/testing.md) for `gfxtest`.

Use `term/termtest` for imperative elements. It runs on `term/backend/headless`,
which records frames and accepts synthetic input. The default viewport is 80×24 cells.
Set `Width`, `Height` and `Caps` in `termtest.Config` to model another terminal.
`env.App` is the embedded `*term.App`. To drive an existing app, use
`termtest.Bind(t, app, backend)` with its headless backend.

For deterministic host timeouts, create `clock := termtest.NewClock(time.Unix(0, 0))`
and pass `termtest.Config{Clock: clock}` to `termtest.New`. Call `clock.Advance(d)`
then `env.Flush()` to run due `host.TimeoutSignal(d)` callbacks on the terminal loop.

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

## Test clipboard access

`termtest.New` and `termtest.Bind(t, nil, backend)` install a private
[memory clipboard](../platforms/clipboard.md). Like a terminal, it keeps one
format per write: `text/plain` if present, otherwise the first sorted MIME type.

```go
board := env.MemoryClipboard()
board.Seed(clipboard.Item{"text/plain": []byte("notes")})
```

Set `Config.Clipboard` to supply your own provider. Binding an existing app
keeps its provider. In both cases `env.MemoryClipboard()` returns nil;
`env.Clipboard()` still returns the app's actual provider.

## Check contrast

Import `github.com/masterkeysrd/kite/core/color` for WCAG 2 thresholds. `Contrast` reads the
first nonblank cell in the content box. Both colours must be explicit: terminal defaults and
named or indexed ANSI colours depend on the user's palette. Missing text also returns `false`.

```go
func TestLabelContrast(t *testing.T) {
    env := termtest.New(t, termtest.Config{})
    ink := style.S().Foreground(style.RGB(0, 0, 0)).Background(style.RGB(255, 255, 255))
    label := element.Box("Ready").Style(ink)
    env.Mount(label)
    env.Flush()

    ratio, ok := env.Contrast(label)
    if !ok || ratio < color.LevelAA.Min(color.TextNormal) {
        t.Errorf("label contrast = %g, known = %t", ratio, ok)
    }
}
```

## Drive input

Use `screen, user := env.Screen(), env.User()` in either harness. Prefer
`screen.GetByRole(dom.RoleButton, "Save")`, then `GetByLabelText`, `GetByText`,
and finally `GetByID`. Each has `Query` (nil), `Get` (required), `Find` (context
first) and `All` forms. `screen.Within(el)` scopes them; the document includes overlays.

`user.Click(el)`, `DoubleClick`, `ContextClick` and `Hover` hit-test the center.
`TryClick` returns a target error instead of failing. `user.Type(el, "hello")` clicks
before typing. `user.Keyboard("{Ctrl>}a{/Ctrl}")` holds and releases Control;
`user.Tab()` moves focus. Actions settle tasks, microtasks and rendering before
returning. Future animation ticks advance on later manual frames.

`domtest.Expect(t, el)` checks `ToBeInTheDocument()`, `ToBeVisible()` (a non-hidden
box intersecting the viewport), `ToHaveAccessibleName(name)`, `ToHaveTextContent(part)`
for substrings and `ToHaveExactTextContent(text)` for equality. Use
`domtest.ExpectNone(t, screen.QueryByID("missing"))` for absence.

Coordinate input such as `env.Click(x, y)` is a low-level escape hatch for cell
positions, not an element action. Flush after raw input. Attach
`domtest.SpyEvents(t, target, eventType)` **before** sending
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
