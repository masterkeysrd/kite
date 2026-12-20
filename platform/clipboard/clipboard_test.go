package clipboard

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"testing"

	coreclip "github.com/masterkeysrd/kite/core/clipboard"
)

type fakePlatformBackend struct {
	changeCounter
	items payloads
	err   error
}

func (f *fakePlatformBackend) listFormats(_ context.Context) ([]string, error) {
	if f.err != nil {
		return nil, f.err
	}
	var out []string
	for k := range f.items {
		out = append(out, k)
	}
	slices.Sort(out)
	return out, nil
}

func (f *fakePlatformBackend) read(_ context.Context, mime string) ([]byte, error) {
	if f.err != nil {
		return nil, f.err
	}
	data, ok := f.items[mime]
	if !ok {
		return nil, errNotPresent
	}

	return data, nil
}

func (f *fakePlatformBackend) write(_ context.Context, item payloads) ([]string, error) {
	if f.err != nil {
		return nil, f.err
	}
	f.items = item
	f.bump()

	return item.formats(), nil
}

func (f *fakePlatformBackend) clear(_ context.Context) error {
	if f.err != nil {
		return f.err
	}
	f.items = nil
	f.bump()

	return nil
}

func TestSystemProviderMultiMIME(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	provider := &SystemProvider{
		backend: &fakePlatformBackend{
			items: payloads{
				"text/plain": []byte("hello"),
				"image/png":  {0x89, 'P', 'N', 'G'},
			},
		},
	}

	_, items, err := provider.Snapshot(ctx)
	if err != nil || len(items) != 1 {
		t.Fatalf("Snapshot = %v, %v; want one item", items, err)
	}
	want := []coreclip.Representation{{MIME: "image/png"}, {MIME: "text/plain"}}
	if !slices.Equal(items[0].Types, want) {
		t.Fatalf("Snapshot types = %v, want %v", items[0].Types, want)
	}

	txt, err := provider.ReadRepresentation(ctx, 0, "text/plain", false)
	if err != nil || string(txt) != "hello" {
		t.Fatalf("read text/plain = (%q, %v), want (%q, nil)", txt, err, "hello")
	}

	img, err := provider.ReadRepresentation(ctx, 0, "image/png", false)
	if err != nil || string(img) != "\x89PNG" {
		t.Fatalf("read image/png = (%q, %v), want PNG header", img, err)
	}
}

func TestSystemProviderSnapshotEmpty(t *testing.T) {
	t.Parallel()

	provider := &SystemProvider{backend: &fakePlatformBackend{}}

	count, items, err := provider.Snapshot(t.Context())
	if err != nil || len(items) != 0 || count != provider.ChangeCount() {
		t.Fatalf("Snapshot = %d, %v, %v; want no items", count, items, err)
	}
}

func TestSystemProviderSnapshotError(t *testing.T) {
	t.Parallel()

	failure := errors.New("denied")
	provider := &SystemProvider{backend: &fakePlatformBackend{err: failure}}

	if _, _, err := provider.Snapshot(t.Context()); !errors.Is(err, failure) {
		t.Fatalf("Snapshot error = %v, want %v", err, failure)
	}
}

func TestSystemProviderReadRepresentationRejects(t *testing.T) {
	t.Parallel()

	provider := &SystemProvider{
		backend: &fakePlatformBackend{items: payloads{"text/plain": []byte("a")}},
	}

	tests := []struct {
		name   string
		index  int
		mime   string
		custom bool
	}{
		{name: "second item", index: 1, mime: "text/plain"},
		{name: "custom", mime: "text/plain", custom: true},
		{name: "absent", mime: "image/png"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := provider.ReadRepresentation(t.Context(), tc.index, tc.mime, tc.custom)
			if !errors.Is(err, errNotPresent) {
				t.Fatalf("ReadRepresentation error = %v, want errNotPresent", err)
			}
		})
	}
}

