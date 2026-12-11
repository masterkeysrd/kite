package resolve

import (
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"

	"github.com/masterkeysrd/kite/gfx/backend"
)

// Source records where a resolved setting came from.
type Source uint8

const (
	// SourceAuto means neither the config nor the environment set a value.
	SourceAuto Source = iota
	// SourceEnv means a KITE_* environment variable supplied the value.
	SourceEnv
	// SourceOption means the explicit config field supplied the value.
	SourceOption
)

// String returns "auto", "env" or "option".
func (s Source) String() string {
	switch s {
	case SourceEnv:
		return "env"
	case SourceOption:
		return "option"
	default:
		return "auto"
	}
}

// Setting is a resolved value and the source that decided it.
type Setting[T comparable] struct {
	Value  T
	Source Source
}

// Warning reports a setting that was ignored or downgraded, such as an
// invalid environment value or a feature the running backend cannot provide.
type Warning struct {
	Field   string
	Message string
}

// String formats the warning as "Field: Message".
func (w Warning) String() string { return w.Field + ": " + w.Message }

// ParseSwitch parses an environment switch: 1, true, on or yes enable it and
// 0, false, off or no disable it.
func ParseSwitch(s string) (value, ok bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "1", "true", "on", "yes":
		return true, true
	case "0", "false", "off", "no":
		return false, true
	}
	return false, false
}

// Toggle resolves a tri-state option against an environment value. An
// explicit option wins; otherwise a valid environment value applies and an
// invalid one is appended to warns and falls back to auto.
func Toggle(
	opt backend.Toggle,
	envValue, envName, field string,
	warns *[]Warning,
) Setting[bool] {
	switch opt {
	case backend.ToggleOn:
		return Setting[bool]{true, SourceOption}
	case backend.ToggleOff:
		return Setting[bool]{false, SourceOption}
	}
	if strings.TrimSpace(envValue) == "" {
		return Setting[bool]{}
	}
	v, ok := ParseSwitch(envValue)
	if !ok {
		msg := fmt.Sprintf("invalid %s %q (want 1 or 0); using auto", envName, envValue)
		*warns = append(*warns, Warning{field, msg})
		return Setting[bool]{}
	}
	return Setting[bool]{v, SourceEnv}
}

// Resolver applies the settings rules of an app to its surfaces. It holds the
// platform traits of the backend and the warnings recorded so far, and is safe
// for concurrent use.
type Resolver struct {
	traits backend.Traits

	mu       sync.Mutex
	warnings []Warning
	debugOut io.Writer
}

// New returns a Resolver for a backend with the given traits.
func New(traits backend.Traits) *Resolver { return &Resolver{traits: traits} }

// Traits returns the platform conventions the Resolver judges against.
func (h *Resolver) Traits() backend.Traits { return h.traits }

// SetDebugOutput sets where recorded warnings are written as they appear. A
// nil writer turns the output off.
func (h *Resolver) SetDebugOutput(w io.Writer) {
	h.mu.Lock()
	h.debugOut = w
	h.mu.Unlock()
}

// Warnings returns every distinct warning recorded so far, in order.
func (h *Resolver) Warnings() []Warning {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.warnings)
}

// Warn records a warning for field, deduplicated like the warnings produced
// while resolving surfaces. Live setters use it to report operations the
// backend cannot perform.
func (h *Resolver) Warn(field, message string) {
	h.record([]Warning{{Field: field, Message: message}})
}

func (h *Resolver) record(ws []Warning) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, w := range ws {
		if slices.Contains(h.warnings, w) {
			continue
		}
		h.warnings = append(h.warnings, w)
		if h.debugOut != nil {
			_, _ = fmt.Fprintf(h.debugOut, "gfx: warning: %s\n", w)
		}
	}
}

// CheckWindow validates the options of a window about to open and records the
// settings the operating system will ignore. An invalid value returns an
// error. Capability fallbacks are not applied here: the backend applies its
// own per-window fallbacks, and the app reports them once the window exists.
func (h *Resolver) CheckWindow(opts backend.WindowOptions) error {
	_, warns, err := h.Resolve(SpecFromOptions(opts))
	if err != nil {
		return err
	}
	h.record(warns)
	return nil
}
