---
title: "Choose an ecosystem package"
---

Start with plain Kitex components. Add an optional, port-neutral ecosystem package when your app needs a specific capability:

| I want to… | Package | Guide |
| --- | --- | --- |
| Share application state across screens | `kites` | [Kites](kites.md) |
| Fetch, cache, or stream data | `wind` | [Wind](wind.md) |
| Navigate to details and back | `flight` | [Flight](flight.md) |
| Validate submitted controls as a Go struct | `form` | [Form](form.md) |
| Preview components with adjustable inputs | `x/stage` | [Stage](stage.md) |
| Keep finished output in terminal scrollback while inline progress updates | `trail` | [Trail](../term/trail.md) |

Looking for OS or browser host integrations instead? See [Clipboard](../platforms/clipboard.md), [Open URLs and files](../platforms/open.md), and [WebAssembly](../platforms/wasm.md) under **Platforms**.

## Choosing where state lives

- **One component owns the value.** Keep a filter or expanded row in `kitex.UseState`. Use `UseStateFunc` for expensive initial values or `UseReducer` when several actions change the same local state. See [Hooks](../kitex/hooks.md).
- **A subtree needs the same dependency.** Use `kitex.CreateContext` and `UseContext` for a theme, callback, or service. The nearest provider supplies it without passing props through intermediate components.
- **Several screens read and write application state.** Put shared client data in Kites. A team badge can subscribe to just its team's count; DevTools time-travel lets you inspect and restore earlier snapshots.
- **An external source owns the data.** Use Wind for cached fetches, request deduplication and cancellation, streams, and mutations. Keep the selected task ID in UI state; let Wind own the fetched task.

For a guided project that combines these ideas, start with [Learn Kite](../../website/src/content/docs/learn/index.mdx).
