//go:build darwin

package clipboard

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/internal/darwin/appkit"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
	"golang.org/x/image/tiff"
)

func TestMapDarwinUTIs(t *testing.T) {
	got := mapDarwinUTIs([]string{
		"public.tiff",
		"public.png",
		"NSStringPboardType",
		"public.utf8-plain-text",
		"public.svg-image",
		"unknown",
		"application/custom",
	})
	want := []string{"image/png", "text/plain", "image/svg+xml"}
	if !slices.Equal(got, want) {
		t.Fatalf("formats = %v, want %v", got, want)
	}
}

func TestDarwinTypeRejectsUnknown(t *testing.T) {
	for _, mime := range []string{"image/jpeg", "application/custom", "public.png", ""} {
		if _, err := darwinType(mime); !errors.Is(err, ErrUnsupported) {
			t.Errorf("darwinType(%q) error = %v, want ErrUnsupported", mime, err)
		}
	}
}

func TestDarwinClipboard(t *testing.T) {
	img := image.NewGray(image.Rect(0, 0, 1, 1))
	img.SetGray(0, 0, color.Gray{Y: 123})
	var encodedPNG bytes.Buffer
	if err := png.Encode(&encodedPNG, img); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		mime string
		data []byte
	}{
		{"text/plain", []byte("héllo 世界 🪁\n")},
		{"text/plain", []byte{}},
		{"text/html", []byte("<p>🪁</p>")},
		{"image/png", encodedPNG.Bytes()},
		{"image/svg+xml", []byte("<svg xmlns=\"http://www.w3.org/2000/svg\"/>")},
		{"text/uri-list", []byte("file:///tmp/example%20name")},
		{"web application/custom", []byte{0, 0xff, 0}},
		{"web text/x-empty", []byte{}},
	} {
		t.Run(tc.mime, func(t *testing.T) {
			defer foundation.LockThreadWithPool()()
			pb := appkit.NewUniquePasteboard()
			defer pb.ReleaseGlobally()
			backend := darwinBackend{pasteboard: func() appkit.Pasteboard { return pb }}
			kept, err := backend.write(t.Context(), payloads{tc.mime: tc.data})
			if err != nil || !slices.Equal(kept, []string{tc.mime}) {
				t.Fatalf("write = %v, %v; want %s", kept, err, tc.mime)
			}
			formats, err := backend.listFormats(t.Context())
			if err != nil || !slices.Contains(formats, tc.mime) {
				t.Fatalf("listFormats = %v, %v", formats, err)
			}
			got, err := backend.read(t.Context(), tc.mime)
			if err != nil || !bytes.Equal(got, tc.data) {
				t.Fatalf("read = %x, %v; want %x", got, err, tc.data)
			}
		})
	}
}

func TestDarwinTIFFFallback(t *testing.T) {
	img := image.NewGray(image.Rect(0, 0, 1, 1))
	img.SetGray(0, 0, color.Gray{Y: 123})
	var encodedTIFF bytes.Buffer
	if err := tiff.Encode(&encodedTIFF, img, nil); err != nil {
		t.Fatal(err)
	}

	defer foundation.LockThreadWithPool()()
	pb := appkit.NewUniquePasteboard()
	defer pb.ReleaseGlobally()
	backend := darwinBackend{pasteboard: func() appkit.Pasteboard { return pb }}

	pb.ClearContents()
	if !pb.SetDataForType(encodedTIFF.Bytes(), "public.tiff") {
		t.Fatal("could not seed TIFF")
	}

	formats, err := backend.listFormats(t.Context())
	if err != nil || !slices.Equal(formats, []string{"image/png"}) {
		t.Fatalf("listFormats = %v, %v; want only image/png", formats, err)
	}

	data, err := backend.read(t.Context(), "image/png")
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Bounds() != img.Bounds() ||
		color.GrayModel.Convert(decoded.At(0, 0)) != img.GrayAt(0, 0) {
		t.Fatal("TIFF conversion changed pixel or dimensions")
	}
}

func TestDarwinRejectsUnknownMIME(t *testing.T) {
	defer foundation.LockThreadWithPool()()
	pb := appkit.NewUniquePasteboard()
	defer pb.ReleaseGlobally()
	backend := darwinBackend{pasteboard: func() appkit.Pasteboard { return pb }}

	_, err := backend.write(t.Context(), payloads{"application/x-raw": {1}})
	if !errors.Is(err, ErrUnsupported) {
		t.Fatalf("write error = %v, want ErrUnsupported", err)
	}

	_, err = backend.read(t.Context(), "application/x-raw")
	if !errors.Is(err, ErrUnsupported) {
		t.Fatalf("read error = %v, want ErrUnsupported", err)
	}
}

