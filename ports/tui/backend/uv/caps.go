package uv

import (
	"strconv"
	"strings"

	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"

	"github.com/masterkeysrd/kite/ports/tui/backend"
	"github.com/masterkeysrd/kite/ports/tui/style"
)

// probeCapabilities detects terminal capabilities from environment variables.
// It is called once at backend creation time. The result is stored in
// Backend.caps and treated as immutable for the lifetime of the backend.
//
// environ is typically os.Environ().
func probeCapabilities(environ []string, profile colorprofile.Profile) backend.Caps {
	env := envMap(environ)

	return backend.Caps{
		ColorScheme:    colorSchemeFromEnv(env["COLORFGBG"]),
		TrueColor:      profile >= colorprofile.TrueColor,
		OSC8Hyperlinks: probeOSC8(env),
		Mouse:          backend.MouseSupportClick, // default: click only
		BracketedPaste: true,                      // supported by most modern terminals
		Sixel:          probeSixel(env),
		KittyGraphics:  probeKittyGraphics(env),
		Title:          probeTitle(env),
		Bell:           true, // BEL is universally supported
		ProgressBar:    probeProgressBar(env),
		ProgramStatus:  probeProgramStatus(env),
		ProgramResume:  probeProgramResume(env),
		Clipboard:      []backend.ClipboardKind{backend.ClipboardOSC52},
	}
}

func colorSchemeFromEnv(value string) style.ColorScheme {
	parts := strings.Split(value, ";")
	if len(parts) != 2 && len(parts) != 3 {
		return style.ColorSchemeUnknown
	}
	var bg uint64
	for i, part := range parts {
		if i == 1 && len(parts) == 3 && part == "default" {
			continue
		}
		n, err := strconv.ParseUint(part, 10, 4)
		if err != nil {
			return style.ColorSchemeUnknown
		}
		bg = n
	}
	if bg < 7 || bg == 8 {
		return style.ColorSchemeDark
	}
	return style.ColorSchemeLight
}

// probeProgramResume reports whether the terminal supplied an OSC 7577 signing token.
func probeProgramResume(env map[string]string) bool {
	return env[ansi.ProgramResumeTokenEnv] != ""
}

// probeProgramStatus checks whether the terminal is known to support OSC 7501 Program Status.
func probeProgramStatus(env map[string]string) bool {
	prog := strings.ToLower(env["TERM_PROGRAM"])
	return prog == "ghostty" || prog == "rex"
}

// probeProgressBar checks whether the terminal supports native progress bars.
func probeProgressBar(env map[string]string) bool {
	// Known supporting terminals
	prog := strings.ToLower(env["TERM_PROGRAM"])
	switch prog {
	case "iterm.app", "wezterm", "ghostty", "vscode", "warp":
		return true
	}
	if env["WT_SESSION"] != "" { // Windows Terminal
		return true
	}
	if env["TERM"] == "xterm-kitty" {
		return true
	}
	if env["KONSOLE_VERSION"] != "" {
		return true
	}
	return false
}

// probeOSC8 checks for OSC 8 hyperlink support via the TERM_PROGRAM or
// VTE_VERSION environment variables (best-effort heuristic).
func probeOSC8(env map[string]string) bool {
	// Known OSC 8 supporting terminals.
	prog := strings.ToLower(env["TERM_PROGRAM"])
	switch prog {
	case "iterm.app", "wezterm", "ghostty", "kitty", "vscode":
		return true
	}
	// VTE-based terminals (GNOME Terminal, Tilix, etc.) v0.50+.
	if _, ok := env["VTE_VERSION"]; ok {
		return true
	}
	return false
}

// probeSixel checks for Sixel graphics support.
func probeSixel(env map[string]string) bool {
	term := env["TERM"]
	return strings.Contains(term, "sixel") ||
		env["TERM_PROGRAM"] == "mlterm"
}

// probeKittyGraphics checks for the Kitty terminal graphics protocol.
func probeKittyGraphics(env map[string]string) bool {
	return env["TERM"] == "xterm-kitty" ||
		env["TERM_PROGRAM"] == "ghostty"
}

// probeTitle checks whether the terminal accepts window title sequences.
// Most terminal emulators support OSC 0/2; only pipe/non-TTY outputs do not.
func probeTitle(env map[string]string) bool {
	// If TERM is "dumb" or empty, we assume no title support.
	term := env["TERM"]
	return term != "" && term != "dumb"
}

// envMap converts an []string of "KEY=VALUE" pairs into a map for O(1) lookup.
func envMap(environ []string) map[string]string {
	m := make(map[string]string, len(environ))
	for _, e := range environ {
		k, v, _ := strings.Cut(e, "=")
		m[k] = v
	}
	return m
}