func TestSystemProviderWrite(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	backend := &fakePlatformBackend{}
	provider := &SystemProvider{backend: backend}

	before := provider.ChangeCount()
	err := provider.Write(ctx, []coreclip.WriteItem{
		{Representations: []coreclip.WriteRepresentation{
			{MIME: "text/plain", Data: []byte("first")},
			{MIME: "text/html", Data: []byte("<b>first</b>")},
		}},
		{Representations: []coreclip.WriteRepresentation{
			{MIME: "text/plain", Data: []byte("second")},
		}},
	})
	if err != nil {
		t.Fatalf("Write error: %v", err)
	}
	if provider.ChangeCount() == before {
		t.Error("Write did not advance the change count")
	}

	want := payloads{"text/plain": []byte("first"), "text/html": []byte("<b>first</b>")}
	stored := backend.items["text/plain"]
	if len(backend.items) != len(want) || !bytes.Equal(stored, []byte("first")) {
		t.Fatalf("stored %v, want only the first item %v", backend.items, want)
	}
}

func TestSystemProviderCustomFormats(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	backend := &fakePlatformBackend{}
	provider := &SystemProvider{backend: backend}

	err := provider.Write(ctx, []coreclip.WriteItem{
		{Representations: []coreclip.WriteRepresentation{
			{MIME: "text/plain", Data: []byte("x")},
			{MIME: "text/x-mine", IsCustom: true, Data: []byte("y")},
		}},
	})
	if err != nil {
		t.Fatalf("Write error: %v", err)
	}

	if string(backend.items["web text/x-mine"]) != "y" {
		t.Fatalf("backend items = %v, want the prefixed custom key", backend.items)
	}

	_, items, err := provider.Snapshot(ctx)
	if err != nil || len(items) != 1 {
		t.Fatalf("Snapshot = %v, %v; want one item", items, err)
	}

	want := []coreclip.Representation{
		{MIME: "text/plain"},
		{MIME: "text/x-mine", IsCustom: true},
	}
	if !slices.Equal(items[0].Types, want) {
		t.Fatalf("Snapshot types = %v, want %v", items[0].Types, want)
	}

	data, err := provider.ReadRepresentation(ctx, 0, "text/x-mine", true)
	if err != nil || string(data) != "y" {
		t.Fatalf("read custom = (%q, %v), want (y, nil)", data, err)
	}
}

func TestSystemProviderWriteEmptyClears(t *testing.T) {
	t.Parallel()

	backend := &fakePlatformBackend{items: payloads{"text/plain": []byte("old")}}
	provider := &SystemProvider{backend: backend}

	if err := provider.Write(t.Context(), nil); err != nil {
		t.Fatalf("Write(nil) error: %v", err)
	}
	if len(backend.items) != 0 {
		t.Fatalf("stored %v, want an empty clipboard", backend.items)
	}
}

func TestSystemProviderClear(t *testing.T) {
	t.Parallel()

	backend := &fakePlatformBackend{items: payloads{"text/plain": []byte("old")}}
	provider := &SystemProvider{backend: backend}

	before := provider.ChangeCount()
	if err := provider.Clear(t.Context()); err != nil {
		t.Fatalf("Clear error: %v", err)
	}
	if len(backend.items) != 0 || provider.ChangeCount() == before {
		t.Fatalf("Clear left %v at count %d", backend.items, provider.ChangeCount())
	}
}

func TestChangeCounter(t *testing.T) {
	t.Parallel()

	var counter changeCounter
	if counter.changeCount() != 0 {
		t.Fatalf("zero counter = %d", counter.changeCount())
	}

	counter.bump()
	counter.bump()

	if counter.changeCount() != 2 {
		t.Fatalf("counter = %d, want 2", counter.changeCount())
	}
}

func TestPayloads(t *testing.T) {
	t.Parallel()

	original := payloads{"text/html": []byte("a"), "text/plain": []byte("b")}
	clone := original.clone()
	clone["text/plain"][0] = 'z'

	want := []string{"text/html", "text/plain"}
	if got := original.formats(); !slices.Equal(got, want) {
		t.Fatalf("formats = %v, want %v", got, want)
	}
	if string(original["text/plain"]) != "b" {
		t.Fatalf("clone shares storage: %q", original["text/plain"])
	}
}

func TestDedupeStrings(t *testing.T) {
	t.Parallel()

	got := dedupeStrings([]string{"", "text/plain", "image/png", "text/plain", ""})
	want := []string{"text/plain", "image/png"}
	if !slices.Equal(got, want) {
		t.Fatalf("dedupeStrings = %v, want %v", got, want)
	}
}
