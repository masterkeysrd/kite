package blob

import (
	"bytes"
	"errors"
	"io"
	"slices"
)

// backing identifies how a Blob stores its bytes. The zero value is memory,
// so the zero Blob is an empty in-memory blob.
type backing uint8

const (
	backingMemory backing = iota
	backingReaderAt
	backingOpener
	backingConcat
)

// Blob is an immutable, typed sequence of bytes.
//
// Bytes live in memory or behind a lazy io.ReaderAt, opener function or list
// of other blobs. The zero value and a nil *Blob are valid empty blobs, and
// every method is safe for concurrent use.
type Blob struct {
	typ  string
	kind backing
	size int64

	mem    []byte
	reader io.ReaderAt
	open   func() (io.ReadCloser, error)
	offset int64
	parts  []*Blob
}

var _ io.WriterTo = (*Blob)(nil)

// FromBytes returns a blob holding a copy of data, so later changes to data
// never affect the blob. The mimeType goes through [NormalizeType]; "" means
// the type is unknown.
func FromBytes(data []byte, mimeType string) *Blob {
	return &Blob{
		typ:  NormalizeType(mimeType),
		size: int64(len(data)),
		mem:  slices.Clone(data),
	}
}

// FromString returns a blob holding the UTF-8 bytes of text. The mimeType goes
// through [NormalizeType]; "" means the type is unknown.
func FromString(text, mimeType string) *Blob {
	return &Blob{
		typ:  NormalizeType(mimeType),
		size: int64(len(text)),
		mem:  []byte(text),
	}
}

// FromReaderAt returns a lazy blob over the first size bytes of r. A negative
// size counts as zero and a nil r gives an empty blob. The mimeType goes
// through [NormalizeType]; "" means the type is unknown.
func FromReaderAt(r io.ReaderAt, size int64, mimeType string) *Blob {
	typ := NormalizeType(mimeType)

	if r == nil || size <= 0 {
		return &Blob{typ: typ}
	}

	return &Blob{
		typ:    typ,
		kind:   backingReaderAt,
		size:   size,
		reader: r,
	}
}

// FromOpener returns a lazy blob of size bytes produced by open. The function
// is called once per [Blob.Open] and must return a reader that starts at the
// first byte. A negative size counts as zero and a nil open gives an empty
// blob. The mimeType goes through [NormalizeType]; "" means the type is
// unknown.
func FromOpener(open func() (io.ReadCloser, error), size int64, mimeType string) *Blob {
	typ := NormalizeType(mimeType)

	if open == nil || size <= 0 {
		return &Blob{typ: typ}
	}

	return &Blob{
		typ:  typ,
		kind: backingOpener,
		size: size,
		open: open,
	}
}

// Concat returns a blob made of parts in order. Nil and empty parts are
// skipped. Lazy parts stay lazy; when every part is in memory they are joined
// into one buffer. The mimeType goes through [NormalizeType]; "" means the
// type is unknown.
func Concat(parts []*Blob, mimeType string) *Blob {
	kept := make([]*Blob, 0, len(parts))

	for _, part := range parts {
		if part.Size() == 0 {
			continue
		}

		if part.kind == backingConcat {
			kept = append(kept, part.parts...)

			continue
		}

		kept = append(kept, part)
	}

	return newConcat(kept, NormalizeType(mimeType))
}

// Size returns the number of bytes in the blob.
func (b *Blob) Size() int64 {
	if b == nil {
		return 0
	}

	return b.size
}

// Type returns the normalized MIME type, or "" when it is unknown.
func (b *Blob) Type() string {
	if b == nil {
		return ""
	}

	return b.typ
}

// Slice returns the bytes in [start, end) as a new blob without copying lazy
// data.
//
// Negative offsets count from the end and both offsets are clamped to the
// blob, as in the File API. The result has the type contentType normalized
// through [NormalizeType]; "" means the type is unknown.
func (b *Blob) Slice(start, end int64, contentType string) *Blob {
	typ := NormalizeType(contentType)
	size := b.Size()
	from := clampOffset(start, size)
	to := clampOffset(end, size)

	if to <= from {
		return &Blob{typ: typ}
	}

	span := to - from
	out := &Blob{typ: typ, kind: b.kind, size: span}

	switch b.kind {
	case backingMemory:
		out.mem = b.mem[from:to:to]
	case backingReaderAt:
		out.reader = b.reader
		out.offset = b.offset + from
	case backingOpener:
		out.open = b.open
		out.offset = b.offset + from
	case backingConcat:
		return newConcat(sliceParts(b.parts, from, to), typ)
	}

	return out
}

// Open returns a new reader positioned at the first byte. Each call is
// independent, so several goroutines may read the same blob. The caller must
// close the reader.
func (b *Blob) Open() (io.ReadCloser, error) {
	if b.Size() == 0 {
		return io.NopCloser(bytes.NewReader(nil)), nil
	}

	switch b.kind {
	case backingReaderAt:
		section := io.NewSectionReader(b.reader, b.offset, b.size)

		return io.NopCloser(section), nil
	case backingOpener:
		return openRange(b.open, b.offset, b.size)
	case backingConcat:
		return &concatReader{parts: b.parts}, nil
	}

	return io.NopCloser(bytes.NewReader(b.mem)), nil
}

