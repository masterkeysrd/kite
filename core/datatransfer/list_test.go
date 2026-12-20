package datatransfer_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/core/datatransfer"
	"github.com/masterkeysrd/kite/core/dom"
)

func TestItemListReadsByMode(t *testing.T) {
	tests := []struct {
		mode datatransfer.StoreMode
		want int
	}{
		{datatransfer.ModeReadWrite, 3},
		{datatransfer.ModeReadOnly, 3},
		{datatransfer.ModeProtected, 3},
		{datatransfer.ModeDisabled, 0},
	}

	for _, tt := range tests {
		dt, _ := populated(tt.mode)
		list := dt.Items()

		count := 0
		for range list.All() {
			count++
		}

		if list.Len() != tt.want || count != tt.want {
			t.Errorf("mode %v: Len=%d All=%d", tt.mode, list.Len(), count)
		}

		if (list.At(0) != nil) != (tt.want > 0) {
			t.Errorf("mode %v: At(0) = %v", tt.mode, list.At(0))
		}

		if list.At(-1) != nil || list.At(3) != nil {
			t.Errorf("mode %v: out-of-range At not nil", tt.mode)
		}
	}
}

func TestAllStopsEarly(t *testing.T) {
	dt, _ := populated(datatransfer.ModeReadOnly)

	count := 0
	for range dt.Items().All() {
		count++

		break
	}

	if count != 1 {
		t.Errorf("count = %d", count)
	}
}

func TestAddStringByMode(t *testing.T) {
	tests := []struct {
		mode datatransfer.StoreMode
		item bool
	}{
		{datatransfer.ModeReadWrite, true},
		{datatransfer.ModeReadOnly, false},
		{datatransfer.ModeProtected, false},
		{datatransfer.ModeDisabled, false},
	}

	for _, tt := range tests {
		dt, store := datatransfer.NewStore(tt.mode)

		item, err := dt.Items().AddString("v", "Text/X")
		if err != nil || (item != nil) != tt.item {
			t.Errorf("mode %v: item=%v err=%v", tt.mode, item, err)
		}

		if tt.item && (item.Type() != "text/x" || item.Kind() != datatransfer.KindString) {
			t.Errorf("mode %v: type = %q", tt.mode, item.Type())
		}

		if !tt.item && len(store.Snapshot()) != 0 {
			t.Errorf("mode %v: item added", tt.mode)
		}
	}
}

func TestAddStringDoesNotAlias(t *testing.T) {
	dt := datatransfer.New()

	for _, typ := range []string{"text", "url"} {
		if _, err := dt.Items().AddString("v", typ); err != nil {
			t.Fatal(err)
		}
	}

	if got := dt.Types(); !slices.Equal(got, []string{"text", "url"}) {
		t.Errorf("Types = %v", got)
	}

	if dt.GetData("text") != "" {
		t.Error("add(text) must not alias text/plain")
	}
}

func TestAddStringDuplicate(t *testing.T) {
	dt := datatransfer.New()

	if _, err := dt.Items().AddString("a", "text/plain"); err != nil {
		t.Fatal(err)
	}

	item, err := dt.Items().AddString("b", "TEXT/PLAIN")
	if item != nil || !errors.Is(err, dom.InvalidStateError) {
		t.Errorf("item=%v err=%v", item, err)
	}

	dt.SetData("text", "c")

	if _, err := dt.Items().AddString("d", "text/plain"); !errors.Is(err, dom.InvalidStateError) {
		t.Errorf("err = %v", err)
	}
}

func TestAddFile(t *testing.T) {
	tests := []struct {
		name string
		mode datatransfer.StoreMode
		file bool
		want bool
	}{
		{"read-write", datatransfer.ModeReadWrite, true, true},
		{"nil file", datatransfer.ModeReadWrite, false, false},
		{"read-only", datatransfer.ModeReadOnly, true, false},
		{"protected", datatransfer.ModeProtected, true, false},
		{"disabled", datatransfer.ModeDisabled, true, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dt, _ := datatransfer.NewStore(tt.mode)

			file := newFile("f.txt")
			if !tt.file {
				file = nil
			}

			item, err := dt.Items().AddFile(file)
			if err != nil || (item != nil) != tt.want {
				t.Fatalf("item=%v err=%v", item, err)
			}

			if tt.want && (item.File() != file || item.Type() != "text/plain") {
				t.Error("file item mismatch")
			}
		})
	}
}

