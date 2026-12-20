//go:build linux

package clipboard

import (
	"errors"
	"slices"
	"testing"
)

// newTestLinuxBackend returns a backend whose X11 connections go to the given
// fake servers, one per owner it starts.
func newTestLinuxBackend(servers ...*fakeX11) *linuxBackend {
	next := 0

	return &linuxBackend{
		env: linuxEnv{display: ":0"},
		endpoint: func() (x11Endpoint, error) {
			endpoint := servers[next%len(servers)].endpoint
			next++

			return endpoint, nil
		},
	}
}

func TestCaptureLinuxEnv(t *testing.T) {
	t.Setenv("WAYLAND_DISPLAY", "wayland-0")
	t.Setenv("DISPLAY", ":7")
	t.Setenv("XAUTHORITY", "/run/user/1000/xauth")

	env := captureLinuxEnv()
	if !env.wayland || env.display != ":7" || env.authority != "/run/user/1000/xauth" {
		t.Fatalf("captureLinuxEnv = %+v", env)
	}

	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("XAUTHORITY", "")
	t.Setenv("HOME", "/home/user")

	env = captureLinuxEnv()
	if env.wayland || env.authority != "/home/user/.Xauthority" {
		t.Fatalf("captureLinuxEnv fallback = %+v", env)
	}
}

func TestLinuxWriteServesAllFormatsTogether(t *testing.T) {
	server := newFakeX11(t)
	backend := newTestLinuxBackend(server)

	t.Cleanup(backend.holder.release)

	item := payloads{
		"text/plain":           []byte("plain"),
		"text/html":            []byte("<b>plain</b>"),
		"image/png":            {0x89, 'P', 'N', 'G'},
		"image/svg+xml":        []byte("<svg/>"),
		"web application/json": []byte(`{"a":1}`),
	}

	before := backend.changeCount()

	kept, err := backend.write(t.Context(), item)
	if err != nil || !slices.Equal(kept, item.formats()) {
		t.Fatalf("write = %v, %v; want %v", kept, err, item.formats())
	}

	if backend.changeCount() == before {
		t.Error("write did not advance the change count")
	}

	formats, err := backend.listFormats(t.Context())
	if err != nil || !slices.Equal(formats, item.formats()) {
		t.Fatalf("listFormats = %v, %v; want %v", formats, err, item.formats())
	}

	for mime, want := range item {
		got, err := backend.read(t.Context(), mime)
		if err != nil || string(got) != string(want) {
			t.Errorf("read %s = %q, %v; want %q", mime, got, err, want)
		}
	}

	if _, err := backend.read(t.Context(), "text/uri-list"); !errors.Is(err, errNotPresent) {
		t.Errorf("read absent format error = %v, want errNotPresent", err)
	}
}

func TestLinuxWriteReplacesPreviousOwner(t *testing.T) {
	first, second := newFakeX11(t), newFakeX11(t)
	backend := newTestLinuxBackend(first, second)

	t.Cleanup(backend.holder.release)

	multi := func(text string) payloads {
		return payloads{"text/plain": []byte(text), "text/html": []byte(text)}
	}

	if _, err := backend.write(t.Context(), multi("one")); err != nil {
		t.Fatal(err)
	}

	previous := backend.holder.owner

	if _, err := backend.write(t.Context(), multi("two")); err != nil {
		t.Fatal(err)
	}

	select {
	case <-previous.Done():
	default:
		t.Fatal("second write left the first owner running")
	}

	got, err := backend.read(t.Context(), "text/plain")
	if err != nil || string(got) != "two" {
		t.Fatalf("read = %q, %v; want two", got, err)
	}
}

func TestLinuxClearReleasesOwner(t *testing.T) {
	server := newFakeX11(t)
	backend := newTestLinuxBackend(server)

	_, err := backend.write(t.Context(), payloads{
		"text/plain": []byte("a"),
		"text/html":  []byte("b"),
	})
	if err != nil {
		t.Fatal(err)
	}

	owner := backend.holder.owner
	before := backend.changeCount()

	_ = backend.clear(t.Context())

	select {
	case <-owner.Done():
	default:
		t.Fatal("clear left the owner running")
	}

	if backend.changeCount() == before {
		t.Error("clear did not advance the change count")
	}

	if _, ok := backend.holder.active(); ok {
		t.Error("holder still active after clear")
	}
}

func TestLinuxWriteRejectsUnsupportedFormats(t *testing.T) {
	backend := newTestLinuxBackend(newFakeX11(t))

	_, err := backend.write(t.Context(), payloads{"image/jpeg": {1}})
	if !errors.Is(err, ErrUnsupported) {
		t.Fatalf("write error = %v, want ErrUnsupported", err)
	}
}

func TestLinuxWriteCustomOnlyUsesOwner(t *testing.T) {
	server := newFakeX11(t)
	backend := newTestLinuxBackend(server)

	t.Cleanup(backend.holder.release)

	kept, err := backend.write(t.Context(), payloads{"web text/x-only": []byte("v")})
	if err != nil || !slices.Equal(kept, []string{"web text/x-only"}) {
		t.Fatalf("write = %v, %v", kept, err)
	}

	got, err := backend.read(t.Context(), "web text/x-only")
	if err != nil || string(got) != "v" {
		t.Fatalf("read = %q, %v", got, err)
	}
}

func TestLinuxWriteWithoutDisplayFallsBack(t *testing.T) {
	backend := &linuxBackend{env: linuxEnv{}}

	if _, ok := backend.serve(newSelectionItem(payloads{"text/plain": []byte("x")})); ok {
		t.Fatal("serve succeeded without a display")
	}
}

func TestWellKnownOnly(t *testing.T) {
	got := wellKnownOnly(payloads{
		"text/plain": []byte("a"),
		"image/jpeg": {1},
		"web text/x": {2},
	})

	if len(got) != 1 || string(got["text/plain"]) != "a" {
		t.Fatalf("wellKnownOnly = %v", got)
	}
}