// Bytes returns a fresh copy of the blob's bytes. An empty blob yields an
// empty non-nil slice. Short lazy sources report [io.ErrUnexpectedEOF].
func (b *Blob) Bytes() ([]byte, error) {
	data := make([]byte, b.Size())
	if len(data) == 0 {
		return data, nil
	}

	if b.kind == backingMemory {
		copy(data, b.mem)

		return data, nil
	}

	rc, err := b.Open()
	if err != nil {
		return nil, err
	}

	_, err = io.ReadFull(rc, data)

	err = closeAfter(rc, err)
	if err != nil {
		return nil, err
	}

	return data, nil
}

// Text returns the blob's bytes as a string.
func (b *Blob) Text() (string, error) {
	data, err := b.Bytes()
	if err != nil {
		return "", err
	}

	return string(data), nil
}

// WriteTo streams the blob to w. It implements [io.WriterTo].
func (b *Blob) WriteTo(w io.Writer) (int64, error) {
	if b.Size() == 0 {
		return 0, nil
	}

	switch b.kind {
	case backingMemory:
		n, err := w.Write(b.mem)

		return int64(n), err
	case backingConcat:
		return writeParts(w, b.parts)
	}

	rc, err := b.Open()
	if err != nil {
		return 0, err
	}

	n, err := io.Copy(w, struct{ io.Reader }{rc})

	return n, closeAfter(rc, err)
}

// clampOffset resolves a File API slice offset against size.
func clampOffset(offset, size int64) int64 {
	if offset < 0 {
		return max(size+offset, 0)
	}

	return min(offset, size)
}

// newConcat builds a blob from non-empty, non-concat parts.
func newConcat(parts []*Blob, typ string) *Blob {
	switch len(parts) {
	case 0:
		return &Blob{typ: typ}
	case 1:
		single := *parts[0]
		single.typ = typ

		return &single
	}

	var total int64

	allMemory := true

	for _, part := range parts {
		total += part.size
		allMemory = allMemory && part.kind == backingMemory
	}

	if !allMemory {
		return &Blob{typ: typ, kind: backingConcat, size: total, parts: parts}
	}

	joined := make([]byte, 0, total)
	for _, part := range parts {
		joined = append(joined, part.mem...)
	}

	return &Blob{typ: typ, size: total, mem: joined}
}

// sliceParts returns the parts covering [from, to) of their concatenation,
// trimming the first and last.
func sliceParts(parts []*Blob, from, to int64) []*Blob {
	var out []*Blob

	var pos int64

	for _, part := range parts {
		partStart := pos
		pos += part.size

		if pos <= from {
			continue
		}

		if partStart >= to {
			break
		}

		lo := max(from, partStart) - partStart
		hi := min(to, pos) - partStart
		out = append(out, part.Slice(lo, hi, ""))
	}

	return out
}

// writeParts streams each part to w in order.
func writeParts(w io.Writer, parts []*Blob) (int64, error) {
	var total int64

	for _, part := range parts {
		n, err := part.WriteTo(w)
		total += n

		if err != nil {
			return total, err
		}
	}

	return total, nil
}

// limitedReadCloser reads at most a fixed number of bytes and closes the
// source it wraps.
type limitedReadCloser struct {
	io.Reader
	io.Closer
}

// openRange opens a source and exposes size bytes starting at offset.
func openRange(open func() (io.ReadCloser, error), offset, size int64) (io.ReadCloser, error) {
	rc, err := open()
	if err != nil {
		return nil, err
	}

	if offset > 0 {
		err = skip(rc, offset)
		if err != nil {
			return nil, closeAfter(rc, err)
		}
	}

	return limitedReadCloser{Reader: io.LimitReader(rc, size), Closer: rc}, nil
}

// skip advances rc by offset bytes, seeking when the reader supports it.
func skip(rc io.ReadCloser, offset int64) error {
	if seeker, ok := rc.(io.Seeker); ok {
		_, err := seeker.Seek(offset, io.SeekStart)

		return err
	}

	_, err := io.CopyN(io.Discard, rc, offset)

	return err
}

// closeAfter closes rc and returns first when it is set, else the close error.
func closeAfter(rc io.Closer, first error) error {
	closeErr := rc.Close()
	if first != nil {
		return first
	}

	return closeErr
}

// concatReader reads consecutive parts, opening each one lazily.
type concatReader struct {
	parts []*Blob
	cur   io.ReadCloser
}

// Read implements io.Reader.
func (r *concatReader) Read(p []byte) (int, error) {
	for {
		if r.cur == nil {
			if len(r.parts) == 0 {
				return 0, io.EOF
			}

			rc, err := r.parts[0].Open()
			if err != nil {
				return 0, err
			}

			r.cur = rc
			r.parts = r.parts[1:]
		}

		n, err := r.cur.Read(p)
		if errors.Is(err, io.EOF) {
			closeErr := r.cur.Close()
			r.cur = nil

			if closeErr != nil {
				return n, closeErr
			}

			err = nil
			if n == 0 {
				continue
			}
		}

		return n, err
	}
}

// Close implements io.Closer.
func (r *concatReader) Close() error {
	r.parts = nil
	if r.cur == nil {
		return nil
	}

	err := r.cur.Close()
	r.cur = nil

	return err
}
