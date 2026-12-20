package wayland

import (
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

var (
	frameRed  = color.RGBA{R: 255, A: 255}
	frameBlue = color.RGBA{B: 255, A: 255}
)

func fill(img *image.RGBA, r image.Rectangle, c color.RGBA) {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			img.SetRGBA(x, y, c)
		}
	}
}

func colorAt(img image.Image, x, y int) color.RGBA {
	return color.RGBAModel.Convert(img.At(x, y)).(color.RGBA)
}

func TestComposeFramesIgnoresMissingFrames(t *testing.T) {
	img, scale := Compose(image.Rect(0, 0, 4, 3), nil)
	if scale != 1 || img.Bounds().Size() != image.Pt(4, 3) {
		t.Errorf("empty composition: scale %v size %v", scale, img.Bounds().Size())
	}
}

func TestGrabFramesSkipsMonitorsOutsideTheArea(t *testing.T) {
	monitors := []Monitor{
		{ID: 42, Pixels: image.Rect(0, 0, 100, 50)},
		{ID: 43, Pixels: image.Rect(100, 0, 200, 50)},
	}
	var asked []uint32
	grab := func(_ context.Context, node uint32) (image.Image, error) {
		asked = append(asked, node)

		return image.NewRGBA(image.Rect(0, 0, 100, 50)), nil
	}

	frames, err := GrabFrames(context.Background(), monitors, image.Rect(10, 10, 20, 20), grab)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(asked, []uint32{42}) || len(frames) != 1 {
		t.Errorf("asked %v for %d frames, want only node 42", asked, len(frames))
	}
}

func TestGrabFramesReportsTimeouts(t *testing.T) {
	monitors := []Monitor{{ID: 42, Pixels: image.Rect(0, 0, 100, 50)}}
	ctx, cancel := context.WithTimeout(context.Background(), time.Nanosecond)
	defer cancel()
	<-ctx.Done()

	grab := func(context.Context, uint32) (image.Image, error) {
		return nil, errors.New("stalled")
	}
	_, err := GrabFrames(ctx, monitors, image.Rect(0, 0, 10, 10), grab)
	if !errors.Is(err, ErrTimeout) {
		t.Errorf("error %v, want ErrTimeout", err)
	}
}

func TestComposeScalesToTheFinestFrame(t *testing.T) {
	area := image.Rect(0, 0, 4, 2)
	coarse := image.NewRGBA(image.Rect(0, 0, 4, 2))
	fill(coarse, coarse.Bounds(), frameRed)
	fine := image.NewRGBA(image.Rect(0, 0, 8, 4))
	fill(fine, fine.Bounds(), frameBlue)

	img, scale := Compose(area, []Frame{
		{Pixels: image.Rect(0, 0, 2, 2), Img: coarse},
		{Pixels: image.Rect(2, 0, 4, 2), Img: fine},
	})
	if scale != 4 || img.Bounds().Size() != image.Pt(16, 8) {
		t.Fatalf("scale %v size %v, want 4 and 16x8", scale, img.Bounds().Size())
	}
	if colorAt(img, 0, 0) != frameRed || colorAt(img, 15, 7) != frameBlue {
		t.Errorf("corners %v %v", colorAt(img, 0, 0), colorAt(img, 15, 7))
	}
}

func TestToRGBAConvertsOtherImages(t *testing.T) {
	src := image.NewNRGBA(image.Rect(5, 5, 7, 7))
	src.SetNRGBA(5, 5, color.NRGBA{R: 255, A: 255})

	got := toRGBA(src)
	if got.Bounds() != image.Rect(0, 0, 2, 2) || colorAt(got, 0, 0) != frameRed {
		t.Errorf("converted %v pixel %v", got.Bounds(), colorAt(got, 0, 0))
	}

	rgba := image.NewRGBA(image.Rect(0, 0, 1, 1))
	if toRGBA(rgba) != rgba {
		t.Error("an origin-anchored RGBA should be reused")
	}
}

func TestGstArguments(t *testing.T) {
	got := gstArguments(42, "/tmp/out.png")
	want := []string{
		"-q", "pipewiresrc", "fd=3", "path=42", "num-buffers=1",
		"!", "videoconvert", "!", "pngenc", "!", "filesink", "location=/tmp/out.png",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("arguments %v, want %v", got, want)
	}
}

func TestTail(t *testing.T) {
	long := strings.Repeat("x", gstStderrTail) + "end\n"
	if got := tail([]byte(long)); len(got) > gstStderrTail || !strings.HasSuffix(got, "end") {
		t.Errorf("tail length %d: %q", len(got), got)
	}
	if got := tail([]byte(" short \n")); got != "short" {
		t.Errorf("tail %q", got)
	}
}

