package kitedrive

import (
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/x/osdrive"
)

func TestCaptureErrors(t *testing.T) {
	for _, tc := range []struct {
		kind string
		want error
	}{
		{kind: "permission", want: osdrive.ErrPermission},
		{kind: "not_found", want: osdrive.ErrNotFound},
		{kind: "timeout", want: osdrive.ErrTimeout},
		{kind: "unsupported", want: osdrive.ErrUnsupported},
		{kind: "usage"},
		{kind: "other"},
	} {
		msg := fmt.Sprintf(`{"kind":%q,"error":"example"}`, tc.kind)
		_, err := decodeCapture([]byte(msg), "", errors.New("exit failure"))
		if err == nil || !strings.Contains(err.Error(), "example") {
			t.Errorf("%s lost its diagnostic: %v", tc.kind, err)
		}
		if tc.want != nil && !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", tc.kind, err, tc.want)
		}
	}
}

func TestDecodeCapture(t *testing.T) {
	path := filepath.Join(t.TempDir(), "capture.png")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	err = png.Encode(f, image.NewRGBA(image.Rect(0, 0, 8, 6)))
	if err := errors.Join(err, f.Close()); err != nil {
		t.Fatal(err)
	}

	msg := `{"bounds":{"x":-2,"y":1.5,"width":4,"height":3},"scale":2,"width":8,"height":6}`
	shot, err := decodeCapture([]byte(msg), path, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := osdrive.Rect{
		Origin: osdrive.Point{X: -2, Y: 1.5},
		Size:   osdrive.Size{Width: 4, Height: 3},
	}
	if shot.Bounds != want || shot.Scale != 2 || shot.Image.Bounds().Size() != image.Pt(8, 6) {
		t.Errorf("unexpected screenshot: %+v", shot)
	}
	for _, invalid := range []string{"bad JSON", `{}`, strings.Replace(msg, `:8`, `:9`, 1)} {
		if _, err := decodeCapture([]byte(invalid), path, nil); err == nil {
			t.Errorf("accepted %q", invalid)
		}
	}
}

func TestCaptureToolBuild(t *testing.T) {
	var c captureTool
	if err := c.build(t.Context()); err != nil {
		t.Fatal(err)
	}
	path := c.binary
	defer os.RemoveAll(filepath.Dir(path))

	const usage = 2 // Documented exit code for invalid flags.
	data, err := exec.CommandContext(t.Context(), path, "-invalid").Output()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != usage || len(exit.Stderr) != 0 {
		t.Fatalf("expected a silent usage exit, got %v", err)
	}
	if !strings.Contains(string(data), `"kind":"usage"`) || strings.Count(string(data), "\n") != 1 {
		t.Fatalf("unexpected stdout: %q", data)
	}

	for range 2 {
		_, err := c.run(t.Context(), []string{"-window", "invalid"}, osdrive.Rect{})
		if err == nil || !strings.Contains(err.Error(), "usage") || c.binary != path {
			t.Fatalf("expected usage from cached tool, got %q: %v", c.binary, err)
		}
	}
}
