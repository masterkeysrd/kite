package open

import (
	"context"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
)

var ErrUnsupported = errors.New("open: unsupported platform")

var ErrInvalidTarget = errors.New("open: invalid target")

type action func(context.Context, string) error

var host = struct {
	supportsPaths bool
	openURL       action
	openPath      action
	reveal        action
}{
	supportsPaths: runtime.GOOS != "js",
	openURL:       openURL,
	openPath:      openPath,
	reveal:        reveal,
}

func URL(rawURL string) error {
	return URLContext(context.Background(), rawURL)
}

func URLContext(ctx context.Context, rawURL string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return ErrInvalidTarget
	}
	switch parsed.Scheme {
	case "http", "https":
		if parsed.Hostname() == "" {
			return ErrInvalidTarget
		}
	case "mailto":
	default:
		return ErrInvalidTarget
	}
	return host.openURL(ctx, rawURL)
}

func Path(targetPath string) error {
	return PathContext(context.Background(), targetPath)
}

func PathContext(ctx context.Context, targetPath string) error {
	return withExistingPath(ctx, targetPath, host.openPath)
}

func Reveal(targetPath string) error {
	return RevealContext(context.Background(), targetPath)
}

func RevealContext(ctx context.Context, targetPath string) error {
	return withExistingPath(ctx, targetPath, host.reveal)
}

func withExistingPath(ctx context.Context, targetPath string, dispatch action) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if targetPath == "" {
		return ErrInvalidTarget
	}
	if !host.supportsPaths {
		return ErrUnsupported
	}

	absolutePath, err := filepath.Abs(targetPath)
	if err != nil {
		return err
	}
	if _, err := os.Stat(absolutePath); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return dispatch(ctx, absolutePath)
}
