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
- `:hov` forcing (`POST /debug/pseudo`) and picker mode (`Ctrl+Shift+C` / `Alt+P` or
  `POST /debug/picker`) are cleared or restored when the last SSE client disconnects. Term's
  picker temporarily enables `MouseModeTrack` and restores the previous mouse mode on exit.
- Keep both engines' implementations in step when a target interface changes.
