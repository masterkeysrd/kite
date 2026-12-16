// Package kitex reconciles typed components against an application-supplied Host.
// Nodes describe reusable UI. Roots own a private instance per occurrence,
// including host references, hook slots, provider entries and boundary state.
// Keep the Root returned by CreateRoot and call Root.Render for each update.
// Render matches instances and creates detached output. Commit applies host
// changes before effects run, children before parents. Root.Unmount closes
// the root and synchronously releases effects and subscriptions.
package kitex
