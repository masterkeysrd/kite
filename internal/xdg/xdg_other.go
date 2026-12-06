//go:build !linux

package xdg

import (
	"context"
	"errors"
)

func SystemFontPaths() (sansPaths, monoPaths []string) {
	return nil, nil
}

func FallbackFontPaths() []string {
	return nil
}

func Open(context.Context, string) error {
	return errors.ErrUnsupported
}

func Reveal(context.Context, string) error {
	return errors.ErrUnsupported
}
