package log

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
)

func TestInitFromEnv(t *testing.T) {
	defer SetLogger(Logger())
	defer slog.SetDefault(slog.Default())
	t.Setenv("KITE_LOG_FILE", "")
	cleanup, err := InitFromEnv()
	if err != nil || cleanup == nil || cleanup() != nil || Logger().Handler() != slog.DiscardHandler || slog.Default().Handler() != slog.DiscardHandler {
		t.Fatal("expected discard loggers and no-op cleanup", err)
	}
	for level, want := range map[string]slog.Level{"DeBuG": slog.LevelDebug, "INFO": slog.LevelInfo, "warn": slog.LevelWarn, "ERROR": slog.LevelError, "unknown": slog.LevelInfo, "": slog.LevelInfo} {
		t.Run(level, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "kite.log")
			t.Setenv("KITE_LOG_FILE", path)
			t.Setenv("KITE_LOG_LEVEL", level)
			cleanup, err := InitFromEnv()
			if err != nil {
				t.Fatal(err)
			}
			defer cleanup()
			if Enabled(want-1) || !Enabled(want) || Logger() != slog.Default() {
				t.Fatal("wrong logging threshold or default")
			}
			Logger().Log(t.Context(), want, "from kite")
			slog.Log(t.Context(), want, "from slog")
			if err := cleanup(); err != nil {
				t.Fatal(err)
			}
			if err := cleanup(); err != nil {
				t.Fatal(err)
			}
			if Logger().Handler() != slog.DiscardHandler || slog.Default().Handler() != slog.DiscardHandler {
				t.Fatal("cleanup left file logger installed")
			}
			data, err := os.ReadFile(path)
			if err != nil || !bytes.Contains(data, []byte("from kite")) || !bytes.Contains(data, []byte("from slog")) {
				t.Fatalf("log file: %s, %v", data, err)
			}
		})
	}
	t.Setenv("KITE_LOG_FILE", t.TempDir())
	before, standard := Logger(), slog.Default()
	if _, err := InitFromEnv(); err == nil || Logger() != before || slog.Default() != standard {
		t.Fatal("failed initialization must leave loggers unchanged")
	}
}

func TestNewNoopLogger(t *testing.T) {
	l := NewNoopLogger()
	if l == nil {
		t.Fatal("expected non-nil logger")
	}
	// Handler should discard
	if l.Handler() != slog.DiscardHandler {
		t.Errorf("expected slog.DiscardHandler, got %v", l.Handler())
	}
}

func TestEnabled(t *testing.T) {
	var buf bytes.Buffer
	orig := Logger()
	defer SetLogger(orig)

	// Set logger with Info level
	logger := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo}))
	SetLogger(logger)

	if Enabled(slog.LevelDebug) {
		t.Error("expected LevelDebug to be disabled")
	}
	if !Enabled(slog.LevelInfo) {
		t.Error("expected LevelInfo to be enabled")
	}
	if !Enabled(slog.LevelWarn) {
		t.Error("expected LevelWarn to be enabled")
	}

	// Reset to noop logger
	SetLogger(nil)
	if Enabled(slog.LevelInfo) {
		t.Error("expected noop logger to report Enabled as false")
	}
}
