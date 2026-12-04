//go:build linux

package xdg

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

func SystemFontPaths() (sansPaths, monoPaths []string) {
	binary, err := exec.LookPath("fc-match")
	if err != nil {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	match := func(patterns ...string) []string {
		var paths []string
		for _, pattern := range patterns {
			output, err := exec.CommandContext(ctx, binary, "--format=%{file}", pattern).Output()
			path := string(output)
			if err == nil && filepath.IsAbs(path) && !slices.Contains(paths, path) {
				paths = append(paths, path)
			}
		}
		return paths
	}
	return match("sans-serif", "sans-serif:bold", "sans-serif:italic"), match("monospace", "monospace:bold")
}

func Open(ctx context.Context, target string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	xdgErr := exec.CommandContext(ctx, "xdg-open", target).Run()
	if xdgErr == nil {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	gioErr := exec.CommandContext(ctx, "gio", "open", target).Run()
	if err := ctx.Err(); err != nil {
		return err
	}
	if gioErr != nil {
		return errors.Join(xdgErr, gioErr)
	}
	return nil
}

func Reveal(ctx context.Context, absPath string) error {
	uri := strings.ReplaceAll(FileURI(absPath), ",", "%2C")
	err := exec.CommandContext(ctx, "dbus-send",
		"--session",
		"--dest=org.freedesktop.FileManager1",
		"--type=method_call",
		"--print-reply",
		"/org/freedesktop/FileManager1",
		"org.freedesktop.FileManager1.ShowItems",
		"array:string:"+uri, "string:",
	).Run()
	if err == nil {
		return nil
	}
	return Open(ctx, filepath.Dir(absPath))
}
