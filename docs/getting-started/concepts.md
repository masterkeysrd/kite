---
title: Thinking in Kite
description: Follow a frame from logical DOM nodes through style, layout, and paint—and trace events back through capture, target, and bubble.
---

Kite brings the browser's rendering and event model to Go UIs. Every frame moves cleanly through five isolated stages, and every user interaction flows back through the same logical tree. Both the terminal and GFX ports use the logical DOM, the same cascade layers, Flexbox, Grid and table layout, and the same event model; units, paint, and host differ. See [Choose a platform](../platforms/index.md) for what each port provides.

## The 60FPS frame pipeline

The diagram shows the terminal port, which paints to cells through a backend. The GFX port follows the same stages with pixel units, then paints glyphs and shapes to a GPU driver (Metal or WebGL2).

<figure class="kite-diagram">
  <svg viewBox="0 0 760 140" fill="none" xmlns="http://www.w3.org/2000/svg" role="img" aria-label="Kite 5-phase frame pipeline diagram">
    <defs>
      <marker id="arr-p" viewBox="0 0 10 10" refX="8" refY="5" markerWidth="6" markerHeight="6" orient="auto-start-reverse">
        <path d="M0 1 L8 5 L0 9 Z" fill="#38bdf8" />
      </marker>
    </defs>
    <rect x="8" y="34" width="126" height="68" rx="10" fill="#132238" stroke="#38bdf8" stroke-width="1.6" />
    <text x="71" y="63" text-anchor="middle" fill="#f8fafc" font-family="ui-monospace, monospace" font-size="13" font-weight="700">1. DOM</text>
    <text x="71" y="83" text-anchor="middle" fill="#94a3b8" font-family="sans-serif" font-size="11">Logical tree</text>
    <path d="M134 68 L158 68" stroke="#38bdf8" stroke-width="1.6" marker-end="url(#arr-p)" />
    <rect x="164" y="34" width="126" height="68" rx="10" fill="#151e30" stroke="#3b4d6b" stroke-width="1.5" />
    <text x="227" y="63" text-anchor="middle" fill="#f8fafc" font-family="ui-monospace, monospace" font-size="13" font-weight="700">2. Sync</text>
    <text x="227" y="83" text-anchor="middle" fill="#94a3b8" font-family="sans-serif" font-size="11">Render tree</text>
    <path d="M290 68 L314 68" stroke="#38bdf8" stroke-width="1.6" marker-end="url(#arr-p)" />
    <rect x="320" y="34" width="126" height="68" rx="10" fill="#151e30" stroke="#3b4d6b" stroke-width="1.5" />
    <text x="383" y="63" text-anchor="middle" fill="#f8fafc" font-family="ui-monospace, monospace" font-size="13" font-weight="700">3. Style</text>
    <text x="383" y="83" text-anchor="middle" fill="#94a3b8" font-family="sans-serif" font-size="11">4-layer cascade</text>
    <path d="M446 68 L470 68" stroke="#38bdf8" stroke-width="1.6" marker-end="url(#arr-p)" />
    <rect x="476" y="34" width="126" height="68" rx="10" fill="#151e30" stroke="#3b4d6b" stroke-width="1.5" />
    <text x="539" y="63" text-anchor="middle" fill="#f8fafc" font-family="ui-monospace, monospace" font-size="13" font-weight="700">4. Layout</text>
    <text x="539" y="83" text-anchor="middle" fill="#94a3b8" font-family="sans-serif" font-size="11">Immutable boxes</text>
    <path d="M602 68 L626 68" stroke="#38bdf8" stroke-width="1.6" marker-end="url(#arr-p)" />
    <rect x="632" y="34" width="120" height="68" rx="10" fill="#12352c" stroke="#34d399" stroke-width="1.6" />
    <text x="692" y="63" text-anchor="middle" fill="#f8fafc" font-family="ui-monospace, monospace" font-size="13" font-weight="700">5. Paint</text>
    <text x="692" y="83" text-anchor="middle" fill="#6ee7b7" font-family="sans-serif" font-size="11">UV / WASM / Mock</text>
  </svg>
  <figcaption>Dirty flags gate each phase so idle frames short-circuit and style-only updates skip layout.</figcaption>
