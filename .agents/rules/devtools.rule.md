---
apiVersion: warp/v1alpha1
kind: Rule
metadata:
  name: devtools
  description: DevTools inspector targets, pseudo-state forcing and picker mode
spec:
  triggers:
    globs:
      - "devtools/**"
      - "trail/traildt/**"
    useWhen: Changing the DevTools inspector or the engines' inspector targets
---
Background: `docs/tooling/devtools.md`.

- Optional visual-debug capabilities are split into small interfaces: `HighlightTarget`
  (single-element highlight + `NodeByKey`, both engines), `GridTarget` (alignment grid, GFX),
  composed as `OverlayTarget`; `MouseModeTarget` (Term) and `PseudoTarget` (both).
- Coalesce KDP `Inspector.snapshot` separately from ordered traffic; newest state wins.
- Clear `Overlay.forcePseudo` and exit `Overlay.setPicker` mode when the last Inspector
  subscriber disables or disconnects. Term restores the mouse mode preceding `MouseModeTrack`.
- Resolve GFX handles with `gfx.HostOf(node)`. Inspector implementations live in
  `internal/gfx/runtime` and `internal/term/runtime`.
- Read geometry through `Element.GetBoundingClientRect` on the host loop. Geometry queries
  can refresh layout.
- Post inspection work through `PostMacro` on both ports. Snapshot and encode on the
  document loop. Never perform network I/O on the loop or inspect nodes from HTTP handlers
  outside that task. Use buffered replies and a one-second deadline; report `not responding`
  without blocking other requests. Skip expired work before changing state.
- Shared GFX dashboards route by target path. Bind popup targets before their loops start
  and remove them on host stop. Never hold the target registry lock while inspecting a document.
- Keep both engines' implementations in step when a target interface changes.
