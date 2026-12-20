package clipboard_test

import (
	"context"
	"errors"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/core/blob"
	"github.com/masterkeysrd/kite/core/clipboard"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/promise"
)

func TestPackageImportsOnlyContracts(t *testing.T) {
	forbidden := []string{
		"github.com/masterkeysrd/kite/core/scheduler",
		"github.com/masterkeysrd/kite/core/event",
		"github.com/masterkeysrd/kite/internal/",
		"github.com/masterkeysrd/kite/gfx",
		"github.com/masterkeysrd/kite/term",
	}

	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("Glob() = %v, %v; want the package files", files, err)
	}

	fset := token.NewFileSet()

	for _, name := range files {
		file, err := parser.ParseFile(fset, name, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("ParseFile(%q) error = %v", name, err)
		}

		for _, spec := range file.Imports {
			path := strings.Trim(spec.Path.Value, `"`)

			for _, prefix := range forbidden {
				if strings.HasPrefix(path, prefix) {
					t.Errorf("%s imports %s; the package is a pure contract", name, path)
				}
			}
		}
	}
}

func TestNewItemRejectsInvalidInput(t *testing.T) {
	tests := []struct {
		name  string
		items map[string]clipboard.ItemData
		opts  clipboard.ItemOptions
	}{
		{name: "nil map"},
		{name: "empty map", items: map[string]clipboard.ItemData{}},
		{
			name:  "invalid mime",
			items: map[string]clipboard.ItemData{"nonsense": clipboard.StringData("x")},
		},
		{
			name:  "empty type",
			items: map[string]clipboard.ItemData{"": clipboard.StringData("x")},
		},
		{
			name:  "empty custom type",
			items: map[string]clipboard.ItemData{"web ": clipboard.StringData("x")},
		},
		{
			name: "duplicate essence",
			items: map[string]clipboard.ItemData{
				"text/HTML": clipboard.StringData("a"),
				"text/html": clipboard.StringData("b"),
			},
		},
		{
			name: "duplicate custom essence",
			items: map[string]clipboard.ItemData{
				"web text/x-a":                    clipboard.StringData("a"),
				"web text/x-a; charset=\"utf-8\"": clipboard.StringData("b"),
			},
		},
		{
			name:  "zero data",
			items: map[string]clipboard.ItemData{"text/plain": {}},
		},
		{
			name:  "nil blob",
			items: map[string]clipboard.ItemData{"text/plain": clipboard.BlobData(nil)},
		},
		{
			name:  "nil string promise",
			items: map[string]clipboard.ItemData{"text/plain": clipboard.PromiseStringData(nil)},
		},
		{
			name:  "nil blob promise",
			items: map[string]clipboard.ItemData{"text/plain": clipboard.PromiseBlobData(nil)},
		},
		{
			name:  "unknown presentation style",
			items: map[string]clipboard.ItemData{"text/plain": clipboard.StringData("x")},
			opts:  clipboard.ItemOptions{PresentationStyle: "sideways"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			item, err := clipboard.NewItemWithOptions(tc.items, tc.opts)
			if !errors.Is(err, dom.TypeError) || item != nil {
				t.Fatalf("NewItem() = %v, %v; want nil, TypeError", item, err)
			}
		})
	}
}

func TestNewItemAcceptsEmptyValues(t *testing.T) {
	empty := blob.FromBytes(nil, "image/png")
	item, err := clipboard.NewItem(map[string]clipboard.ItemData{
		"text/plain": clipboard.StringData(""),
		"image/png":  clipboard.BlobData(empty),
	})
	if err != nil {
		t.Fatalf("NewItem() error = %v", err)
	}

	if got, want := item.Types(), []string{"image/png", "text/plain"}; !slices.Equal(got, want) {
		t.Errorf("Types() = %v, want %v", got, want)
	}
}

func TestItemCoexistingWellKnownAndCustom(t *testing.T) {
	item, err := clipboard.NewItem(map[string]clipboard.ItemData{
		"text/html":     clipboard.StringData("<b>plain</b>"),
		"web text/html": clipboard.StringData("custom"),
	})
	if err != nil {
		t.Fatalf("NewItem() error = %v", err)
	}

	if got, want := item.Types(), []string{"text/html", "web text/html"}; !slices.Equal(got, want) {
		t.Fatalf("Types() = %v, want %v", got, want)
	}

	tests := []struct {
		mime string
		want string
	}{
		{mime: "text/html", want: "<b>plain</b>"},
		{mime: "web text/html", want: "custom"},
	}
	for _, tc := range tests {
		got, err := item.GetType(tc.mime).Await(context.Background())
		if err != nil {
			t.Fatalf("GetType(%q) error = %v", tc.mime, err)
		}

		if text, _ := got.Text(); text != tc.want {
			t.Errorf("GetType(%q) = %q, want %q", tc.mime, text, tc.want)
		}
	}
}