func TestAddFileResetsClearTracking(t *testing.T) {
	dt, store := datatransfer.NewStore(datatransfer.ModeReadWrite)
	dt.ClearData("")

	if _, err := dt.Items().AddFile(newFile("f")); err != nil {
		t.Fatal(err)
	}

	if cleared, _ := store.ClearState(); cleared {
		t.Error("clearWasCalled should be false")
	}
}

func TestRemove(t *testing.T) {
	tests := []struct {
		mode    datatransfer.StoreMode
		wantErr bool
	}{
		{datatransfer.ModeReadWrite, false},
		{datatransfer.ModeReadOnly, true},
		{datatransfer.ModeProtected, true},
		{datatransfer.ModeDisabled, true},
	}

	for _, tt := range tests {
		dt, store := populated(tt.mode)

		err := dt.Items().Remove(0)
		if tt.wantErr != errors.Is(err, dom.InvalidStateError) {
			t.Errorf("mode %v: err = %v", tt.mode, err)
		}

		want := 3
		if !tt.wantErr {
			want = 2
		}

		if len(store.Snapshot()) != want {
			t.Errorf("mode %v: items = %d", tt.mode, len(store.Snapshot()))
		}
	}
}

func TestRemoveOutOfRange(t *testing.T) {
	dt, store := populated(datatransfer.ModeReadWrite)

	if err := dt.Items().Remove(-1); err != nil {
		t.Errorf("err = %v", err)
	}

	if err := dt.Items().Remove(3); err != nil {
		t.Errorf("err = %v", err)
	}

	if len(store.Snapshot()) != 3 {
		t.Error("out-of-range remove changed items")
	}
}

func TestClearByMode(t *testing.T) {
	tests := []struct {
		mode    datatransfer.StoreMode
		cleared bool
	}{
		{datatransfer.ModeReadWrite, true},
		{datatransfer.ModeReadOnly, false},
		{datatransfer.ModeProtected, false},
		{datatransfer.ModeDisabled, false},
	}

	for _, tt := range tests {
		dt, store := populated(datatransfer.ModeReadWrite)
		first := dt.Items().At(0)
		store.SetMode(tt.mode)

		dt.Items().Clear()
		store.SetMode(datatransfer.ModeReadWrite)

		if (len(store.Snapshot()) == 0) != tt.cleared {
			t.Errorf("mode %v: items = %d", tt.mode, len(store.Snapshot()))
		}

		if (first.Kind() == "") != tt.cleared {
			t.Errorf("mode %v: detached = %v", tt.mode, first.Kind() == "")
		}

		if flag, _ := store.ClearState(); flag != tt.cleared {
			t.Errorf("mode %v: clearWasCalled = %v", tt.mode, flag)
		}
	}
}

func TestClearRemovesFilesAndResetsTypes(t *testing.T) {
	dt, store := populated(datatransfer.ModeReadWrite)
	dt.ClearData("text")
	dt.Items().Clear()

	cleared, types := store.ClearState()
	if !cleared || len(types) != 0 || len(dt.Types()) != 0 {
		t.Errorf("state = %v %v types=%v", cleared, types, dt.Types())
	}
}

func TestAddStringClearTracking(t *testing.T) {
	dt, store := datatransfer.NewStore(datatransfer.ModeReadWrite)
	dt.ClearData("text/x")

	if _, err := dt.Items().AddString("v", "text/x"); err != nil {
		t.Fatal(err)
	}

	if cleared, types := store.ClearState(); cleared || len(types) != 0 {
		t.Errorf("state = %v %v", cleared, types)
	}
}
