// Package log provides Kite's TUI-safe global logger, which discards output by
// default. SetLogger installs a custom logger, and NewFileLogger creates a JSON
// file logger. InitFromEnv configures both Kite and slog from KITE_LOG_FILE and
// KITE_LOG_LEVEL and returns a cleanup function for the caller to defer.
package log
