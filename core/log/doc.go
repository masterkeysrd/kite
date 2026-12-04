// Package log provides structured logging for Kite without writing over the
// terminal UI. Output is discarded by default. [SetLogger] installs a custom
// logger, and [NewFileLogger] creates a JSON file logger. [InitFromEnv] configures
// both Kite and slog using KITE_LOG_FILE and KITE_LOG_LEVEL and returns a cleanup
// function to close the log file.
package log
