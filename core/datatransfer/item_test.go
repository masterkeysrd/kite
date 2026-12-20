package datatransfer_test

import (
	"testing"

	"github.com/masterkeysrd/kite/core/datatransfer"
)

func TestItemByMode(t *testing.T) {
	const (
		rw    = datatransfer.ModeReadWrite
		ro    = datatransfer.ModeReadOnly
		prot  = datatransfer.ModeProtected
		off   = datatransfer.ModeDisabled
		str   = datatransfer.KindString
		plain = "text/plain"
	)

	tests := []struct {
		name     string
		mode     datatransfer.StoreMode
		kind     datatransfer.ItemKind
		typ      string
		str      string
		strOK    bool
		fileSeen bool
	}{
		{"read-write", rw, str, plain, "hello", true, true},
		{"read-only", ro, str, plain, "hello", true, true},
		{"protected", prot, str, plain, "", false, false},
		{"disabled", off, "", "", "", false, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dt, store := populated(tt.mode)
			store.SetMode(datatransfer.ModeReadWrite)

			text := dt.Items().At(0)
			file := dt.Items().At(2)

			store.SetMode(tt.mode)

			if text.Kind() != tt.kind || text.Type() != tt.typ {
				t.Errorf("Kind/Type = %q/%q", text.Kind(), text.Type())
			}

			got, ok := text.String()
			if got != tt.str || ok != tt.strOK {
				t.Errorf("String = %q, %v", got, ok)
			}

			if _, ok := file.String(); ok {
				t.Error("file item returned string")
			}

			if (file.File() != nil) != tt.fileSeen {
				t.Errorf("File visible = %v", file.File() != nil)
			}

			if text.File() != nil {
				t.Error("string item returned file")
			}
		})
	}
}

func TestFileItemKind(t *testing.T) {
	dt, _ := populated(datatransfer.ModeReadOnly)

	file := dt.Items().At(2)
	if file.Kind() != datatransfer.KindFile || file.Type() != "text/plain" {
		t.Errorf("Kind/Type = %q/%q", file.Kind(), file.Type())
	}
}

func TestDetachedItem(t *testing.T) {
	dt := datatransfer.New()

	item, err := dt.Items().AddString("v", "text/x")
	if err != nil {
		t.Fatal(err)
	}

	if err := dt.Items().Remove(0); err != nil {
		t.Fatal(err)
	}

	if item.Kind() != "" || item.Type() != "" || item.File() != nil {
		t.Error("detached item exposes data")
	}

	if _, ok := item.String(); ok {
		t.Error("detached item returned string")
	}
}