func TestDarwinCustomFormats(t *testing.T) {
	defer foundation.LockThreadWithPool()()
	pb := appkit.NewUniquePasteboard()
	defer pb.ReleaseGlobally()
	backend := darwinBackend{pasteboard: func() appkit.Pasteboard { return pb }}

	item := payloads{
		"text/plain":           []byte("plain"),
		"text/html":            []byte("<b>plain</b>"),
		"web application/json": []byte(`{"a":1}`),
		"web text/x-two":       []byte("two"),
	}

	kept, err := backend.write(t.Context(), item)
	if err != nil || !slices.Equal(kept, item.formats()) {
		t.Fatalf("write = %v, %v; want %v", kept, err, item.formats())
	}

	if _, ok := pb.DataForType("org.w3.web-custom-format.map"); !ok {
		t.Fatal("format map missing from pasteboard")
	}

	if _, ok := pb.DataForType("org.w3.web-custom-format.type-1"); !ok {
		t.Fatal("slot 1 missing from pasteboard")
	}

	formats, err := backend.listFormats(t.Context())
	want := []string{"text/html", "text/plain", "web application/json", "web text/x-two"}
	slices.Sort(formats)
	if err != nil || !slices.Equal(formats, want) {
		t.Fatalf("listFormats = %v, %v; want %v", formats, err, want)
	}

	for mime, data := range item {
		got, err := backend.read(t.Context(), mime)
		if err != nil || !bytes.Equal(got, data) {
			t.Fatalf("read %s = %q, %v; want %q", mime, got, err, data)
		}
	}

	_, err = backend.read(t.Context(), "web text/x-missing")
	if !errors.Is(err, errNotPresent) {
		t.Fatalf("read missing custom error = %v, want errNotPresent", err)
	}
}

func TestDarwinCustomFormatsIgnoreCorruptMap(t *testing.T) {
	defer foundation.LockThreadWithPool()()
	pb := appkit.NewUniquePasteboard()
	defer pb.ReleaseGlobally()
	backend := darwinBackend{pasteboard: func() appkit.Pasteboard { return pb }}
	const mapType = "org.w3.web-custom-format.map"

	for _, raw := range []string{
		`{"text/x-a":"public.png","nope":"x`,
		`{"text/x-a":"org.w3.web-custom-format.type-3"}`,
		`{"text/x-a":"public.png"}`,
	} {
		pb.ClearContents()
		pb.SetDataForType([]byte(raw), mapType)

		formats, err := backend.listFormats(t.Context())
		if err != nil || len(formats) != 0 {
			t.Fatalf("listFormats(%s) = %v, %v; want none", raw, formats, err)
		}
	}
}

func TestDarwinItemReplacement(t *testing.T) {
	defer foundation.LockThreadWithPool()()
	pb := appkit.NewUniquePasteboard()
	defer pb.ReleaseGlobally()
	backend := darwinBackend{pasteboard: func() appkit.Pasteboard { return pb }}

	for _, item := range []payloads{
		{"text/html": []byte("<b>Hello</b>"), "text/plain": []byte("Hello")},
		{"text/plain": []byte("Next")},
	} {
		kept, err := backend.write(t.Context(), item)
		if err != nil || !slices.Equal(kept, item.formats()) {
			t.Fatalf("write = %v, %v; want %v", kept, err, item.formats())
		}
		for _, mime := range item.formats() {
			got, err := backend.read(t.Context(), mime)
			if err != nil || !bytes.Equal(got, item[mime]) {
				t.Fatalf("read %s = %q, %v; want %q", mime, got, err, item[mime])
			}
		}
	}
	if _, ok := pb.DataForType("public.html"); ok {
		t.Fatal("text-only write retained HTML")
	}
}

func BenchmarkDarwinClipboardTextRoundTrip(b *testing.B) {
	defer foundation.LockThreadWithPool()()
	pb := appkit.NewUniquePasteboard()
	defer pb.ReleaseGlobally()
	backend := darwinBackend{pasteboard: func() appkit.Pasteboard { return pb }}
	text := []byte("héllo 🪁")
	for b.Loop() {
		if _, err := backend.write(b.Context(), payloads{"text/plain": text}); err != nil {
			b.Fatal(err)
		}
		got, err := backend.read(b.Context(), "text/plain")
		if err != nil || !bytes.Equal(got, text) {
			b.Fatalf("read = %q, %v", got, err)
		}
	}
}

func TestDarwinChangeCount(t *testing.T) {
	defer foundation.LockThreadWithPool()()
	pb := appkit.NewUniquePasteboard()
	defer pb.ReleaseGlobally()
	backend := darwinBackend{pasteboard: func() appkit.Pasteboard { return pb }}

	start := backend.changeCount()
	if _, err := backend.write(t.Context(), payloads{"text/plain": []byte("a")}); err != nil {
		t.Fatal(err)
	}
	written := backend.changeCount()
	if written <= start {
		t.Fatalf("change count %d after write, want more than %d", written, start)
	}
	if again := backend.changeCount(); again != written {
		t.Fatalf("reading advanced the change count: %d then %d", written, again)
	}
	if err := backend.clear(t.Context()); err != nil {
		t.Fatal(err)
	}
	if cleared := backend.changeCount(); cleared <= written {
		t.Fatalf("change count %d after clear, want more than %d", cleared, written)
	}
	formats, err := backend.listFormats(t.Context())
	if err != nil || len(formats) != 0 {
		t.Fatalf("listFormats after clear = %v, %v", formats, err)
	}
	if _, err := backend.read(t.Context(), "text/plain"); !errors.Is(err, errNotPresent) {
		t.Fatalf("read after clear error = %v, want errNotPresent", err)
	}
}
