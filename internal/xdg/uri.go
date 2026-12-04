package xdg

import (
	"net/url"
	"path/filepath"
	"strings"
)

func FileURI(absPath string) string {
	path := filepath.ToSlash(absPath)
	u := url.URL{Scheme: "file"}
	if strings.HasPrefix(filepath.VolumeName(absPath), `\\`) {
		u.Host, path, _ = strings.Cut(strings.TrimPrefix(path, "//"), "/")
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	u.Path = path
	return u.String()
}
