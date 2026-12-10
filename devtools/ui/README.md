# Kite DevTools UI

This directory contains the Preact-based frontend for the Kite DOM Inspector.

## Development

1. Run `npm install` to install dependencies.
2. Run `npm run dev` to start the local development server.

## Building

Run `npm run build` to type-check the frontend and regenerate `devtools/static/index.html`. The Go `devtools` package embeds that file; rebuild it after changing the UI.

## Browser regression check

From the repository root, run `node devtools/ui/tests/browser-regressions.mjs` with Node.js and Chrome installed. It tests the generated asset, so rebuild first when testing frontend source changes. No running engine, Vite server, or additional npm packages are needed. On macOS it uses the standard Chrome installation; elsewhere it looks for `google-chrome` on `PATH`. Set `CHROME_BIN` to override the executable.

The check uses a disposable profile and fixture data in light and dark themes. It verifies toolbar and filter sizing, tree expansion, Components/All Nodes switching, profiler selection, and page width at a 1280px viewport.

## Visual smoke check

With the inspector connected to a running example, check both light and dark mode:

- Use the button beside the filter to expand the whole tree; use it again to collapse it. In the Components view, **Components** hides host nodes and **All Nodes** includes them.
- Select a nested DOM node, then move focus to its details. Its tree row should keep the leading selection bar. Tab to another row and press Enter or Space to select it.
- In Fragments, compare a nested fragment’s local offset and viewport origin. Both are measured in the port's units (terminal cells or GFX logical pixels); a local offset of zero need not mean it starts at the viewport origin.
- Record a profile and select a span. Its name and duration should be available even when the bar is too narrow to show its label.
