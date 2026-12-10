# genreadme

`genreadme` renders the hero image of the root `README.md`: the component gallery, drawn by the Terminal port and by the GFX port. It writes two SVGs under `docs/assets/readme/`:

- `hero-term.svg`, from [`examples/term/widgets`](../../../examples/term/widgets): a 120 by 38 cell frame rendered headlessly with `term/termtest`, monospace text on cell backgrounds, with box-drawing characters drawn as vectors.
- `hero-gfx.svg`, from [`examples/gfx/widgets`](../../../examples/gfx/widgets): a 960 by 600 point frame rendered by `gfx/gfxtest` with the embedded Go fonts.

The gallery's `App` lives in those `package main` examples (the website demo generator reads it from there), so the tool runs each example with `go run <example> -category text -out <file>` (the Text category, whose cards fit both frames without scrolling) instead of importing it. Each example handles `-out` itself: GFX through `examples/gfx/internal/preview`, the terminal through `demoutil.SnapshotOnRequest`. Runs without `-out` are unchanged.

The images are generated, never taken by hand. Both renders are deterministic, so running the tool twice leaves the files unchanged. Run it from the repository root, with `go` on the `PATH`, whenever the look of the gallery changes, and commit the result:

```sh
go run ./internal/tools/genreadme
```

There is no CI check, so UI changes don't make it noisy. Aim to keep each SVG under about 300 KB. Use `-out DIR` to write somewhere else.

Animated GIFs follow the policy in [`docs/tapes`](../../../docs/tapes/README.md): they are not committed and are uploaded to GitHub `user-attachments` instead.
