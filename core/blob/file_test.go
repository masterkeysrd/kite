package blob

import (
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"
)

// countingFS counts Open calls and hides Seek and ReadAt on opened files.
type countingFS struct {
	fsys  fs.FS
	opens atomic.Int64
}

func (c *countingFS) Open(name string) (fs.File, error) {
	c.opens.Add(1)

	file, err := c.fsys.Open(name)
	if err != nil {
		return nil, err
	}

	return struct{ fs.File }{file}, nil
}

func TestNewFile(t *testing.T) {
	when := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	data := []byte("hello")

	tests := []struct {
		name     string
		file     *File
		wantType string
		wantTime time.Time
	}{
		{name: "defaults", file: NewFile(data, "a.txt", FileOptions{})},
		{
			name:     "options",
			file:     NewFile(data, "a.txt", FileOptions{Type: "Text/Plain", ModTime: when}),
			wantType: "text/plain",
			wantTime: when,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			file := tt.file
			if file.Name() != "a.txt" || file.Path() != "" || file.Size() != 5 {
				t.Errorf("Name, Path, Size = %q, %q, %d", file.Name(), file.Path(), file.Size())
			}

			if tt.file.Type() != tt.wantType {
				t.Errorf("Type() = %q, want %q", tt.file.Type(), tt.wantType)
			}

			if !tt.wantTime.IsZero() && !tt.file.ModTime().Equal(tt.wantTime) {
				t.Errorf("ModTime() = %v, want %v", tt.file.ModTime(), tt.wantTime)
			}

			if tt.wantTime.IsZero() && time.Since(tt.file.ModTime()) > time.Minute {
				t.Errorf("ModTime() = %v, want about now", tt.file.ModTime())
			}
		})
	}

	data[0] = 'J'

	if got := readAll(t, NewFile([]byte("hi"), "x", FileOptions{}).Blob); got != "hi" {
		t.Errorf("text = %q", got)
	}
}

func TestNewFileFromBlob(t *testing.T) {
	src := &source{data: digits}
	lazy := FromOpener(src.open, 10, "text/plain")

	kept := NewFileFromBlob(lazy, "kept", FileOptions{})
	retyped := NewFileFromBlob(lazy, "retyped", FileOptions{Type: "IMAGE/PNG"})
	empty := NewFileFromBlob(nil, "empty", FileOptions{})

	if kept.Type() != "text/plain" || retyped.Type() != "image/png" {
		t.Errorf("types = %q, %q", kept.Type(), retyped.Type())
	}

	if src.opens.Load() != 0 {
		t.Errorf("constructing files opened the source %d times", src.opens.Load())
	}

	if got := readAll(t, retyped.Slice(2, 4, "")); got != "23" {
		t.Errorf("retyped slice = %q, want 23", got)
	}

	if empty.Size() != 0 || empty.Name() != "empty" || empty.ModTime().IsZero() {
		t.Errorf("empty file = %d, %q, %v", empty.Size(), empty.Name(), empty.ModTime())
	}

	var nilFile *File
	if nilFile.Name() != "" || nilFile.Path() != "" || !nilFile.ModTime().IsZero() {
		t.Error("nil File methods should return zero values")
	}
}

func TestFromOSFile(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "Note.TXT")

	if err := os.WriteFile(target, []byte(digits), 0o600); err != nil {
		t.Fatal(err)
	}

	file, err := FromOSFile(target, "")
	if err != nil {
		t.Fatal(err)
	}

	if file.Name() != "Note.TXT" || file.Path() != target || file.Size() != 10 {
		t.Errorf("Name, Path, Size = %q, %q, %d", file.Name(), file.Path(), file.Size())
	}

	if file.Type() == "" || file.Type()[:5] != "text/" {
		t.Errorf("Type() = %q, want a text type", file.Type())
	}

	if file.ModTime().IsZero() {
		t.Error("ModTime() is zero")
	}

	if err := os.Remove(target); err != nil {
		t.Fatal(err)
	}

	if _, err := file.Bytes(); err == nil {
		t.Fatal("Bytes() succeeded after the file was removed; construction must be lazy")
	}

	if err := os.WriteFile(target, []byte(digits), 0o600); err != nil {
		t.Fatal(err)
	}

	slice := file.Slice(3, -2, "Application/X-Test")
	if got := readAll(t, slice); got != "34567" || slice.Type() != "application/x-test" {
		t.Errorf("slice = %q (%q), want 34567", got, slice.Type())
	}

	if got := readAll(t, file.Slice(2, 8, "").Slice(1, 3, "")); got != "34" {
		t.Errorf("nested slice = %q, want 34", got)
	}

	rc, err := file.Slice(8, 100, "").Open()
	if err != nil {
		t.Fatal(err)
	}

	rest, _ := io.ReadAll(rc)
	if string(rest) != "89" || rc.Close() != nil {
		t.Errorf("tail = %q", rest)
	}
}

func TestFromOSFileOptions(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "blob.unknownext")

	if err := os.WriteFile(target, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		mime string
		want string
	}{
		{name: "unknown extension", want: ""},
		{name: "explicit", mime: "Image/PNG", want: "image/png"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			file, err := FromOSFile(target, tt.mime)
			if err != nil {
				t.Fatal(err)
			}

			if file.Type() != tt.want {
				t.Errorf("Type() = %q, want %q", file.Type(), tt.want)
			}
		})
	}

	if _, err := FromOSFile(dir, ""); err == nil {
		t.Error("FromOSFile(directory) succeeded")
	}

	if _, err := FromOSFile(filepath.Join(dir, "missing"), ""); err == nil {
		t.Error("FromOSFile(missing) succeeded")
	}
}

func TestFromFS(t *testing.T) {
	mod := time.Date(2021, 5, 6, 7, 8, 9, 0, time.UTC)
	base := fstest.MapFS{
		"dir/page.html":  {Data: []byte(digits), ModTime: mod},
		"dir/empty.dir/": {Mode: fs.ModeDir},
	}
	fsys := &countingFS{fsys: base}

	file, err := FromFS(fsys, "dir/page.html", "")
	if err != nil {
		t.Fatal(err)
	}

	if file.Name() != "page.html" || file.Path() != "" || file.Size() != 10 {
		t.Errorf("Name, Path, Size = %q, %q, %d", file.Name(), file.Path(), file.Size())
	}

	if !file.ModTime().Equal(mod) || file.Type() != "text/html; charset=utf-8" {
		t.Errorf("ModTime, Type = %v, %q", file.ModTime(), file.Type())
	}

	statOpens := fsys.opens.Load()

	slice := file.Slice(-5, 9, "")
	if fsys.opens.Load() != statOpens {
		t.Error("Slice opened the file")
	}

	if got := readAll(t, slice); got != "5678" {
		t.Errorf("slice = %q, want 5678 (without Seek support)", got)
	}

	if fsys.opens.Load() != statOpens+1 {
		t.Errorf("opens = %d, want %d", fsys.opens.Load(), statOpens+1)
	}

	explicit, err := FromFS(base, "dir/page.html", "Text/Custom")
	if err != nil || explicit.Type() != "text/custom" {
		t.Errorf("explicit type = %q, %v", explicit.Type(), err)
	}

	if _, err := FromFS(base, "dir", ""); err == nil {
		t.Error("FromFS(directory) succeeded")
	}

	if _, err := FromFS(base, "missing", ""); err == nil {
		t.Error("FromFS(missing) succeeded")
	}

	if _, err := FromFS(nil, "x", ""); err == nil {
		t.Error("FromFS(nil) succeeded")
	}
}
