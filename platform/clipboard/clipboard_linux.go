//go:build linux

package clipboard

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"

	coreclip "github.com/masterkeysrd/kite/core/clipboard"
)

// linuxEnv is the session environment captured when the backend is created.
type linuxEnv struct {
	wayland   bool
	display   string
	authority string
}

// captureLinuxEnv reads the variables that select the clipboard transport.
func captureLinuxEnv() linuxEnv {
	authority := os.Getenv("XAUTHORITY")
	if authority == "" {
		if home := os.Getenv("HOME"); home != "" {
			authority = filepath.Join(home, ".Xauthority")
		}
	}

	return linuxEnv{
		wayland:   os.Getenv("WAYLAND_DISPLAY") != "",
		display:   os.Getenv("DISPLAY"),
		authority: authority,
	}
}

// linuxBackend reads through wl-paste, xclip or xsel. It writes one format
// through wl-copy, xclip or xsel, and several formats through an in-process
// X11 selection owner that serves every target at once.
type linuxBackend struct {
	changeCounter
	env      linuxEnv
	holder   ownerHolder
	endpoint func() (x11Endpoint, error)
}

var _ platformBackend = (*linuxBackend)(nil)

func newPlatformBackend() platformBackend {
	b := &linuxBackend{env: captureLinuxEnv()}
	b.endpoint = func() (x11Endpoint, error) {
		return resolveX11Endpoint(b.env.display, b.env.authority)
	}

	return b
}

// listFormats reports the formats of the clipboard. A selection this process
// owns answers from memory.
func (b *linuxBackend) listFormats(ctx context.Context) ([]string, error) {
	if item, ok := b.holder.active(); ok {
		return item.kept, nil
	}

	targets, err := b.listTargets(ctx)
	if err != nil {
		return nil, err
	}

	formats, hasMap, slots := linuxFormatsOfTargets(targets)
	if !hasMap {
		return formats, nil
	}

	entries := b.customEntries(ctx)

	return append(formats, linuxCustomFormatsOf(entries, slots)...), nil
}

// listTargets returns the targets offered by the selection owner.
func (b *linuxBackend) listTargets(ctx context.Context) ([]string, error) {
	if b.env.wayland {
		if path, err := exec.LookPath("wl-paste"); err == nil {
			out, err := exec.CommandContext(ctx, path, "--list-types").Output()

			return parseLinuxTargets(string(out)), err
		}
	}

	if path, err := exec.LookPath("xclip"); err == nil {
		args := []string{"-selection", "clipboard", "-t", "TARGETS", "-o"}
		out, err := exec.CommandContext(ctx, path, args...).Output()

		return parseLinuxTargets(string(out)), err
	}

	if _, err := exec.LookPath("xsel"); err == nil {
		return []string{"text/plain"}, nil
	}

	return nil, ErrUnsupported
}

// customEntries reads and decodes the custom format map of the selection. It
// returns nothing when the map cannot be read.
func (b *linuxBackend) customEntries(ctx context.Context) []customEntry {
	raw, err := b.readTarget(ctx, linuxCustomFormats.mapName)
	if err != nil {
		return nil
	}

	return linuxCustomFormats.parseMap(raw)
}

// read returns one format of the clipboard.
func (b *linuxBackend) read(ctx context.Context, mime string) ([]byte, error) {
	if item, ok := b.holder.active(); ok {
		return readHeld(item, mime)
	}

	if custom, ok := coreclip.ParseCustomType(mime); ok {
		return b.readCustom(ctx, custom)
	}

	if !isWellKnownLinux(mime) {
		return nil, ErrUnsupported
	}

	var failure error

	for _, target := range linuxReadTargets(mime) {
		data, err := b.readTarget(ctx, target)
		if err == nil {
			return data, nil
		}

		failure = err
	}

	return nil, failure
}

// readHeld reads a format of the selection this process owns.
func readHeld(item selectionItem, mime string) ([]byte, error) {
	data, ok := item.content()[mime]
	if !ok {
		return nil, errNotPresent
	}

	return data, nil
}