func TestItemTypesIsAFreshCopy(t *testing.T) {
	item, err := clipboard.NewItem(map[string]clipboard.ItemData{
		"text/plain": clipboard.StringData("x"),
	})
	if err != nil {
		t.Fatalf("NewItem() error = %v", err)
	}

	item.Types()[0] = "mutated"

	if got := item.Types(); got[0] != "text/plain" {
		t.Errorf("Types() = %v after mutating a previous result", got)
	}
}

func TestItemPresentationStyle(t *testing.T) {
	tests := []struct {
		name  string
		style clipboard.PresentationStyle
		want  clipboard.PresentationStyle
	}{
		{name: "zero", want: clipboard.PresentationUnspecified},
		{
			name:  "unspecified",
			style: clipboard.PresentationUnspecified,
			want:  clipboard.PresentationUnspecified,
		},
		{
			name:  "inline",
			style: clipboard.PresentationInline,
			want:  clipboard.PresentationInline,
		},
		{
			name:  "attachment",
			style: clipboard.PresentationAttachment,
			want:  clipboard.PresentationAttachment,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			item, err := clipboard.NewItemWithOptions(map[string]clipboard.ItemData{
				"text/plain": clipboard.StringData("x"),
			}, clipboard.ItemOptions{PresentationStyle: tc.style})
			if err != nil {
				t.Fatalf("NewItem() error = %v", err)
			}

			if got := item.PresentationStyle(); got != tc.want {
				t.Errorf("PresentationStyle() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestSupports(t *testing.T) {
	tests := []struct {
		mime string
		want bool
	}{
		{mime: "text/plain", want: true},
		{mime: "text/html", want: true},
		{mime: "image/png", want: true},
		{mime: "TEXT/Plain", want: true},
		{mime: "text/plain; charset=utf-8", want: true},
		{mime: "text/uri-list", want: true},
		{mime: "image/svg+xml", want: true},
		{mime: "web text/x-custom", want: true},
		{mime: "web text/plain", want: true},
		{mime: "web application/vnd.example+json; v=1", want: true},
		{mime: "image/jpeg"},
		{mime: "text/css"},
		{mime: "web "},
		{mime: "web nonsense"},
		{mime: "Web text/x-custom"},
		{mime: "nonsense"},
		{mime: ""},
	}

	for _, tc := range tests {
		t.Run(tc.mime, func(t *testing.T) {
			if got := clipboard.Supports(tc.mime); got != tc.want {
				t.Errorf("Supports(%q) = %v, want %v", tc.mime, got, tc.want)
			}
		})
	}
}

func TestItemGetTypeErrors(t *testing.T) {
	item, err := clipboard.NewItem(map[string]clipboard.ItemData{
		"text/plain": clipboard.StringData("x"),
	})
	if err != nil {
		t.Fatalf("NewItem() error = %v", err)
	}

	tests := []struct {
		name string
		mime string
		want error
	}{
		{name: "invalid", mime: "nonsense", want: dom.TypeError},
		{name: "empty", mime: "", want: dom.TypeError},
		{name: "missing", mime: "text/html", want: dom.NotFoundError},
		{name: "custom is not well known", mime: "web text/plain", want: dom.NotFoundError},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := item.GetType(tc.mime).Await(context.Background())
			if !errors.Is(err, tc.want) {
				t.Errorf("GetType(%q) error = %v, want %v", tc.mime, err, tc.want)
			}
		})
	}
}

func TestItemGetTypeConvertsData(t *testing.T) {
	stringP, resolveString := promise.Deferred[string](context.Background())
	blobP, resolveBlob := promise.Deferred[*blob.Blob](context.Background())
	resolveString("from promise", nil)
	resolveBlob(blob.FromBytes([]byte{1, 2}, "image/png"), nil)

	item, err := clipboard.NewItem(map[string]clipboard.ItemData{
		"text/plain": clipboard.PromiseStringData(stringP),
		"text/html":  clipboard.StringData("<i>x</i>"),
		"image/png":  clipboard.PromiseBlobData(blobP),
	})
	if err != nil {
		t.Fatalf("NewItem() error = %v", err)
	}

	tests := []struct {
		mime     string
		wantType string
		wantData string
	}{
		{mime: "text/plain", wantType: "text/plain", wantData: "from promise"},
		{mime: "text/html", wantType: "text/html", wantData: "<i>x</i>"},
		{mime: "image/png", wantType: "image/png", wantData: "\x01\x02"},
	}
	for _, tc := range tests {
		got, err := item.GetType(tc.mime).Await(context.Background())
		if err != nil {
			t.Fatalf("GetType(%q) error = %v", tc.mime, err)
		}

		data, _ := got.Bytes()
		if got.Type() != tc.wantType || string(data) != tc.wantData {
			t.Errorf("GetType(%q) = %q %q, want %q %q",
				tc.mime, got.Type(), data, tc.wantType, tc.wantData)
		}
	}
}

func TestItemGetTypeRejectedDataPromise(t *testing.T) {
	failure := errors.New("producer failed")
	stringP, resolveString := promise.Deferred[string](context.Background())
	resolveString("", failure)

	item, err := clipboard.NewItem(map[string]clipboard.ItemData{
		"text/plain": clipboard.PromiseStringData(stringP),
	})
	if err != nil {
		t.Fatalf("NewItem() error = %v", err)
	}

	_, err = item.GetType("text/plain").Await(context.Background())
	if !errors.Is(err, dom.NotFoundError) || !errors.Is(err, failure) {
		t.Errorf("GetType() error = %v, want NotFoundError wrapping the cause", err)
	}
}

func TestItemGetTypeSharesConversion(t *testing.T) {
	item, err := clipboard.NewItem(map[string]clipboard.ItemData{
		"text/plain": clipboard.StringData("x"),
	})
	if err != nil {
		t.Fatalf("NewItem() error = %v", err)
	}

	first, _ := item.GetType("text/plain").Await(context.Background())
	second, _ := item.GetType("text/plain").Await(context.Background())

	if first != second {
		t.Error("GetType() converted the same representation twice")
	}
}

func TestCustomType(t *testing.T) {
	tests := []struct {
		name string
		mime string
		want string
	}{
		{name: "adds the prefix", mime: "application/json", want: "web application/json"},
		{name: "keeps the prefix", mime: "web application/json", want: "web application/json"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := clipboard.CustomType(tc.mime); got != tc.want {
				t.Errorf("CustomType(%q) = %q, want %q", tc.mime, got, tc.want)
			}
		})
	}
}

func TestParseCustomType(t *testing.T) {
	tests := []struct {
		name     string
		typ      string
		wantMIME string
		wantOK   bool
	}{
		{name: "custom", typ: "web text/x-a", wantMIME: "text/x-a", wantOK: true},
		{name: "standard", typ: "text/plain", wantMIME: "text/plain"},
		{name: "empty", typ: ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mime, ok := clipboard.ParseCustomType(tc.typ)
			if mime != tc.wantMIME || ok != tc.wantOK {
				t.Errorf(
					"ParseCustomType(%q) = %q, %v; want %q, %v",
					tc.typ, mime, ok, tc.wantMIME, tc.wantOK,
				)
			}
		})
	}
}