func TestDecodeFrame(t *testing.T) {
	if _, err := decodeFrame(filepath.Join(t.TempDir(), "missing.png")); err == nil {
		t.Error("decoded a missing file")
	}

	bad := filepath.Join(t.TempDir(), "bad.png")
	if err := os.WriteFile(bad, []byte("not a png"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := decodeFrame(bad); err == nil {
		t.Error("decoded garbage")
	}
}

// fakeGst installs shell scripts as the GStreamer tools. The launcher logs
// its arguments and whether fd 3 is open, then copies a PNG to location=.
type fakeGst struct {
	dir   string
	log   string
	pngIn string
}

func installFakeGst(t *testing.T, launcher, inspector string) *fakeGst {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell scripts stand in for GStreamer")
	}

	g := &fakeGst{dir: t.TempDir()}
	g.log = filepath.Join(g.dir, "launch.log")
	g.pngIn = filepath.Join(g.dir, "frame.png")

	frame := image.NewRGBA(image.Rect(0, 0, 4, 2))
	fill(frame, frame.Bounds(), frameBlue)
	file, err := os.Create(g.pngIn)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(file, frame); err != nil {
		t.Fatal(err)
	}
	file.Close()

	paths := map[string]string{}
	if launcher != "" {
		paths[GstLaunchName] = g.script(t, GstLaunchName, launcher)
	}
	if inspector != "" {
		paths[GstInspectName] = g.script(t, GstInspectName, inspector)
	}

	previous := LookGst
	LookGst = func(name string) (string, error) {
		if path, ok := paths[name]; ok {
			return path, nil
		}

		return "", errors.New("not installed: " + name)
	}
	t.Cleanup(func() { LookGst = previous })

	return g
}

func (g *fakeGst) script(t *testing.T, name, body string) string {
	t.Helper()

	path := filepath.Join(g.dir, name)
	text := "#!/bin/sh\n" + strings.NewReplacer(
		"@LOG", g.log,
		"@PNG", g.pngIn,
	).Replace(body)
	if err := os.WriteFile(path, []byte(text), 0o700); err != nil {
		t.Fatal(err)
	}

	return path
}

const gstCopyScript = `
echo "$@" > @LOG
for arg in "$@"; do
  case "$arg" in location=*) out="${arg#location=}";; esac
done
if [ ! -e /dev/fd/3 ]; then echo "fd 3 is not open" >&2; exit 3; fi
echo "$out" >> @LOG
cp @PNG "$out"
`

func TestGstGrab(t *testing.T) {
	g := installFakeGst(t, gstCopyScript, "")
	remote, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer remote.Close()

	img, err := Grab(context.Background(), remote, 42)
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Size() != image.Pt(4, 2) || colorAt(img, 1, 1) != frameBlue {
		t.Errorf("frame %v pixel %v", img.Bounds(), colorAt(img, 1, 1))
	}

	data, err := os.ReadFile(g.log)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	for _, want := range []string{"pipewiresrc", "fd=3", "path=42", "num-buffers=1", "pngenc"} {
		if !strings.Contains(lines[0], want) {
			t.Errorf("arguments %q lack %q", lines[0], want)
		}
	}
	if _, err := os.Stat(filepath.Dir(lines[1])); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("temporary directory %q was not removed: %v", filepath.Dir(lines[1]), err)
	}
}

func TestGstGrabFailures(t *testing.T) {
	tests := []struct {
		name    string
		script  string
		timeout time.Duration
		want    error
		text    string
	}{
		{
			name:   "pipeline error includes stderr",
			script: "echo 'no such node' >&2\nexit 1\n",
			text:   "no such node",
		},
		{
			name:   "no frame written",
			script: "exit 0\n",
			text:   "no frame",
		},
		{
			name:    "stuck pipeline hits the deadline",
			script:  "exec sleep 5\n",
			timeout: 100 * time.Millisecond,
			want:    ErrTimeout,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			installFakeGst(t, tt.script, "")
			remote, err := os.Open(os.DevNull)
			if err != nil {
				t.Fatal(err)
			}
			defer remote.Close()

			ctx := context.Background()
			if tt.timeout > 0 {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, tt.timeout)
				defer cancel()
			}

			start := time.Now()
			_, err = Grab(ctx, remote, 1)
			if err == nil {
				t.Fatal("grab succeeded")
			}
			if tt.want != nil && !errors.Is(err, tt.want) {
				t.Errorf("error %v, want %v", err, tt.want)
			}
			if tt.text != "" && !strings.Contains(err.Error(), tt.text) {
				t.Errorf("error %q lacks %q", err, tt.text)
			}
			if time.Since(start) > 3*time.Second {
				t.Errorf("grab took %v; the pipeline was not killed", time.Since(start))
			}
		})
	}
}

func TestGstGrabWithoutGStreamer(t *testing.T) {
	previous := LookGst
	LookGst = func(string) (string, error) { return "", errors.New("missing") }
	t.Cleanup(func() { LookGst = previous })

	_, err := Grab(context.Background(), nil, 1)
	if !errors.Is(err, ErrUnsupported) {
		t.Errorf("error %v, want ErrUnsupported", err)
	}
}

func TestGstAvailable(t *testing.T) {
	t.Run("launcher missing", func(t *testing.T) {
		previous := LookGst
		LookGst = func(string) (string, error) { return "", errors.New("missing") }
		t.Cleanup(func() { LookGst = previous })

		err := Available()
		if !errors.Is(err, ErrUnsupported) || !strings.Contains(err.Error(), GstLaunchName) {
			t.Errorf("error %v, want ErrUnsupported naming %s", err, GstLaunchName)
		}
	})

	t.Run("no inspector assumes the plugin", func(t *testing.T) {
		installFakeGst(t, "exit 0\n", "")
		if err := Available(); err != nil {
			t.Errorf("error %v", err)
		}
	})

	t.Run("plugin present", func(t *testing.T) {
		g := installFakeGst(t, "exit 0\n", "echo \"$@\" > @LOG\nexit 0\n")
		if err := Available(); err != nil {
			t.Fatalf("error %v", err)
		}
		data, _ := os.ReadFile(g.log)
		if strings.TrimSpace(string(data)) != "--exists pipewiresrc" {
			t.Errorf("inspector arguments %q", data)
		}
	})

	t.Run("plugin missing", func(t *testing.T) {
		installFakeGst(t, "exit 0\n", "exit 1\n")

		err := Available()
		if !errors.Is(err, ErrUnsupported) || !strings.Contains(err.Error(), "pipewiresrc") {
			t.Errorf("error %v, want ErrUnsupported naming pipewiresrc", err)
		}
	})
}
