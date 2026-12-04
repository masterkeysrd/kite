// Package xdg provides XDG base directories and Linux desktop integration.
package xdg

import (
	"os"
	"path/filepath"
)

func baseDir(key, fallback string) string {
	if dir := os.Getenv(key); filepath.IsAbs(dir) {
		return dir
	}
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) || fallback == "" {
		return ""
	}
	return filepath.Join(home, fallback)
}

func ConfigHome() string {
	return baseDir("XDG_CONFIG_HOME", ".config")
}

func DataHome() string {
	return baseDir("XDG_DATA_HOME", ".local/share")
}

func CacheHome() string {
	return baseDir("XDG_CACHE_HOME", ".cache")
}

func RuntimeDir() string {
	return baseDir("XDG_RUNTIME_DIR", "")
}
