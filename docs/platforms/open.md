---
title: Open URLs and files
description: Open external links, launch files with the system default handler, or reveal files in the native file manager across desktop and browser targets.
---

`github.com/masterkeysrd/kite/platform/open` is a port-neutral package for handing URLs and local paths off to the operating system or browser. It works identically from Terminal and GFX apps without importing either port.

## Open a link, file, or folder

Call `open.URL`, `open.Path`, or `open.Reveal` from an event handler or background task, or use the `*Context` variants (`URLContext`, `PathContext`, `RevealContext`) when cancellation matters:

```go
handleOpenDocs := func() {
	if err := open.URL("https://example.com/docs"); err != nil {
		setStatus("Could not open link: " + err.Error())
	}
}

handleOpenReport := func() {
	if err := open.Path(reportPath); err != nil {
		setStatus("Could not open file: " + err.Error())
	}
}

handleRevealReport := func() {
	if err := open.Reveal(reportPath); err != nil {
		setStatus("Could not reveal file: " + err.Error())
	}
}
```

## Validation and error handling

`platform/open` validates targets before dispatching to the host and returns two sentinel errors you can check with `errors.Is`:

| Function | Accepted targets | Common errors |
| --- | --- | --- |
| `URL(rawURL)` / `URLContext(ctx, rawURL)` | `http://`, `https://` (non-empty host), and `mailto:` URLs | `open.ErrInvalidTarget`, `open.ErrUnsupported`, context errors |
| `Path(targetPath)` / `PathContext(ctx, targetPath)` | Existing local file or directory path (resolved via `filepath.Abs` and `os.Stat`) | `open.ErrInvalidTarget`, `os.ErrNotExist`, `open.ErrUnsupported` |
| `Reveal(targetPath)` / `RevealContext(ctx, targetPath)` | Existing local file or directory path; opens the native file manager with the target selected | `open.ErrInvalidTarget`, `os.ErrNotExist`, `open.ErrUnsupported` |

## Platform support

| Platform | `URL` | `Path` | `Reveal` |
| --- | --- | --- | --- |
| **macOS** | System default browser | Default application (`open`) | Finder with item selected |
| **Linux** | Desktop opener (`xdg-open` / portal) | Desktop opener | File manager selection via `internal/xdg` |
| **Windows** | Shell dispatch | Default application | Explorer with item selected |
| **WebAssembly (`js/wasm`)** | `window.open(..., "_blank", "noopener,noreferrer")` | Returns `open.ErrUnsupported` | Returns `open.ErrUnsupported` |
| **Other OS** | Returns `open.ErrUnsupported` | Returns `open.ErrUnsupported` | Returns `open.ErrUnsupported` |

In browser builds (`js/wasm`), call `open.URL` directly from a user interaction handler (such as `OnPress`) so popup blockers allow the new tab.
