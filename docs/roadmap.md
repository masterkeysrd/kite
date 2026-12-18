# Kite (v2) Design Roadmap

This document outlines the major architectural features and subsystems of the Kite framework, tracking their design and implementation status.

## Future Ideas

### 1. Drag and Drop (DND)
*   **Context:** Standard mouse interactions support `mousedown`, `mousemove`, and `mouseup`, but semantic dragging requires cross-component communication.
*   **Design Needs:**
    *   How does an element declare itself draggable?
    *   How do drop targets register themselves?
    *   Visual representation of the dragged item (potentially a ghost Overlay).

### 2. Native DOM Markdown Rendering (`extras/markdown`)
*   **Context:** AI CLIs and documentation viewers (especially paired with `trail`) benefit from rendering Markdown directly into native Kite DOM nodes (`element.Table`, `element.UL`/`OL`, reflowing text) instead of pre-wrapped ANSI strings.
*   **Design Needs:**
    *   Isolate any external parser/syntax-highlighter dependencies into a separate submodule (`extras/markdown/go.mod`) so core Kite remains dependency-light.

---

## Completed Subsystems

*   **Core DOM, Styling & Layout Pipeline (`dom`, `element`, `style`, `internal/layout`, `internal/paint`):** Declarative elements, Flexbox, CSS Grid, implicit border-collapse Tables, virtual list markers, UA shadow subtrees, overflow clipping, scroll containers, overlays/dialogs, and imperative animations.
*   **Caret, Text Selection & Multi-MIME Clipboard (`cursor`, `platform/clipboard`):** Grapheme-aware selection, spatial focus navigation, hybrid hardware cursor resolution, OSC 52 clipboard, and optional OS-native multi-MIME clipboard.
*   **Reactive Mini-Framework (`kitex`):** Functional components (`FC`/`FCC`), hooks, context, refs, automatic memoization, `CreateRoot` lifecycle, and `kitextest` harness.
*   **Ecosystem Packages (`kites`, `wind`, `flight`, `form`, `x/stage`, `trail`):** Global state stores, async queries/streams/mutations, stack routing with focus containment, typed form validation, interactive component playground, and inline CLI rendering with `<Static>` scrollback.
*   **Host & Backend Capabilities (`backend/uv`, `backend/wasm`, `engine`, `style`):**
    *   Browser HTML5 `<canvas>` backend (`backend/wasm`) with horizontal row run-batching.
    *   Custom I/O streams, per-session environments, and `NotifyResize` on `backend/uv` for SSH/`wish` embedding.
    *   `ExecProcess` (`backend.Suspender`) for cleanly handing off the terminal to `$EDITOR`, pagers, or subshells.
    *   Host `prefers-color-scheme` detection (`COLORFGBG`, OSC 11, browser `matchMedia`) exposed via `style.Q().Dark()` / `style.Q().Light()` and `ui.UseColorScheme()`.
*   **Developer Tooling (`devtools`, `termtest`):** Floating Web Inspector (DOM/fragment trees,
    computed styles, frame profiler, plugin tabs for Kitex/Kites/Wind), terminal X-Ray mode,
    headless/golden testing and [KDP](./tooling/kdp.md) automation for running apps and
    [desktop tests](./tooling/e2e.md).
