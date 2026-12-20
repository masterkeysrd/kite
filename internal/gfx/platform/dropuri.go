package platform

import (
	"net/url"
	"path/filepath"
	"strings"

	"github.com/masterkeysrd/kite/gfx/backend"
)

// FileURIPath converts a file:// URI to an OS path. It reports false for any
// other scheme, a remote host or an undecodable URI.
func FileURIPath(uri string) (string, bool) {
	parsed, err := url.Parse(strings.TrimSpace(uri))
	if err != nil || parsed.Scheme != "file" {
		return "", false
	}

	if parsed.Host != "" && parsed.Host != "localhost" {
		return "", false
	}

	if parsed.Path == "" {
		return "", false
	}

	return filepath.FromSlash(parsed.Path), true
}

// URIListPaths parses a text/uri-list payload and returns the local paths of
// its file:// entries. Comment lines, blank lines and other schemes are
// skipped.
func URIListPaths(list string) []string {
	var paths []string

	for line := range strings.SplitSeq(list, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		if path, ok := FileURIPath(line); ok {
			paths = append(paths, path)
		}
	}

	return paths
}

// DroppedPaths wraps OS paths as dropped files for a [backend.RawDropEvent].
func DroppedPaths(paths []string) []backend.DroppedFile {
	files := make([]backend.DroppedFile, 0, len(paths))
	for _, path := range paths {
		files = append(files, backend.DroppedFile{
			Name: filepath.Base(path),
			Path: path,
		})
	}

	return files
}
