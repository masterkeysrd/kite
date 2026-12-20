//go:build windows

package clipboard

import (
	"bytes"
	"errors"
	"testing"

	"github.com/masterkeysrd/kite/internal/win32"
)

func TestWindowsFormatRejectsUnknownMIME(t *testing.T) {
	for _, mime := range []string{"image/jpeg", "application/x-raw", "web text/x-a", ""} {
		if _, err := windowsFormat(mime); !errors.Is(err, ErrUnsupported) {
			t.Errorf("windowsFormat(%q) error = %v, want ErrUnsupported", mime, err)
		}
	}
}

func TestWindowsFormatPlainText(t *testing.T) {
	id, err := windowsFormat("text/plain")
	if err != nil || id != win32.CFUnicodeText {
		t.Fatalf("windowsFormat(text/plain) = %d, %v", id, err)
	}

	if !isWellKnownWindows("text/plain") || isWellKnownWindows("image/jpeg") {
		t.Fatal("isWellKnownWindows mismatch")
	}
}

func TestPrepareWindowsFormat(t *testing.T) {
	tests := []struct {
		name string
		mime string
		data []byte
		want error
	}{
		{name: "text", mime: "text/plain", data: []byte("a\nb")},
		{name: "unknown", mime: "image/jpeg", data: []byte{1}, want: ErrUnsupported},
		{
			name: "uri list is read only",
			mime: "text/uri-list",
			data: []byte("x"),
			want: ErrUnsupported,
		},
		{name: "empty png", mime: "image/png", data: nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			set, err := prepareWindowsFormat(tc.mime, tc.data)

			switch {
			case tc.want != nil:
				if !errors.Is(err, tc.want) {
					t.Fatalf("error = %v, want %v", err, tc.want)
				}
			case tc.name == "empty png":
				if err == nil {
					t.Fatal("empty PNG accepted")
				}
			case err != nil || set == nil:
				t.Fatalf("prepareWindowsFormat setter nil = %v, error = %v", set == nil, err)
			}
		})
	}
}

func TestWithoutEmptyCustom(t *testing.T) {
	got := withoutEmptyCustom(payloads{
		"text/plain":   {},
		"web text/x-a": {},
		"web text/x-b": []byte("b"),
	})

	if _, ok := got["web text/x-a"]; ok || len(got) != 2 {
		t.Fatalf("withoutEmptyCustom = %v", got)
	}
}

func TestDecodeWindowsFormatPNGTrimsPadding(t *testing.T) {
	png := []byte("data\x00IEND\xaeB\x60\x82")

	got := decodeWindowsFormat("image/png", append(bytes.Clone(png), 0, 0, 0))
	if !bytes.Equal(got, png) {
		t.Fatalf("decodeWindowsFormat = %q, want %q", got, png)
	}
}
