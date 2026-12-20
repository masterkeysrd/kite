package blob

import (
	"bytes"
	"errors"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

const digits = "0123456789"

// source counts opens and bytes read from a shared payload.
type source struct {
	data   string
	opens  atomic.Int64
	read   atomic.Int64
	noSeek bool
}

// countingReader reads from a source and reports every byte it serves.
type countingReader struct {
	*strings.Reader
	src *source
}

// seekingReader is a countingReader that also supports Seek.
type seekingReader struct {
	countingReader
}

func (r countingReader) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	r.src.read.Add(int64(n))

	return n, err
}

func (r countingReader) Close() error { return nil }

func (s *source) open() (io.ReadCloser, error) {
	s.opens.Add(1)

	reader := countingReader{Reader: strings.NewReader(s.data), src: s}
	if s.noSeek {
		return reader, nil
	}

	return seekingReader{countingReader: reader}, nil
}

func (r seekingReader) Seek(offset int64, whence int) (int64, error) {
	return r.Reader.Seek(offset, whence)
}

// variants returns blobs that all hold digits, one per backing.
func variants() map[string]*Blob {
	seek := &source{data: digits}
	noSeek := &source{data: digits, noSeek: true}
	lazyHead := FromReaderAt(strings.NewReader("0123"), 4, "")
	lazyTail := FromOpener((&source{data: "56789"}).open, 5, "")

	return map[string]*Blob{
		"memory":       FromString(digits, ""),
		"readerAt":     FromReaderAt(strings.NewReader(digits), int64(len(digits)), ""),
		"opener":       FromOpener(seek.open, int64(len(digits)), ""),
		"openerNoSeek": FromOpener(noSeek.open, int64(len(digits)), ""),
		"concatLazy":   Concat([]*Blob{lazyHead, nil, FromString("4", ""), lazyTail}, ""),
		"concatMemory": Concat([]*Blob{
			FromString("012", ""),
			FromString("3456", ""),
			FromString("789", ""),
		}, ""),
	}
}

func readAll(t *testing.T, b *Blob) string {
	t.Helper()

	got, err := b.Text()
	if err != nil {
		t.Fatalf("Text() error = %v", err)
	}

	return got
}

func TestZeroAndNilBlob(t *testing.T) {
	for name, b := range map[string]*Blob{"zero": {}, "nil": nil} {
		t.Run(name, func(t *testing.T) {
			if b.Size() != 0 || b.Type() != "" {
				t.Errorf("Size, Type = %d, %q; want 0, empty", b.Size(), b.Type())
			}

			data, err := b.Bytes()
			if err != nil || data == nil || len(data) != 0 {
				t.Errorf("Bytes() = %v, %v; want empty non-nil slice", data, err)
			}

			if got := readAll(t, b.Slice(1, 5, "A/B")); got != "" {
				t.Errorf("Slice text = %q, want empty", got)
			}

			rc, err := b.Open()
			if err != nil {
				t.Fatalf("Open() error = %v", err)
			}

			rest, _ := io.ReadAll(rc)
			if len(rest) != 0 || rc.Close() != nil {
				t.Errorf("Open() read %q, want empty", rest)
			}

			var buf bytes.Buffer
			if n, err := b.WriteTo(&buf); n != 0 || err != nil {
				t.Errorf("WriteTo() = %d, %v; want 0, nil", n, err)
			}
		})
	}
}

func TestConstructors(t *testing.T) {
	tests := []struct {
		name     string
		blob     *Blob
		wantText string
		wantType string
	}{
		{
			name:     "bytes",
			blob:     FromBytes([]byte("hi"), "Text/Plain"),
			wantText: "hi",
			wantType: "text/plain",
		},
		{name: "string", blob: FromString("héllo", ""), wantText: "héllo"},
		{name: "invalid type", blob: FromString("x", "té"), wantText: "x"},
		{name: "nil readerAt", blob: FromReaderAt(nil, 5, "a/b"), wantType: "a/b"},
		{name: "negative readerAt", blob: FromReaderAt(strings.NewReader("abc"), -1, "")},
		{name: "nil opener", blob: FromOpener(nil, 5, "")},
		{name: "negative opener", blob: FromOpener((&source{data: "abc"}).open, -4, "")},
		{name: "concat nils", blob: Concat([]*Blob{nil, {}, nil}, "A/B"), wantType: "a/b"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := readAll(t, tt.blob); got != tt.wantText {
				t.Errorf("text = %q, want %q", got, tt.wantText)
			}

			if tt.blob.Type() != tt.wantType {
				t.Errorf("Type() = %q, want %q", tt.blob.Type(), tt.wantType)
			}

			if tt.blob.Size() != int64(len(tt.wantText)) {
				t.Errorf("Size() = %d, want %d", tt.blob.Size(), len(tt.wantText))
			}
		})
	}
}

