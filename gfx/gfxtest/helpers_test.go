package gfxtest_test

import (
	"context"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
)

func runApp(t *testing.T, app *gfx.App) func() error {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- app.Run(context.Background()) }()
	return func() error {
		t.Helper()
		app.Quit()
		select {
		case err := <-done:
			return err
		case <-time.After(5 * time.Second):
			t.Fatal("Run did not return after Quit")
			return nil
		}
	}
}

func waitOpened(t *testing.T, fp *gfxtest.FakePlatform) *gfxtest.FakeWindow {
	t.Helper()
	select {
	case w := <-fp.Opened():
		return w
	case <-time.After(5 * time.Second):
		t.Fatal("surface did not open on the fake platform")
		return nil
	}
}

func eventually(t *testing.T, cond func() bool, what string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(time.Millisecond)
	}
}
