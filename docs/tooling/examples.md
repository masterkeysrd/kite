---
title: Examples
description: Find a runnable demo for a control, layout, or application pattern.
---

# Run a focused example

From the repository root, run `go run ./examples/button` in an interactive terminal. Each demo is a separate program: change the last path component to explore another topic.

| Question | Try under `examples/` | What to look for |
| --- | --- | --- |
| How do I compose a form? | `input`, `checkbox_radio`, `select`, `form_demo` | Editing, current values, and submission |
| Why did a row wrap? | `flex`, `grid`, `table`, `responsive` | Resize the terminal and compare alignment and track sizing |
| Where did focus move? | `spatial_navigation`, `overlay`, `dialog` | Directional movement versus modal containment |
| How do components keep identity? | `kitex_demo`, `kitex_ref_demo` | Reorder a list or hold a reference across renders |
| How do I separate application concerns? | `flight_demo`, `wind_demo`, `stage` | Screen history, server state, and isolated scenes |
| How does a command leave output behind? | `trail_demo` | Completed items above a live inline region |

## Debug without overwriting the UI

```sh
KITE_LOG_FILE=/tmp/kite.log KITE_LOG_LEVEL=debug go run ./examples/stage
```

Read the log in another terminal while interacting with the demo. `examples/demoutil` shares startup and exit behavior across examples: `SetupLogging` initializes logging from the environment and returns cleanup; `ExitContext` binds configured keys to context cancellation. `ExitBar` and `KitexExitBar` display shortcut hints but do not bind the keys themselves. For geometry and frame timing, use [DevTools](./devtools.md).
