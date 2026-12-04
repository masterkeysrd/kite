package open

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

type dispatchRecord struct {
	operation string
	target    string
}

func recordDispatch(t *testing.T) *[]dispatchRecord {
	t.Helper()
	original := host
	t.Cleanup(func() {
		host = original
	})
	var records []dispatchRecord
	record := func(operation string) action {
		return func(_ context.Context, target string) error {
			records = append(records, dispatchRecord{operation, target})
			return nil
		}
	}
	host.supportsPaths = true
	host.openURL = record("url")
	host.openPath = record("path")
	host.reveal = record("reveal")
	return &records
}

func TestURL(t *testing.T) {
	for _, test := range []struct {
		target string
		valid  bool
	}{
		{"", false},
		{"javascript:alert(1)", false},
		{"file:///etc/passwd", false},
		{"relative/path", false},
		{"https://", false},
		{"http://localhost/%zz", false},
		{"http://localhost/", true},
		{"https://localhost/path?q=1", true},
		{"mailto:user@example.org", true},
	} {
		t.Run(test.target, func(t *testing.T) {
			records := recordDispatch(t)
			err := URL(test.target)
			if !test.valid {
				if !errors.Is(err, ErrInvalidTarget) || len(*records) != 0 {
					t.Fatalf("error = %v, dispatches = %v", err, *records)
				}
				return
			}
			if err != nil || len(*records) != 1 || (*records)[0] != (dispatchRecord{"url", test.target}) {
				t.Fatalf("error = %v, dispatches = %v", err, *records)
			}
		})
	}
}

func TestFilesystemTargets(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("item", nil, 0600); err != nil {
		t.Fatal(err)
	}
	for _, operation := range []struct {
		name string
		run  func(string) error
	}{
		{"path", Path},
		{"reveal", Reveal},
	} {
		for _, target := range []string{"unused/../item", ".", "missing", ""} {
			t.Run(operation.name+"/"+target, func(t *testing.T) {
				records := recordDispatch(t)
				err := operation.run(target)
				var wantErr error
				switch target {
				case "missing":
					wantErr = os.ErrNotExist
				case "":
					wantErr = ErrInvalidTarget
				}
				if wantErr != nil {
					if !errors.Is(err, wantErr) || len(*records) != 0 {
						t.Fatalf("error = %v, dispatches = %v", err, *records)
					}
					return
				}
				absolutePath, absErr := filepath.Abs(target)
				if absErr != nil {
					t.Fatal(absErr)
				}
				if err != nil || len(*records) != 1 || (*records)[0] != (dispatchRecord{operation.name, absolutePath}) {
					t.Fatalf("error = %v, dispatches = %v", err, *records)
				}
			})
		}
	}
}

func TestCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	records := recordDispatch(t)
	for _, run := range []action{URLContext, PathContext, RevealContext} {
		if err := run(ctx, ""); !errors.Is(err, context.Canceled) || len(*records) != 0 {
			t.Fatalf("error = %v, dispatches = %v", err, *records)
		}
	}
}
