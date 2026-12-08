// Package tray defines Kite's port-neutral system tray interface, click event
// descriptors, and an in-memory [MemoryTray] implementation for headless testing.
//
// No UI port or platform package is imported; OS-specific implementations live
// in platform/tray or platform host backends.
package tray
