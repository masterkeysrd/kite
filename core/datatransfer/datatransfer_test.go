package datatransfer_test

import (
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/core/blob"
	"github.com/masterkeysrd/kite/core/datatransfer"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
)

const uriList = "# c\n\nhttp://a\nhttp://b"

func newFile(name string) *blob.File {
	return blob.NewFile([]byte("x"), name, blob.FileOptions{Type: "text/plain"})
}

func populated(mode datatransfer.StoreMode) (*datatransfer.DataTransfer, *datatransfer.Store) {
	dt, store := datatransfer.NewStore(datatransfer.ModeReadWrite)
	store.PopulateString("text/plain", "hello")
	store.PopulateString("text/uri-list", uriList)
	store.PopulateFile(newFile("a.txt"))
	store.SetMode(mode)

	return dt, store
}

func TestNewDefaults(t *testing.T) {
	dt := datatransfer.New()

	if got := dt.DropEffect(); got != datatransfer.DropEffectNone {
		t.Errorf("DropEffect = %q", got)
	}

	if got := dt.EffectAllowed(); got != datatransfer.EffectAllowedUninitialized {
		t.Errorf("EffectAllowed = %q", got)
	}

	items := dt.Items()
	if items != dt.Items() {
		t.Error("Items is not SameObject")
	}

	_, store := datatransfer.NewStore(datatransfer.ModeDisabled)
	if store.Mode() != datatransfer.ModeDisabled {
		t.Errorf("zero mode = %v", store.Mode())
	}
}

func TestDropEffectAndEffectAllowed(t *testing.T) {
	dt := datatransfer.New()

	dt.SetDropEffect(datatransfer.DropEffectMove)
	dt.SetDropEffect("bogus")

	if dt.DropEffect() != datatransfer.DropEffectMove {
		t.Errorf("DropEffect = %q", dt.DropEffect())
	}

	dt.SetEffectAllowed(datatransfer.EffectAllowedCopyLink)
	dt.SetEffectAllowed("copylink")

	if dt.EffectAllowed() != datatransfer.EffectAllowedCopyLink {
		t.Errorf("EffectAllowed = %q", dt.EffectAllowed())
	}
}

func TestTypesByMode(t *testing.T) {
	all := []string{"text/plain", "text/uri-list", "Files"}
	tests := []struct {
		name string
		mode datatransfer.StoreMode
		want []string
	}{
		{"read-write", datatransfer.ModeReadWrite, all},
		{"read-only", datatransfer.ModeReadOnly, all},
		{"protected", datatransfer.ModeProtected, all},
		{"disabled", datatransfer.ModeDisabled, nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dt, _ := populated(tt.mode)

			got := dt.Types()
			if !slices.Equal(got, tt.want) {
				t.Errorf("Types = %v, want %v", got, tt.want)
			}

			if len(got) > 0 {
				got[0] = "mutated"

				if dt.Types()[0] == "mutated" {
					t.Error("Types is not a fresh copy")
				}
			}
		})
	}
}

func TestGetDataByModeAndAlias(t *testing.T) {
	tests := []struct {
		name   string
		mode   datatransfer.StoreMode
		format string
		want   string
	}{
		{"rw exact", datatransfer.ModeReadWrite, "text/plain", "hello"},
		{"ro upper", datatransfer.ModeReadOnly, "TEXT/PLAIN", "hello"},
		{"ro text alias", datatransfer.ModeReadOnly, "Text", "hello"},
		{"ro url first line", datatransfer.ModeReadOnly, "url", "http://a"},
		{"ro uri-list full", datatransfer.ModeReadOnly, "text/uri-list", uriList},
		{"ro missing", datatransfer.ModeReadOnly, "image/png", ""},
		{"protected", datatransfer.ModeProtected, "text", ""},
		{"disabled", datatransfer.ModeDisabled, "text", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dt, _ := populated(tt.mode)

			if got := dt.GetData(tt.format); got != tt.want {
				t.Errorf("GetData(%q) = %q, want %q", tt.format, got, tt.want)
			}
		})
	}
}

func TestGetDataURLWithoutValidLine(t *testing.T) {
	dt, store := datatransfer.NewStore(datatransfer.ModeReadWrite)
	store.PopulateString("text/uri-list", "# only\r\n")

	if got := dt.GetData("url"); got != "" {
		t.Errorf("GetData(url) = %q", got)
	}
}