func TestImmutability(t *testing.T) {
	input := []byte("abc")
	b := FromBytes(input, "")
	input[0] = 'X'

	if got := readAll(t, b); got != "abc" {
		t.Fatalf("mutating FromBytes input changed blob to %q", got)
	}

	out, err := b.Bytes()
	if err != nil {
		t.Fatal(err)
	}

	out[1] = 'Y'

	if got := readAll(t, b); got != "abc" {
		t.Fatalf("mutating Bytes() result changed blob to %q", got)
	}

	slice := b.Slice(0, 2, "")
	out, _ = slice.Bytes()
	out = append(out, 'Z')
	_ = out

	if got := readAll(t, b); got != "abc" {
		t.Fatalf("appending to slice bytes changed blob to %q", got)
	}

	joined := Concat([]*Blob{b, FromString("d", "")}, "")
	if got := readAll(t, joined); got != "abcd" {
		t.Fatalf("Concat text = %q, want abcd", got)
	}
}

func TestSlice(t *testing.T) {
	tests := []struct {
		name       string
		start, end int64
		want       string
	}{
		{name: "middle", start: 2, end: 5, want: "234"},
		{name: "all", start: 0, end: 10, want: digits},
		{name: "negative both", start: -3, end: -1, want: "78"},
		{name: "negative start only", start: -4, end: 10, want: "6789"},
		{name: "negative beyond start", start: -100, end: 3, want: "012"},
		{name: "end beyond size", start: 5, end: 100, want: "56789"},
		{name: "start after end", start: 7, end: 3, want: ""},
		{name: "start beyond size", start: 20, end: 30, want: ""},
		{name: "empty range", start: 4, end: 4, want: ""},
		{name: "negative end beyond", start: 2, end: -100, want: ""},
	}

	for variant, blob := range variants() {
		for _, tt := range tests {
			t.Run(variant+"/"+tt.name, func(t *testing.T) {
				got := blob.Slice(tt.start, tt.end, "")
				if text := readAll(t, got); text != tt.want {
					t.Errorf("Slice(%d, %d) = %q, want %q", tt.start, tt.end, text, tt.want)
				}

				if got.Size() != int64(len(tt.want)) {
					t.Errorf("Size() = %d, want %d", got.Size(), len(tt.want))
				}
			})
		}
	}
}

func TestSliceNestedAndType(t *testing.T) {
	for variant, blob := range variants() {
		t.Run(variant, func(t *testing.T) {
			typed := Concat([]*Blob{blob}, "Text/Plain")
			if typed.Type() != "text/plain" {
				t.Fatalf("Type() = %q", typed.Type())
			}

			if got := typed.Slice(1, 8, "").Type(); got != "" {
				t.Errorf("omitted content type = %q, want empty", got)
			}

			if got := typed.Slice(1, 8, "IMAGE/PNG").Type(); got != "image/png" {
				t.Errorf("content type = %q, want image/png", got)
			}

			if got := typed.Slice(1, 8, "bad\x01").Type(); got != "" {
				t.Errorf("invalid content type = %q, want empty", got)
			}

			nested := typed.Slice(2, 9, "").Slice(1, -1, "").Slice(1, 3, "")
			if got := readAll(t, nested); got != "45" {
				t.Errorf("nested slice = %q, want 45", got)
			}

			if got := readAll(t, blob.Slice(2, 9, "").Slice(-3, 100, "")); got != "678" {
				t.Errorf("negative nested slice = %q, want 678", got)
			}
		})
	}
}