// readCustom reads the slot that the format map assigns to a custom MIME.
func (b *linuxBackend) readCustom(ctx context.Context, mime string) ([]byte, error) {
	slot, ok := slotFor(b.customEntries(ctx), mime)
	if !ok {
		return nil, errNotPresent
	}

	return b.readTarget(ctx, slot)
}

// readTarget reads one selection target through the first tool that exists.
func (b *linuxBackend) readTarget(ctx context.Context, target string) ([]byte, error) {
	if b.env.wayland {
		if path, err := exec.LookPath("wl-paste"); err == nil {
			args := []string{"--no-newline", "--type", target}

			return exec.CommandContext(ctx, path, args...).Output()
		}
	}

	if path, err := exec.LookPath("xclip"); err == nil {
		args := []string{"-selection", "clipboard", "-t", target, "-o"}

		return exec.CommandContext(ctx, path, args...).Output()
	}

	if path, err := exec.LookPath("xsel"); err == nil && isTextTarget(target) {
		return exec.CommandContext(ctx, path, "--clipboard", "--output").Output()
	}

	return nil, ErrUnsupported
}

// isTextTarget reports whether target carries text/plain.
func isTextTarget(target string) bool {
	mime, ok := linuxMIMEOfTarget(target)

	return ok && mime == "text/plain"
}

// write replaces the clipboard. Several formats are served together by an
// in-process X11 selection owner; a single format goes through the tools,
// which keep serving it after this process exits.
func (b *linuxBackend) write(ctx context.Context, item payloads) ([]string, error) {
	defer b.bump()

	selection := newSelectionItem(item)
	if len(selection.kept) == 0 {
		return nil, ErrUnsupported
	}

	b.holder.release()

	multi := len(selection.kept) > 1
	if multi {
		if kept, ok := b.serve(selection); ok {
			return kept, nil
		}
	}

	kept, err := writeOne(wellKnownOnly(item), func(mime string, data []byte) error {
		return setLinuxFormat(ctx, b.env, mime, data)
	})
	if err == nil || multi {
		return kept, err
	}

	if kept, ok := b.serve(selection); ok {
		return kept, nil
	}

	return nil, err
}

// serve makes the in-process owner serve selection. It reports false when no
// X server is reachable.
func (b *linuxBackend) serve(selection selectionItem) ([]string, bool) {
	if b.env.display == "" {
		return nil, false
	}

	endpoint, err := b.endpoint()
	if err != nil {
		return nil, false
	}

	if err := b.holder.acquire(endpoint, selection); err != nil {
		return nil, false
	}

	return selection.kept, true
}

// wellKnownOnly returns the formats of item that tools can carry one at a
// time.
func wellKnownOnly(item payloads) payloads {
	out := make(payloads, len(item))

	for mime, data := range item {
		if isWellKnownLinux(mime) {
			out[mime] = data
		}
	}

	return out
}

// clear empties the clipboard and stops serving any selection.
func (b *linuxBackend) clear(ctx context.Context) error {
	defer b.bump()

	_, hadOwner := b.holder.active()
	b.holder.release()

	err := setLinuxFormat(ctx, b.env, "text/plain", nil)
	if hadOwner && errors.Is(err, ErrUnsupported) {
		return nil
	}

	return err
}

// setLinuxFormat sets the clipboard to one format through a tool.
func setLinuxFormat(ctx context.Context, env linuxEnv, mime string, data []byte) error {
	if env.wayland {
		if path, err := exec.LookPath("wl-copy"); err == nil {
			cmd := exec.CommandContext(ctx, path, "--type", mime)
			cmd.Stdin = bytes.NewReader(data)

			return cmd.Run()
		}
	}

	if path, err := exec.LookPath("xclip"); err == nil {
		target := mime
		if mime == "text/plain" {
			target = "UTF8_STRING"
		}

		cmd := exec.CommandContext(ctx, path, "-selection", "clipboard", "-t", target, "-i")
		cmd.Stdin = bytes.NewReader(data)

		return cmd.Run()
	}

	if path, err := exec.LookPath("xsel"); err == nil && mime == "text/plain" {
		cmd := exec.CommandContext(ctx, path, "--clipboard", "--input")
		cmd.Stdin = bytes.NewReader(data)

		return cmd.Run()
	}

	return ErrUnsupported
}
