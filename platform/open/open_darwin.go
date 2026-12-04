//go:build darwin

package open

import (
	"context"
	"errors"

	"github.com/masterkeysrd/kite/internal/darwin/appkit"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
)

func openURL(_ context.Context, rawURL string) error {
	return workspaceOpen(rawURL, foundation.NewURL)
}

func openPath(_ context.Context, absolutePath string) error {
	return workspaceOpen(absolutePath, foundation.NewFileURL)
}

func workspaceOpen(target string, makeURL func(string) foundation.URL) error {
	defer foundation.LockThreadWithPool()()
	workspace, err := appkit.SharedWorkspace()
	if err != nil {
		return err
	}
	if !workspace.OpenURL(makeURL(target)) {
		return errors.New("open: workspace could not open target")
	}
	return nil
}

func reveal(_ context.Context, absolutePath string) error {
	defer foundation.LockThreadWithPool()()
	workspace, err := appkit.SharedWorkspace()
	if err != nil {
		return err
	}
	return workspace.SelectFileInFinder(foundation.NewFileURL(absolutePath))
}
