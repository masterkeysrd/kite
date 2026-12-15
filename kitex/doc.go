// Package kitex reconciles typed components against an application-supplied Host.
// CreateRoot binds a component tree to a host container. Root.Render schedules
// reconciliation on that host. Root.Unmount releases effects and subscriptions.
package kitex