func TestSetDataByMode(t *testing.T) {
	tests := []struct {
		mode    datatransfer.StoreMode
		written bool
	}{
		{datatransfer.ModeReadWrite, true},
		{datatransfer.ModeReadOnly, false},
		{datatransfer.ModeProtected, false},
		{datatransfer.ModeDisabled, false},
	}

	for _, tt := range tests {
		dt, store := datatransfer.NewStore(tt.mode)
		dt.SetData("Text", "v")
		store.SetMode(datatransfer.ModeReadWrite)

		if got := dt.GetData("text/plain") == "v"; got != tt.written {
			t.Errorf("mode %v: written = %v, want %v", tt.mode, got, tt.written)
		}
	}
}

func TestSetDataReplacesAndAliases(t *testing.T) {
	dt := datatransfer.New()
	dt.SetData("text", "a")
	dt.SetData("URL", "http://x")
	dt.SetData("text/plain", "b")

	if got := dt.Types(); !slices.Equal(got, []string{"text/uri-list", "text/plain"}) {
		t.Errorf("Types = %v", got)
	}

	if dt.GetData("text") != "b" || dt.Items().Len() != 2 {
		t.Errorf("replace failed: %q len=%d", dt.GetData("text"), dt.Items().Len())
	}
}

func TestClearData(t *testing.T) {
	t.Run("all keeps files", func(t *testing.T) {
		dt, store := populated(datatransfer.ModeReadWrite)
		dt.ClearData("")

		if got := dt.Types(); !slices.Equal(got, []string{"Files"}) {
			t.Errorf("Types = %v", got)
		}

		cleared, types := store.ClearState()
		if !cleared || len(types) != 0 {
			t.Errorf("ClearState = %v %v", cleared, types)
		}
	})

	t.Run("format", func(t *testing.T) {
		dt, store := populated(datatransfer.ModeReadWrite)
		dt.ClearData("Text")
		dt.ClearData("text")

		if got := dt.Types(); !slices.Equal(got, []string{"text/uri-list", "Files"}) {
			t.Errorf("Types = %v", got)
		}

		cleared, types := store.ClearState()
		if !cleared || !slices.Equal(types, []string{"text/plain"}) {
			t.Errorf("ClearState = %v %v", cleared, types)
		}
	})

	t.Run("set data resets tracking", func(t *testing.T) {
		dt, store := populated(datatransfer.ModeReadWrite)
		dt.ClearData("url")
		dt.ClearData("text")
		dt.SetData("text", "x")

		cleared, types := store.ClearState()
		if !cleared || !slices.Equal(types, []string{"text/uri-list"}) {
			t.Errorf("after first set: %v %v", cleared, types)
		}

		dt.SetData("url", "y")

		cleared, types = store.ClearState()
		if cleared || len(types) != 0 {
			t.Errorf("after second set: %v %v", cleared, types)
		}
	})

	t.Run("set data after clear all", func(t *testing.T) {
		dt, store := populated(datatransfer.ModeReadWrite)
		dt.ClearData("")
		dt.SetData("text", "x")

		if cleared, _ := store.ClearState(); cleared {
			t.Error("clearWasCalled should be false")
		}
	})

	for _, mode := range []datatransfer.StoreMode{
		datatransfer.ModeReadOnly,
		datatransfer.ModeProtected,
		datatransfer.ModeDisabled,
	} {
		dt, store := populated(mode)
		dt.ClearData("")
		dt.ClearData("text")

		if cleared, _ := store.ClearState(); cleared {
			t.Errorf("mode %v: ClearData changed state", mode)
		}

		if len(store.Snapshot()) != 3 {
			t.Errorf("mode %v: items removed", mode)
		}
	}
}

func TestFilesByMode(t *testing.T) {
	tests := []struct {
		mode datatransfer.StoreMode
		want int
	}{
		{datatransfer.ModeReadWrite, 1},
		{datatransfer.ModeReadOnly, 1},
		{datatransfer.ModeProtected, 0},
		{datatransfer.ModeDisabled, 0},
	}

	for _, tt := range tests {
		dt, _ := populated(tt.mode)

		files := dt.Files()
		if len(files) != tt.want {
			t.Errorf("mode %v: Files = %d, want %d", tt.mode, len(files), tt.want)
		}

		if tt.want == 0 && files != nil {
			t.Errorf("mode %v: Files = %v, want nil", tt.mode, files)
		}
	}
}

