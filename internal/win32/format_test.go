package win32

import (
	"bytes"
	"encoding/binary"
	"slices"
	"testing"
)

func TestUTF16LE(t *testing.T) {
	for _, text := range []string{"", "abc", "A\nB\r\n🌍"} {
		data := EncodeUTF16LE(text)
		if !bytes.HasSuffix(data, []byte{0, 0}) || DecodeUTF16LE(append(data, 1, 2)) != text {
			t.Fatalf("invalid UTF-16LE encoding for %q: %x", text, data)
		}
	}
	if got := DecodeUTF16LE([]byte{65, 0, 1}); got != "A" {
		t.Fatalf("truncated UTF-16LE: got %q", got)
	}
}

func TestCFHTML(t *testing.T) {
	for _, fragment := range []string{"", "<b>🌍 café</b>", "one" + fragmentEnd + "two"} {
		if got := DecodeCFHTML(EncodeCFHTML(fragment)); got != fragment {
			t.Fatalf("got fragment %q, want %q", got, fragment)
		}
	}
	for raw, want := range map[string]string{
		"StartFragment:0000000035\r\nEndFragment:0\r\n":                               "",
		"StartFragment:0\r\nEndFragment:1000\r\n":                                     "",
		"StartFragment:-1\r\nEndFragment:-1\r\n" + fragmentStart + "ok" + fragmentEnd: "ok",
	} {
		if got := DecodeCFHTML([]byte(raw)); got != want {
			t.Errorf("decoded %q as %q, want %q", raw, got, want)
		}
	}
}

func TestHDrop(t *testing.T) {
	header := make([]byte, 24)
	binary.LittleEndian.PutUint32(header, 24)
	binary.LittleEndian.PutUint32(header[16:], 1)
	data := append(header, EncodeUTF16LE(`C:\a #🌍.txt`)...)
	data = append(data, EncodeUTF16LE(`\\server\share\b%`)...)
	data = append(data, 0, 0)
	want := []string{"file:///C:/a%20%23%F0%9F%8C%8D.txt", "file://server/share/b%25"}
	if got := DecodeHDrop(data); !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
	for _, invalid := range [][]byte{nil, data[:20], data[:25], make([]byte, 32)} {
		if got := DecodeHDrop(invalid); len(got) != 0 {
			t.Errorf("decoded malformed drop as %q", got)
		}
	}
}