</figure>

1. **Logical DOM (`dom`, `element`):** Holds nodes, text, focusable controls, and listeners. A button remains the same button when the terminal resizes.
2. **Sync (`internal/render`):** Projects structural DOM changes into render objects (`render.Box`, `render.Text`) carrying granular dirty flags.
3. **Style (`style`, `internal/styler`):** Resolves four cascade layers in order: inherited values → element defaults → author styles (including media queries & `:hover`/`:focus`/`:active`/`:disabled`) → UA intrinsic styles.
4. **Layout (`internal/layout`):** Computes immutable fragment geometry in terminal cells (Block, Inline/IFC, Flexbox, CSS Grid, Tables with implicit border-collapse, Virtual-marker Lists).
5. **Paint & Commit (`internal/paint`, `backend`):** Draws backgrounds, borders (resolving intersections cleanly), clipped scrolled subtrees, text selection, and hardware cursor onto the active `backend.Backend`.

## Three-phase event propagation

Input events follow the standard web propagation model: **Capture** (Document → Target), **Target**, and **Bubble** (Target → Document).

<figure class="kite-diagram">
  <svg viewBox="0 0 760 190" fill="none" xmlns="http://www.w3.org/2000/svg" role="img" aria-label="Event capture, target, and bubble diagram">
    <defs>
      <marker id="arr-cap" viewBox="0 0 10 10" refX="8" refY="5" markerWidth="6" markerHeight="6" orient="auto-start-reverse">
        <path d="M0 1 L8 5 L0 9 Z" fill="#38bdf8" />
      </marker>
      <marker id="arr-bub" viewBox="0 0 10 10" refX="8" refY="5" markerWidth="6" markerHeight="6" orient="auto-start-reverse">
        <path d="M0 1 L8 5 L0 9 Z" fill="#34d399" />
      </marker>
    </defs>
    <rect x="260" y="14" width="240" height="38" rx="8" fill="#151e30" stroke="#3b4d6b" stroke-width="1.4" />
    <text x="380" y="38" text-anchor="middle" fill="#e2e8f0" font-family="ui-monospace, monospace" font-size="13">Document</text>
    <rect x="260" y="74" width="240" height="38" rx="8" fill="#151e30" stroke="#3b4d6b" stroke-width="1.4" />
    <text x="380" y="98" text-anchor="middle" fill="#e2e8f0" font-family="ui-monospace, monospace" font-size="13">Form / Container</text>
    <rect x="260" y="134" width="240" height="40" rx="8" fill="#132238" stroke="#38bdf8" stroke-width="1.8" />
    <text x="380" y="159" text-anchor="middle" fill="#f8fafc" font-family="ui-monospace, monospace" font-size="13" font-weight="700">Button (Target)</text>
    <path d="M220 28 L220 152" stroke="#38bdf8" stroke-width="2" marker-end="url(#arr-cap)" />
    <text x="150" y="96" text-anchor="middle" fill="#38bdf8" font-family="ui-monospace, monospace" font-size="12" font-weight="700">1. CAPTURE ↓</text>
    <path d="M540 152 L540 28" stroke="#34d399" stroke-width="2" marker-end="url(#arr-bub)" />
    <text x="612" y="96" text-anchor="middle" fill="#34d399" font-family="ui-monospace, monospace" font-size="12" font-weight="700">3. BUBBLE ↑</text>
  </svg>
  <figcaption>Listeners run top-down during Capture, on the hit/focused Target, then bottom-up during Bubble unless StopPropagation() is called.</figcaption>
</figure>

## Choose the level of control

- Use **`element` + `term.New`** when you want to keep direct element references and mutate them in place. `term.New` returns a `*term.App` that hosts the document and runs the event loop.
- Use **`kitex`** when UI should be derived declaratively from state via components and hooks.
- Use **`trail`** when building an inline CLI tool that writes completed items permanently into terminal scrollback above a live status bar.

Application code imports public packages such as `term`, `term/element`, `term/style`, `term/ui`, `core/dom` and `core/event`. Packages under `internal/` are implementation details—see [Architecture](../architecture/index.md) for internal design details.
