//go:build js && wasm

package open

import (
	"errors"
	"syscall/js"
	"testing"
)

func TestBrowserOpenURL(t *testing.T) {
	previous := js.Global().Get("window")
	t.Cleanup(func() {
		js.Global().Set("window", previous)
	})

	window := js.Global().Get("Object").New()
	window.Set("open", js.Global().Get("Function").New(`
		this.recordedArguments = Array.from(arguments);
		return null;
	`))
	js.Global().Set("window", window)

	const address = "https://example.com"
	if err := URL(address); err != nil {
		t.Fatal(err)
	}

	recorded := window.Get("recordedArguments")
	wantArguments := []string{address, "_blank", "noopener,noreferrer"}
	if recorded.Length() != len(wantArguments) {
		t.Fatalf("window.open received %d arguments", recorded.Length())
	}
	for index, want := range wantArguments {
		if got := recorded.Index(index).String(); got != want {
			t.Errorf("argument %d = %q, want %q", index, got, want)
		}
	}

	window.Set("open", js.Undefined())
	if err := URL(address); !errors.Is(err, ErrUnsupported) {
		t.Errorf("missing window.open: %v", err)
	}
}

func TestBrowserPathsUnsupported(t *testing.T) {
	operations := map[string]func(string) error{
		"open":   Path,
		"reveal": Reveal,
	}
	for name, operation := range operations {
		for _, path := range []string{".", "not-in-virtual-filesystem"} {
			if err := operation(path); !errors.Is(err, ErrUnsupported) {
				t.Errorf("%s(%q): got %v, want ErrUnsupported", name, path, err)
			}
		}
	}
}
