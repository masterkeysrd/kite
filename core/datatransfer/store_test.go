package datatransfer_test

import (
	"go/build"
	"slices"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/core/datatransfer"
)

func TestSnapshotIgnoresMode(t *testing.T) {
	dt, store := populated(datatransfer.ModeReadWrite)
	dt.SetData("text", "edited")
	store.SetMode(datatransfer.ModeDisabled)

	if dt.GetData("text") != "" {
		t.Fatal("disabled store leaked data")
	}

	got := store.Snapshot()
	if len(got) != 3 {
		t.Fatalf("Snapshot = %d entries", len(got))
	}

	text, file := got[2], got[1]

	if text.Kind != datatransfer.KindString || text.Type != "text/plain" {
		t.Errorf("entry = %+v", text)
	}

	if text.Data != "edited" {
		t.Errorf("entry = %+v", text)
	}

	if file.Kind != datatransfer.KindFile || file.File == nil {
		t.Errorf("entry = %+v", file)
	}
}

func TestPopulateDoesNotTouchClearState(t *testing.T) {
	dt, store := datatransfer.NewStore(datatransfer.ModeReadOnly)
	store.PopulateString("Text/Plain", "a")
	store.PopulateString("text/plain", "b")
	store.PopulateFile(nil)

	if cleared, types := store.ClearState(); cleared || len(types) != 0 {
		t.Errorf("state = %v %v", cleared, types)
	}

	if dt.GetData("text") != "b" || dt.Items().Len() != 1 {
		t.Errorf("GetData = %q len=%d", dt.GetData("text"), dt.Items().Len())
	}
}

func TestClearStateReturnsCopy(t *testing.T) {
	dt, store := datatransfer.NewStore(datatransfer.ModeReadWrite)
	dt.ClearData("text")

	_, types := store.ClearState()
	types[0] = "mutated"

	if _, again := store.ClearState(); again[0] != "text/plain" {
		t.Errorf("types = %v", again)
	}
}

func TestSetModeTransitions(t *testing.T) {
	dt, store := datatransfer.NewStore(datatransfer.ModeReadWrite)
	dt.SetData("text", "a")
	store.SetMode(datatransfer.ModeReadOnly)
	dt.SetData("text", "b")

	if dt.GetData("text") != "a" {
		t.Error("read-only store accepted a write")
	}

	store.SetMode(datatransfer.ModeDisabled)

	if dt.Types() != nil || store.Mode() != datatransfer.ModeDisabled {
		t.Error("disabled store still visible")
	}
}

func TestImportsStayPortNeutral(t *testing.T) {
	pkg, err := build.ImportDir(".", 0)
	if err != nil {
		t.Fatal(err)
	}

	allowed := []string{
		"github.com/masterkeysrd/kite/core/blob",
		"github.com/masterkeysrd/kite/core/dom",
		"github.com/masterkeysrd/kite/core/geom",
	}

	imports := append(pkg.Imports, pkg.TestImports...)
	imports = append(imports, pkg.XTestImports...)

	for _, path := range imports {
		if !strings.HasPrefix(path, "github.com/masterkeysrd/kite/") {
			continue
		}

		if path == "github.com/masterkeysrd/kite/core/datatransfer" {
			continue
		}

		if !contains(allowed, path) {
			t.Errorf("unexpected import %q", path)
		}
	}
}

func contains(list []string, want string) bool {
	return slices.Contains(list, want)
}