func TestSliceIsLazy(t *testing.T) {
	src := &source{data: digits}
	b := FromOpener(src.open, int64(len(digits)), "")
	sliced := b.Slice(3, 6, "").Slice(1, 3, "")

	if src.opens.Load() != 0 {
		t.Fatalf("Slice opened the source %d times", src.opens.Load())
	}

	if got := readAll(t, sliced); got != "45" {
		t.Fatalf("text = %q, want 45", got)
	}

	if src.opens.Load() != 1 || src.read.Load() != 2 {
		t.Errorf("opens, read = %d, %d; want 1, 2", src.opens.Load(), src.read.Load())
	}
}

func TestOpenerErrors(t *testing.T) {
	boom := errors.New("boom")
	failing := FromOpener(func() (io.ReadCloser, error) { return nil, boom }, 3, "")

	if _, err := failing.Bytes(); !errors.Is(err, boom) {
		t.Errorf("Bytes() error = %v, want boom", err)
	}

	if _, err := Concat([]*Blob{FromString("a", ""), failing}, "").Bytes(); !errors.Is(err, boom) {
		t.Errorf("Concat Bytes() error = %v, want boom", err)
	}

	if _, err := failing.WriteTo(io.Discard); !errors.Is(err, boom) {
		t.Errorf("WriteTo() error = %v, want boom", err)
	}

	short := FromOpener((&source{data: "ab"}).open, 5, "")
	if _, err := short.Bytes(); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("short Bytes() error = %v, want unexpected EOF", err)
	}
}

func TestWriteTo(t *testing.T) {
	for variant, blob := range variants() {
		t.Run(variant, func(t *testing.T) {
			var buf bytes.Buffer

			n, err := blob.WriteTo(&buf)
			if err != nil || n != int64(len(digits)) || buf.String() != digits {
				t.Errorf("WriteTo = %d, %v, %q", n, err, buf.String())
			}

			buf.Reset()

			n, err = blob.Slice(3, -2, "").WriteTo(&buf)
			if err != nil || n != 5 || buf.String() != "34567" {
				t.Errorf("slice WriteTo = %d, %v, %q", n, err, buf.String())
			}
		})
	}

	var _ io.WriterTo = FromString("x", "")
}

func TestConcurrentUse(t *testing.T) {
	for variant, blob := range variants() {
		t.Run(variant, func(t *testing.T) {
			var wg sync.WaitGroup

			for i := range 16 {
				wg.Go(func() { exerciseBlob(t, blob, int64(i%5)) })
			}

			wg.Wait()
		})
	}
}

// exerciseBlob slices, opens and copies blob, reporting any mismatch.
func exerciseBlob(t *testing.T, blob *Blob, start int64) {
	t.Helper()

	want := digits[start : start+4]

	text, err := blob.Slice(start, start+4, "").Text()
	if err != nil || text != want {
		t.Errorf("Slice text = %q, %v; want %q", text, err, want)
	}

	rc, err := blob.Open()
	if err != nil {
		t.Errorf("Open() error = %v", err)

		return
	}

	all, err := io.ReadAll(rc)
	if err != nil || string(all) != digits || rc.Close() != nil {
		t.Errorf("Open() read %q, %v", all, err)
	}

	data, err := blob.Bytes()
	if err != nil || string(data) != digits {
		t.Errorf("Bytes() = %q, %v", data, err)
	}
}

func TestOpenStartsAtZeroEachTime(t *testing.T) {
	b := FromString(digits, "")

	for i := range 2 {
		rc, err := b.Open()
		if err != nil {
			t.Fatal(err)
		}

		head := make([]byte, 3)
		if _, err := io.ReadFull(rc, head); err != nil || string(head) != "012" {
			t.Errorf("open %d head = %q, %v", i, head, err)
		}

		_ = rc.Close()
	}
}

func TestCoreBlobImportsOnlyStdlib(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}

	fset := token.NewFileSet()

	for _, file := range files {
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}

		parsed, err := parser.ParseFile(fset, file, src, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}

		for _, spec := range parsed.Imports {
			path, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				t.Fatal(err)
			}

			first, _, _ := strings.Cut(path, "/")
			if strings.Contains(first, ".") {
				t.Errorf("%s imports non-stdlib package %q", file, path)
			}
		}
	}
}
