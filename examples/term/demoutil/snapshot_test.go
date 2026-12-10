package demoutil

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term"
)

func TestSnapshotWritesStandaloneSVG(t *testing.T) {
	app := term.Box.Style(exitBarStyle.Key, kitex.Text("hello"))
	path := filepath.Join(t.TempDir(), "frame.svg")

	if err := Snapshot(path, app, 20, 3); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got := string(data)
	for _, want := range []string{`<svg xmlns=`, `width="180" height="54"`, "hello", "</svg>"} {
		if !strings.Contains(got, want) {
			t.Errorf("snapshot does not contain %q:\n%s", want, got)
		}
	}
}

func TestSnapshotReportsWriteError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing", "frame.svg")
	if err := Snapshot(path, term.Box(term.BoxProps{}), 10, 2); err == nil {
		t.Error("Snapshot into a missing directory did not fail")
	}
}
