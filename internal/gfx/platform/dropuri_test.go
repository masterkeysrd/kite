package platform

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestFileURIPath(t *testing.T) {
	for _, tc := range []struct {
		name string
		uri  string
		want string
		ok   bool
	}{
		{"plain", "file:///tmp/a.txt", "/tmp/a.txt", true},
		{"localhost", "file://localhost/tmp/a.txt", "/tmp/a.txt", true},
		{"escaped", "file:///tmp/a%20b%C3%A9.txt", "/tmp/a bé.txt", true},
		{"trailing CR", "file:///tmp/a.txt\r", "/tmp/a.txt", true},
		{"remote host", "file://server/tmp/a.txt", "", false},
		{"other scheme", "https://example.com/a.txt", "", false},
		{"no path", "file://", "", false},
		{"invalid", "file:///tmp/%zz", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := FileURIPath(tc.uri)
			if ok != tc.ok || got != filepath.FromSlash(tc.want) {
				t.Errorf("FileURIPath(%q) = %q, %v; want %q, %v",
					tc.uri, got, ok, filepath.FromSlash(tc.want), tc.ok)
			}
		})
	}
}

func TestURIListPaths(t *testing.T) {
	list := "# comment\r\nfile:///tmp/a.txt\r\n\r\nhttps://x/y\r\nfile:///tmp/b%20c.png\r\n"
	want := []string{
		filepath.FromSlash("/tmp/a.txt"),
		filepath.FromSlash("/tmp/b c.png"),
	}

	if got := URIListPaths(list); !slices.Equal(got, want) {
		t.Errorf("URIListPaths = %q, want %q", got, want)
	}
}

func TestDroppedPaths(t *testing.T) {
	path := filepath.FromSlash("/tmp/a.txt")

	files := DroppedPaths([]string{path})
	if len(files) != 1 || files[0].Name != "a.txt" || files[0].Path != path {
		t.Errorf("DroppedPaths = %+v", files)
	}
}
