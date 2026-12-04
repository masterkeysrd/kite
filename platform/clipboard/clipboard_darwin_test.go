//go:build darwin

package clipboard

import (
	"bytes"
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
	got := mapDarwinUTIs([]string{"public.tiff", "public.png", "NSStringPboardType", "public.utf8-plain-text", "unknown", "application/custom"})
	want := []string{"image/tiff", "image/png", "text/plain", "application/custom"}
	if !slices.Equal(got, want) {
		t.Fatalf("formats = %v, want %v", got, want)
	}
}

func TestDarwinClipboard(t *testing.T) {
	img := image.NewGray(image.Rect(0, 0, 1, 1))
	img.SetGray(0, 0, color.Gray{Y: 123})
	var encodedPNG, encodedTIFF bytes.Buffer
	if err := png.Encode(&encodedPNG, img); err != nil {
		t.Fatal(err)
	}
	if err := tiff.Encode(&encodedTIFF, img, nil); err != nil {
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
		{"image/jpeg", []byte{0xff, 0xd8}},
		{"image/gif", []byte("GIF89a")},
		{"image/webp", []byte("RIFF")},
		{"image/tiff", encodedTIFF.Bytes()},
		{"text/uri-list", []byte("file:///tmp/example%20name")},
		{"application/custom", []byte{0, 0xff, 0}},
	} {
		t.Run(tc.mime, func(t *testing.T) {
			defer foundation.LockThreadWithPool()()
			pb := appkit.NewUniquePasteboard()
			defer pb.ReleaseGlobally()
			backend := darwinBackend{pasteboard: func() appkit.Pasteboard { return pb }}
			if err := backend.write(t.Context(), tc.mime, tc.data); err != nil {
				t.Fatal(err)
			}
			formats, err := backend.listFormats(t.Context())
			if err != nil || !slices.Contains(formats, tc.mime) {
				t.Fatalf("listFormats = %v, %v", formats, err)
			}
			got, err := backend.read(t.Context(), tc.mime)
			if err != nil || !bytes.Equal(got, tc.data) {
				t.Fatalf("read = %x, %v; want %x", got, err, tc.data)
			}
			if tc.mime == "image/tiff" {
				if !slices.Contains(formats, "image/png") {
					t.Fatalf("PNG missing from %v", formats)
				}
				data, err := backend.read(t.Context(), "image/png")
				if err != nil {
					t.Fatal(err)
				}
				decoded, err := png.Decode(bytes.NewReader(data))
				if err != nil {
					t.Fatal(err)
				}
				if decoded.Bounds() != img.Bounds() || color.GrayModel.Convert(decoded.At(0, 0)) != img.GrayAt(0, 0) {
					t.Fatal("TIFF conversion changed pixel or dimensions")
				}
			}
		})
	}
}

func BenchmarkDarwinClipboardTextRoundTrip(b *testing.B) {
	defer foundation.LockThreadWithPool()()
	pb := appkit.NewUniquePasteboard()
	defer pb.ReleaseGlobally()
	backend := darwinBackend{pasteboard: func() appkit.Pasteboard { return pb }}
	text := []byte("héllo 🪁")
	for b.Loop() {
		if err := backend.write(b.Context(), "text/plain", text); err != nil {
			b.Fatal(err)
		}
		got, err := backend.read(b.Context(), "text/plain")
		if err != nil || !bytes.Equal(got, text) {
			b.Fatalf("read = %q, %v", got, err)
		}
	}
}
