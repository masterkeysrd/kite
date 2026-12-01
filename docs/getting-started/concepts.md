---
title: Core concepts
description: Follow a frame from logical nodes to terminal cells and back to input.
---

# From a tree to terminal cells

1. **Logical DOM:** The document holds nodes, text, focusable controls, and listeners. A button remains the same button when the terminal resizes.
2. **Sync and style:** The engine synchronizes the logical tree with render objects and resolves inherited, default, author, and intrinsic style values.
3. **Layout:** Given a viewport measured in cells, layout assigns sizes and offsets. The resulting fragments describe geometry, not terminal escape sequences.
4. **Paint:** The painter draws backgrounds, borders, and text into a surface, applying clipping and scroll offsets. The backend presents the frame.
5. **Events:** Keyboard input goes to the focused target; mouse input uses the painted layout to locate a target. A listener can change state or the DOM, starting another frame.

## Choose the level of control

Use `element` when you want to keep a reference and mutate it, `extras/kitex` when state should determine which elements exist, and `extras/trail` when the shell should retain your command's output. Compare the [two counters](./quickstart.md) before choosing: both use the same controls and layout.

Application code imports public packages such as `dom`, `element`, `event`, `style`, and `backend`. Packages under `internal/` implement synchronization, style resolution, layout, and paint; they are not application extension points. For implementation details, see [Architecture](../architecture.md).
