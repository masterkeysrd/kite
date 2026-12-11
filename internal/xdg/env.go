package xdg

import (
	"path/filepath"
)

// Env is the part of the process environment this package consults. The zero
// value is an environment with nothing set.
type Env struct {
	// Home is the user's home directory (HOME).
	Home string
	// ConfigHome is XDG_CONFIG_HOME.
	ConfigHome string
	// DataHome is XDG_DATA_HOME.
	DataHome string
	// CacheHome is XDG_CACHE_HOME.
	CacheHome string
	// RuntimeDir is XDG_RUNTIME_DIR.
	RuntimeDir string
	// CurrentDesktop is XDG_CURRENT_DESKTOP.
	CurrentDesktop string
	// GTKTheme is GTK_THEME.
	GTKTheme string
}

// baseDir returns value when it is an absolute path, as the XDG base
// directory specification requires, and otherwise fallback below home.
func (e Env) baseDir(value, fallback string) string {
	if filepath.IsAbs(value) {
		return value
	}
	if !filepath.IsAbs(e.Home) || fallback == "" {
		return ""
	}
	return filepath.Join(e.Home, fallback)
}

// UserConfigHome returns the base directory for user configuration files.
func (e Env) UserConfigHome() string {
	return e.baseDir(e.ConfigHome, ".config")
}

// UserDataHome returns the base directory for user data files.
func (e Env) UserDataHome() string {
	return e.baseDir(e.DataHome, ".local/share")
}

// UserCacheHome returns the base directory for user cache files.
func (e Env) UserCacheHome() string {
	return e.baseDir(e.CacheHome, ".cache")
}

// UserRuntimeDir returns the directory for runtime files, or "" when the
// session has none.
func (e Env) UserRuntimeDir() string {
	return e.baseDir(e.RuntimeDir, "")
}
