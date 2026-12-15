//go:build js && wasm

package clipboard

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
	"syscall/js"
	"testing"
)

func installClipboard(t *testing.T) js.Value {
	t.Helper()

	mock := js.Global().Get("Function").New(`
		class ClipboardItem {
			constructor(payloads) {
				this.payloads = payloads;
				this.types = Object.keys(payloads);
			}

			async getType(mime) {
				return this.payloads[mime];
			}
		}

		const clipboard = {
			text: '',
			items: [],

			async writeText(text) {
				this.text = text;
			},

			async readText() {
				return this.text;
			},

			async write(items) {
				this.items = items;
			},

			async read() {
				return this.items;
			}
		};

		const originalNavigator = Object.getOwnPropertyDescriptor(globalThis, 'navigator');
		const originalItem = Object.getOwnPropertyDescriptor(globalThis, 'ClipboardItem');
		Object.defineProperty(globalThis, 'navigator', {
			configurable: true,
			value: { clipboard }
		});
		Object.defineProperty(globalThis, 'ClipboardItem', {
			configurable: true,
			value: ClipboardItem
		});

		return {
			clipboard,
			restore() {
				delete globalThis.navigator;
				delete globalThis.ClipboardItem;
				if (originalNavigator) {
					Object.defineProperty(globalThis, 'navigator', originalNavigator);
				}
				if (originalItem) {
					Object.defineProperty(globalThis, 'ClipboardItem', originalItem);
				}
			}
		};
	`).Invoke()
	t.Cleanup(func() {
		mock.Call("restore")
	})
	return mock.Get("clipboard")
}

func TestBrowserClipboardRoundTrip(t *testing.T) {
	installClipboard(t)
	clipboard := New()
	ctx := t.Context()

	if _, err := clipboard.WriteText(ctx, "雪").Await(ctx); err != nil {
		t.Fatal(err)
	}
	text, err := clipboard.ReadText(ctx).Await(ctx)
	if err != nil || text != "雪" {
		t.Fatalf("ReadText: %q, %v", text, err)
	}

	payload := []byte{0x89, 'P', 'N', 'G', 0, 0xff}
	if _, err := clipboard.Write(ctx, "image/png", payload).Await(ctx); err != nil {
		t.Fatal(err)
	}
	formats, err := clipboard.ListFormats(ctx).Await(ctx)
	if err != nil || !slices.Equal(formats, []string{"image/png"}) {
		t.Fatalf("ListFormats: %v, %v", formats, err)
	}
	data, err := clipboard.Read(ctx, "image/png").Await(ctx)
	if err != nil || !bytes.Equal(data, payload) {
		t.Fatalf("Read(image/png): %x, %v", data, err)
	}
}

func TestBrowserClipboardPermissionDenied(t *testing.T) {
	mock := installClipboard(t)
	mock.Set("readText", js.Global().Get("Function").New(`
		return Promise.reject(new Error('permission denied'));
	`))

	_, err := New().ReadText(t.Context()).Await(t.Context())
	if err == nil || !strings.Contains(err.Error(), "permission denied") {
		t.Fatalf("ReadText: %v", err)
	}
}

func TestCancellationBeforeClipboardSettles(t *testing.T) {
	pending := js.Global().Get("Function").New(`
		let resolve;
		const operation = new Promise(finish => {
			resolve = finish;
		});
		return { operation, resolve };
	`).Invoke()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := await(ctx, pending.Get("operation"))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("await: %v", err)
	}

	pending.Call("resolve", "late clipboard data")
	_, err = await(t.Context(), pending.Get("operation"))
	if err != nil {
		t.Fatalf("late settlement: %v", err)
	}
}

func TestClipboardWaitReleasesCallbacks(t *testing.T) {
	cases := []struct {
		name        string
		promiseBody string
		cancel      bool
	}{
		{name: "fulfilled", promiseBody: "return Promise.resolve('text')"},
		{name: "rejected", promiseBody: "return Promise.reject('denied')"},
		{name: "canceled", promiseBody: "return new Promise(() => {})", cancel: true},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if test.cancel {
				cancel()
			}

			released := js.Global().Get("Set").New()
			release := func(callback js.Func) {
				released.Call("add", callback.Value)
				callback.Release()
			}
			operation := js.Global().Get("Function").New(test.promiseBody).Invoke()
			_, _ = awaitWithRelease(ctx, operation, release)

			if count := released.Get("size").Int(); count != 3 {
				t.Errorf("released %d callbacks; want executor, fulfillment, and rejection", count)
			}
		})
	}
}