func TestItemHasType(t *testing.T) {
	item, err := clipboard.NewItem(map[string]clipboard.ItemData{
		"text/plain":    clipboard.StringData("t"),
		"web text/x-me": clipboard.StringData("mine"),
	})
	if err != nil {
		t.Fatalf("NewItem() error = %v", err)
	}

	tests := []struct {
		name string
		item clipboard.Item
		typ  string
		want bool
	}{
		{name: "standard", item: item, typ: "text/plain", want: true},
		{name: "case-insensitive", item: item, typ: "TEXT/Plain", want: true},
		{name: "custom", item: item, typ: "web text/x-me", want: true},
		{name: "custom is not standard", item: item, typ: "text/x-me"},
		{name: "standard is not custom", item: item, typ: "web text/plain"},
		{name: "absent", item: item, typ: "text/html"},
		{name: "invalid MIME", item: item, typ: "not a mime"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.item.HasType(tc.typ); got != tc.want {
				t.Errorf("HasType(%q) = %v, want %v", tc.typ, got, tc.want)
			}
		})
	}
}

func TestNewItemVersusNewItemWithOptions(t *testing.T) {
	data := map[string]clipboard.ItemData{"text/plain": clipboard.StringData("x")}

	plain, err := clipboard.NewItem(data)
	if err != nil {
		t.Fatalf("NewItem() error = %v", err)
	}

	if got := plain.PresentationStyle(); got != clipboard.PresentationUnspecified {
		t.Errorf("NewItem() style = %q, want unspecified", got)
	}

	opts := clipboard.ItemOptions{PresentationStyle: clipboard.PresentationInline}

	styled, err := clipboard.NewItemWithOptions(data, opts)
	if err != nil {
		t.Fatalf("NewItemWithOptions() error = %v", err)
	}

	if got := styled.PresentationStyle(); got != clipboard.PresentationInline {
		t.Errorf("NewItemWithOptions() style = %q, want inline", got)
	}
}
