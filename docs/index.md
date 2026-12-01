---
layout: home
title: Kite
description: Build terminal interfaces in Go, from one-line progress indicators to full-screen applications.
hero:
  name: Kite
  text: Terminal interfaces in Go
  tagline: Build with familiar elements and layouts, then test what appears on screen without opening a terminal.
  actions:
    - theme: brand
      text: Build a counter
      link: /getting-started/quickstart
    - theme: alt
      text: Understand the pipeline
      link: /getting-started/concepts
features:
  - title: Lay out in cells
    details: Use flex rows for toolbars, grid tracks for dashboards, and tables for tabular data.
  - title: Keep controls interactive
    details: Use built-in editing, selection, keyboard focus, and mouse events instead of decoding terminal input yourself.
  - title: See what changed
    details: Inspect layout in a live app or compare framebuffer snapshots in headless tests.
---

## Choosing Your Layer

- **[Elements](./core/elements.md):** Keep references to controls and change them directly. A good fit for a form or a small tool with a stable tree.
- **[Kitex](./kitex/components.md):** Describe the tree as a function of state. Choose it when multiple views depend on the same data.
- **[Trail](./inline-cli/trail.md):** Use Kitex components inline when a command should leave completed output in shell history rather than occupy the alternate screen.
