//go:build darwin || linux || windows

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"testing/synctest"
	"time"

	"github.com/masterkeysrd/kite/x/osdrive"
)

func TestUsage(t *testing.T) {
	for _, args := range [][]string{
		nil,
		{"-out", "p", "extra"},
		{"-out", "p", "-bad"},
		{"-out", "p", "-lock="},
		{"-out", "p", "-window", "1", "-display", "2"},
		{"-out", "p", "-window", "0"},
		{"-out", "p", "-window", "a"},
		{"-out", "p", "-display", "-1"},
		{"-out", "p", "-display", "4294967296"},
		{"-out", "p", "-mode", "window"},
		{"-out", "p", "-window", "2", "-mode="},
		{"-out", "p", "-window", "2", "-mode", "bad"},
		{"-out", "p", "-region", "1,2,3"},
		{"-out", "p", "-region", "NaN,0,1,2"},
		{"-out", "p", "-region", "0,0,0,2"},
		{"-out", "p", "-region", "0,0,1,-2"},
	} {
		var out bytes.Buffer
		c := command{take: unexpectedCapture(t)}
		if code := c.run(args, &out); code != 2 {
			t.Fatalf("%q: exit %d", args, code)
		}
		checkFailure(t, &out, "usage")
	}
}

func TestTargets(t *testing.T) {
	for _, tc := range []struct {
		args    []string
		window  osdrive.WindowID
		display osdrive.DisplayID
		mode    osdrive.CaptureMode
	}{
		{},
		{args: []string{"-display", "9"}, display: 9},
		{args: []string{"-window", "2"}, window: 2},
		{args: []string{"-window", "2", "-mode", "window"}, window: 2},
		{args: []string{"-window", "2", "-mode", "frame"}, window: 2, mode: osdrive.WithFrame},
		{args: []string{"-window", "2", "-mode", "screen"}, window: 2, mode: osdrive.OnScreen},
	} {
		r, err := parse(append(tc.args, "-out", "p"))
		wrongTarget := r.window != tc.window || r.display != tc.display
		if err != nil || wrongTarget || r.opts.Mode != tc.mode {
			t.Errorf("%q: %+v, %v", tc.args, r, err)
		}
	}
}

func TestCaptureOutput(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "out.png")
	args := []string{"-out", path, "-lock", filepath.Join(dir, "lock"), "-region", "-1.5,2,3,4"}
	c := command{wait: lockWait, take: func(r request) (osdrive.Capture, error) {
		want := osdrive.Rect{
			Origin: osdrive.Point{X: -1.5, Y: 2},
			Size:   osdrive.Size{Width: 3, Height: 4},
		}
		if r.opts.Region != want {
			t.Errorf("region: %+v", r.opts.Region)
		}
		want.Origin.X = 10

		return osdrive.Capture{
			Image:  image.NewRGBA(image.Rect(0, 0, 6, 8)),
			Bounds: want,
			Scale:  2,
		}, nil
	}}
	var out bytes.Buffer
	code := c.run(args, &out)
	if c.file != nil {
		defer c.file.Close()
	}
	want := `{"bounds":{"x":10,"y":2,"width":3,"height":4},"scale":2,"width":6,"height":8}`
	if code != 0 || out.String() != want+"\n" {
		t.Fatalf("exit %d: %s", code, &out)
	}

	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	img, err := png.Decode(file)
	if err != nil || img.Bounds().Size() != image.Pt(6, 8) {
		t.Fatalf("PNG: %v, %v", img, err)
	}
}

func TestFailure(t *testing.T) {
	for _, tc := range []struct {
		err  error
		kind string
		code int
	}{
		{err: errors.New("failure"), kind: "other", code: 1},
		{err: osdrive.ErrPermission, kind: "permission", code: 3},
		{err: osdrive.ErrNotFound, kind: "not_found", code: 4},
		{err: osdrive.ErrTimeout, kind: "timeout", code: 5},
		{err: osdrive.ErrUnsupported, kind: "unsupported", code: 6},
	} {
		dir := t.TempDir()
		args := []string{"-out", filepath.Join(dir, "out.png"), "-lock", filepath.Join(dir, "lock")}
		c := command{wait: lockWait, take: func(request) (osdrive.Capture, error) {
			return osdrive.Capture{}, fmt.Errorf("wrapped: %w", tc.err)
		}}
		var out bytes.Buffer
		code := c.run(args, &out)
		if c.file != nil {
			c.file.Close()
		}
		if code != tc.code {
			t.Errorf("%s: exit %d, want %d", tc.kind, code, tc.code)
		}
		checkFailure(t, &out, tc.kind)
	}
}

func TestProcessLock(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "lock")
	args := []string{"-lock", path, "-out", filepath.Join(dir, "p")}
	owner := command{wait: lockWait, take: func(request) (osdrive.Capture, error) {
		return osdrive.Capture{}, osdrive.ErrPermission
	}}
	var out bytes.Buffer
	if code := owner.run(args, &out); code != exitPermission || owner.file == nil {
		t.Fatalf("first invocation: %s", &out)
	}
	info, err := os.Stat(path)
	mode := os.FileMode(0o600)
	if runtime.GOOS == "windows" {
		mode = 0o666 // Windows reports writable files without POSIX permission bits.
	}
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != mode {
		t.Fatalf("lock file: %v, %v", info, err)
	}

	synctest.Test(t, func(t *testing.T) {
		const wait = 25 * time.Millisecond // Exercise multiple polls in virtual time.
		other := command{wait: wait, take: unexpectedCapture(t)}
		var refusal bytes.Buffer
		start := time.Now()
		if code := other.run(args, &refusal); code != exitTimeout || time.Since(start) != wait {
			t.Fatalf("second invocation: %s after %v", &refusal, time.Since(start))
		}
		checkFailure(t, &refusal, "timeout")
	})

	synctest.Test(t, func(t *testing.T) {
		done := make(chan error, 1)
		go func() {
			next, err := acquire(path, time.Second)
			if next != nil {
				next.Close()
			}
			done <- err
		}()
		synctest.Wait()
		if len(done) != 0 {
			t.Error("contender did not wait for process exit")
		}
		if err := owner.file.Close(); err != nil {
			t.Fatal(err)
		}
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	})
}

func TestLockRejectsSymlink(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "link")
	if err := os.Symlink(filepath.Join(dir, "target"), path); err != nil {
		if runtime.GOOS == "windows" && errors.Is(err, os.ErrPermission) {
			t.Skipf("symlink creation requires Developer Mode: %v", err)
		}
		t.Fatal(err)
	}
	if f, err := acquire(path, time.Second); err == nil {
		f.Close()
		t.Fatal("followed symlink")
	}
}

func unexpectedCapture(t *testing.T) func(request) (osdrive.Capture, error) {
	return func(request) (osdrive.Capture, error) {
		t.Error("unexpected capture")

		return osdrive.Capture{}, osdrive.ErrUnsupported
	}
}

func checkFailure(t *testing.T, out *bytes.Buffer, kind string) {
	t.Helper()
	var msg struct{ Error, Kind string }
	if err := json.Unmarshal(out.Bytes(), &msg); err != nil || msg.Kind != kind || msg.Error == "" {
		t.Fatalf("expected %s, got %q", kind, out.String())
	}
	if bytes.Count(out.Bytes(), []byte{'\n'}) != 1 || !bytes.HasSuffix(out.Bytes(), []byte{'\n'}) {
		t.Fatalf("expected one line, got %q", out.String())
	}
}
