package osdrive

import (
	"go/parser"
	"go/token"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestNoKiteImports(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("listing package files: %v", err)
	}
	for _, file := range files {
		f, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range f.Imports {
			path, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				t.Fatal(err)
			}
			if strings.HasPrefix(path, "github.com/masterkeysrd/kite/") {
				t.Errorf("%s imports %s", file, path)
			}
		}
	}
}

func Example() {
	pid, err := strconv.Atoi(os.Getenv("TARGET_PID"))
	if err != nil || pid <= 0 {
		log.Print("set TARGET_PID to the foreground application's PID")

		return
	}
	s, err := Open(Config{Guard: ProcessGuard(pid)})
	if err != nil {
		log.Print(err)

		return
	}
	defer func() {
		if err := s.Close(); err != nil {
			log.Print(err)
		}
	}()
	if err := s.SelectInputSource(InputSource{Kind: Japanese}); err != nil {
		log.Print(err)

		return
	}
	if err := s.Type("nihongo", Keys); err != nil {
		log.Print(err)
	}
}
