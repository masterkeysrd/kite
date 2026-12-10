---
apiVersion: warp/v1alpha1
kind: Rule
metadata:
  name: trail
  description: Inline-mode positioning for trail and the UV terminal backend
spec:
  triggers:
    globs:
      - "trail/**"
      - "term/backend/uv/**"
    useWhen: Changing inline terminal rendering or Static scrollback output
---
Background: `docs/term/trail.md`.

- The UV renderer anchors inline output at a relative origin immediately after `<Static>`
  output, not at the bottom of the screen.
- Live growth scrolls naturally; shrinking erases trailing rows without moving the origin
  down.
