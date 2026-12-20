// Package blob models the W3C File API Blob and File types using only the Go
// standard library.
//
// A [Blob] is an immutable, typed sequence of bytes. It is backed by memory,
// by a lazy [io.ReaderAt], by a lazy opener function, or by the
// concatenation of other blobs. Slicing and concatenation never copy lazy
// data, and every [Blob.Open] call returns an independent reader, so a blob is
// safe for concurrent use. The zero value (and a nil *Blob) is a valid empty
// blob.
//
// A [File] is a Blob with a name and a modification time. [FromOSFile] and
// [FromFS] stat the file during construction but read its bytes only when the
// blob is opened.
//
// Clipboard items resolve their payloads as a Blob through Item.GetType, and
// ClipboardEvent.ClipboardData exposes pasted images as a File.
//
// [ParseMIME] strictly validates a MIME type for clipboard and data transfer
// items, while [NormalizeType] applies the lenient Blob.type rule of the File
// API.
//
// The package imports no Kite package so every layer can share it.
package blob
