package blob

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"os"
	"path"
	"path/filepath"
	"time"
)

// FileOptions configures [NewFile] and [NewFileFromBlob].
type FileOptions struct {
	// Type is the MIME type, normalized through [NormalizeType].
	Type string

	// ModTime is the modification time. The zero value means time.Now().
	ModTime time.Time
}

// File is a [Blob] with a name, a modification time and, for files on disk,
// the OS path.
type File struct {
	*Blob

	name    string
	modTime time.Time
	path    string
}

// NewFile returns a file holding a copy of data.
func NewFile(data []byte, name string, opts FileOptions) *File {
	return NewFileFromBlob(FromBytes(data, ""), name, opts)
}

// NewFileFromBlob returns a file that shares the bytes of b without copying
// them. A nil b gives an empty file. Without a Type option the file keeps the
// type of b.
func NewFileFromBlob(b *Blob, name string, opts FileOptions) *File {
	if b == nil {
		b = &Blob{}
	}

	if opts.Type != "" {
		b = b.Slice(0, b.Size(), opts.Type)
	}

	if opts.ModTime.IsZero() {
		opts.ModTime = time.Now()
	}

	return &File{Blob: b, name: name, modTime: opts.ModTime}
}

// FromOSFile returns a lazy file for the regular file at path. It stats the
// file but reads no bytes until the file is opened. The type comes from
// mimeType or, when that is empty, from the file extension.
func FromOSFile(osPath, mimeType string) (*File, error) {
	info, err := os.Stat(osPath)
	if err != nil {
		return nil, err
	}

	if info.IsDir() {
		return nil, fmt.Errorf("blob: %s is a directory", osPath)
	}

	open := func() (io.ReadCloser, error) {
		return os.Open(osPath)
	}

	name := filepath.Base(osPath)
	typ := fileType(name, mimeType)

	return &File{
		Blob:    FromOpener(open, info.Size(), typ),
		name:    name,
		modTime: info.ModTime(),
		path:    osPath,
	}, nil
}

// FromFS returns a lazy file for the regular file called name in fsys. It
// stats the file but reads no bytes until the file is opened. The type comes
// from mimeType or, when that is empty, from the file extension.
func FromFS(fsys fs.FS, name, mimeType string) (*File, error) {
	if fsys == nil {
		return nil, errors.New("blob: nil file system")
	}

	info, err := fs.Stat(fsys, name)
	if err != nil {
		return nil, err
	}

	if info.IsDir() {
		return nil, fmt.Errorf("blob: %s is a directory", name)
	}

	open := func() (io.ReadCloser, error) {
		return fsys.Open(name)
	}

	base := path.Base(name)
	typ := fileType(base, mimeType)

	return &File{
		Blob:    FromOpener(open, info.Size(), typ),
		name:    base,
		modTime: info.ModTime(),
	}, nil
}

// Name returns the file's base name.
func (f *File) Name() string {
	if f == nil {
		return ""
	}

	return f.name
}

// ModTime returns the last modification time.
func (f *File) ModTime() time.Time {
	if f == nil {
		return time.Time{}
	}

	return f.modTime
}

// Path returns the OS path for files created by [FromOSFile], else "".
func (f *File) Path() string {
	if f == nil {
		return ""
	}

	return f.path
}

// fileType picks the explicit type when given, else guesses from the name.
func fileType(name, mimeType string) string {
	if mimeType != "" {
		return NormalizeType(mimeType)
	}

	return NormalizeType(mime.TypeByExtension(filepath.Ext(name)))
}