func TestSequenceGuardProtectsPayloads(t *testing.T) {
	reads := []struct {
		name string
		read func(dt *datatransfer.DataTransfer) bool
	}{
		{"GetData", func(dt *datatransfer.DataTransfer) bool { return dt.GetData("text") == "" }},
		{"Files", func(dt *datatransfer.DataTransfer) bool { return dt.Files() == nil }},
		{"Item.String", func(dt *datatransfer.DataTransfer) bool {
			_, ok := dt.Items().At(0).String()

			return !ok
		}},
		{"Item.File", func(dt *datatransfer.DataTransfer) bool {
			return dt.Items().At(2).File() == nil
		}},
	}

	for _, tt := range reads {
		t.Run(tt.name, func(t *testing.T) {
			dt, store := populated(datatransfer.ModeReadOnly)
			sequence := uint64(7)
			store.SetSequenceGuard(7, func() uint64 { return sequence })

			if dt.GetData("text") != "hello" {
				t.Fatal("payload hidden before change")
			}

			sequence = 8

			if !tt.read(dt) {
				t.Error("payload visible after sequence change")
			}

			if store.Mode() != datatransfer.ModeProtected {
				t.Errorf("mode = %v", store.Mode())
			}

			want := []string{"text/plain", "text/uri-list", "Files"}
			if got := dt.Types(); !slices.Equal(got, want) {
				t.Errorf("Types = %v", got)
			}
		})
	}
}

func TestSequenceGuardIgnoredInReadWrite(t *testing.T) {
	dt, store := populated(datatransfer.ModeReadWrite)
	store.SetSequenceGuard(1, func() uint64 { return 2 })

	if dt.GetData("text") != "hello" || store.Mode() != datatransfer.ModeReadWrite {
		t.Error("guard must only apply to read-only mode")
	}
}

// stubImage is a drag image candidate; only its identity matters.
type stubImage struct {
	dom.Element
}

func TestSetDragImageHonorsStoreMode(t *testing.T) {
	image := &stubImage{}
	hotspot := geom.Point{X: 3, Y: 4}

	tests := []struct {
		name string
		mode datatransfer.StoreMode
		want bool
	}{
		{name: "read-write", mode: datatransfer.ModeReadWrite, want: true},
		{name: "read-only", mode: datatransfer.ModeReadOnly},
		{name: "protected", mode: datatransfer.ModeProtected},
		{name: "disabled", mode: datatransfer.ModeDisabled},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dt, store := datatransfer.NewStore(tt.mode)
			dt.SetDragImage(image, hotspot.X, hotspot.Y)

			got, gotHotspot, ok := store.DragImage()
			if ok != tt.want {
				t.Fatalf("DragImage ok = %v, want %v", ok, tt.want)
			}

			if tt.want && (got != dom.Element(image) || gotHotspot != hotspot) {
				t.Errorf("DragImage = %v, %v", got, gotHotspot)
			}
		})
	}
}

func TestSetDragImageNilClears(t *testing.T) {
	dt, store := datatransfer.NewStore(datatransfer.ModeReadWrite)
	dt.SetDragImage(&stubImage{}, 1, 2)
	dt.SetDragImage(nil, 9, 9)

	image, hotspot, ok := store.DragImage()
	if ok || image != nil || hotspot != (geom.Point{}) {
		t.Errorf("DragImage = %v, %v, %v after nil", image, hotspot, ok)
	}
}

func TestDragImageReadableAfterLock(t *testing.T) {
	dt, store := datatransfer.NewStore(datatransfer.ModeReadWrite)
	image := &stubImage{}
	dt.SetDragImage(image, 5, 6)
	store.SetMode(datatransfer.ModeProtected)
	dt.SetDragImage(nil, 0, 0)

	got, hotspot, ok := store.DragImage()
	if !ok || got != dom.Element(image) || hotspot != (geom.Point{X: 5, Y: 6}) {
		t.Errorf("DragImage = %v, %v, %v in protected mode", got, hotspot, ok)
	}
}

func TestNewStoreHasNoDragImage(t *testing.T) {
	_, store := datatransfer.NewStore(datatransfer.ModeReadWrite)

	if _, _, ok := store.DragImage(); ok {
		t.Error("fresh store reports a drag image")
	}
}

func BenchmarkDataTransferSetGet(b *testing.B) {
	dt := datatransfer.New()

	b.ReportAllocs()

	for b.Loop() {
		dt.SetData("text/plain", "hello")
		dt.SetData("text/html", "<b>hello</b>")

		if dt.GetData("text/plain") != "hello" || len(dt.Types()) != 2 {
			b.Fatal("data store lost an entry")
		}
	}
}
