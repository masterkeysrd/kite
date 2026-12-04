package log

import (
	"context"
	"log/slog"
	"os"
	"strings"
	"sync"
	"sync/atomic"
)

var globalLogger atomic.Pointer[slog.Logger]

func init() {
	// Start with a safe No-op logger to protect the TUI
	globalLogger.Store(NewNoopLogger())
}

// SetLogger allows the user to override Kite's internal logger.
// If nil is provided, it resets to a No-op logger.
func SetLogger(l *slog.Logger) {
	if l == nil {
		l = NewNoopLogger()
	}
	globalLogger.Store(l)
}

// Logger returns the current global Kite logger.
func Logger() *slog.Logger {
	return globalLogger.Load()
}

// Enabled reports whether the global Kite logger emits records at the given level.
func Enabled(level slog.Level) bool {
	return globalLogger.Load().Enabled(context.Background(), level)
}

// Debug logs at LevelDebug using the global Kite logger.
func Debug(msg string, args ...any) {
	globalLogger.Load().Debug(msg, args...)
}

// Info logs at LevelInfo using the global Kite logger.
func Info(msg string, args ...any) {
	globalLogger.Load().Info(msg, args...)
}

// Warn logs at LevelWarn using the global Kite logger.
func Warn(msg string, args ...any) {
	globalLogger.Load().Warn(msg, args...)
}

// Error logs at LevelError using the global Kite logger.
func Error(msg string, args ...any) {
	globalLogger.Load().Error(msg, args...)
}

// LogAttrs logs using the global Kite logger with specific attributes.
func LogAttrs(ctx context.Context, level slog.Level, msg string, attrs ...slog.Attr) {
	globalLogger.Load().LogAttrs(ctx, level, msg, attrs...)
}

// With returns a new Logger that includes the given arguments.
func With(args ...any) *slog.Logger {
	return globalLogger.Load().With(args...)
}

// NewNoopLogger creates a logger that safely discards all output.
// It is ideal as the default logger in a TUI to prevent screen corruption.
func NewNoopLogger() *slog.Logger {
	return slog.New(slog.DiscardHandler)
}

func InitFromEnv() (func() error, error) {
	set := func(l *slog.Logger) {
		SetLogger(l)
		slog.SetDefault(l)
	}
	path := os.Getenv("KITE_LOG_FILE")
	if path == "" {
		set(NewNoopLogger())
		return func() error { return nil }, nil
	}
	level := slog.LevelInfo
	switch strings.ToLower(os.Getenv("KITE_LOG_LEVEL")) {
	case "debug":
		level = slog.LevelDebug
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return nil, err
	}
	set(slog.New(slog.NewTextHandler(f, &slog.HandlerOptions{Level: level})))
	return sync.OnceValue(func() error {
		set(NewNoopLogger())
		return f.Close()
	}), nil
}

// NewFileLogger creates a JSON logger that writes to the specified file path.
func NewFileLogger(path string, level slog.Level) (*slog.Logger, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0666)
	if err != nil {
		return nil, err
	}

	opts := &slog.HandlerOptions{
		Level: level,
	}
	return slog.New(slog.NewJSONHandler(f, opts)), nil
}
