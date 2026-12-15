// Package kitex reconciles typed components against an application-supplied Host.
// Nodes describe reusable UI. Roots own a private instance per occurrence,
// including host references, hook slots, provider entries and boundary state.
// CreateRoot binds a component tree to a host container. Root.Render schedules
// reconciliation on that host. Root.Unmount releases effects and subscriptions.
package kitex
