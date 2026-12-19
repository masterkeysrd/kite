// Package devtools provides standard developer tools for Kite applications,
// including an X-Ray mode for visual debugging and a web-based DOM inspector.
//
// Use [Install] for a terminal runtime or [InstallWindow] for one GFX document.
// [InstallWindows] shares a dashboard across named windows, panels and their
// floating popups. Install during setup, before running the document loops.
// The loopback listener serves KDP discovery under /json/ and a WebSocket per
// target. Package devtools/kdp provides typed commands and notifications.
package devtools
