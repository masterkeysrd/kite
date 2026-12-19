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

	coreclip "github.com/masterkeysrd/kite/core/clipboard"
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
			writes: 0,

			async writeText(text) {
				this.writes++;
				this.text = text;
				this.items = [new ClipboardItem({'text/plain': new Blob([text])})];
			},

			async readText() {
				return this.text;
			},

			async write(items) {
				this.writes++;
				this.items = items;
				const plain = items[0].payloads['text/plain'];
				this.text = plain ? await plain.text() : '';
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
	kept, err := clipboard.Write(ctx, coreclip.Item{"image/png": payload}).Await(ctx)
	if err != nil || !slices.Equal(kept, []string{"image/png"}) {
		t.Fatalf("Write = %v, %v; want image/png", kept, err)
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

func TestBrowserItemReplacement(t *testing.T) {
	for _, tc := range []struct {
		name string
		want []string
	}{
		{name: "rich", want: []string{"text/html", "text/plain"}},
		{name: "text only", want: []string{"text/plain"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mock := installClipboard(t)
			if tc.name == "text only" {
				mock.Delete("write")
			}
			ctx := t.Context()
			item := coreclip.Item{
				"text/plain": []byte("Hello"),
				"text/html":  []byte("<b>Hello</b>"),
				"x/unknown":  {1},
			}
			cb := New()
			kept, err := cb.Write(ctx, item).Await(ctx)
			if err != nil || !slices.Equal(kept, tc.want) || mock.Get("writes").Int() != 1 {
				t.Fatalf("write = %v, %v; want one write of %v", kept, err, tc.want)
			}
			formats, err := cb.ListFormats(ctx).Await(ctx)
			if err != nil || !slices.Equal(formats, tc.want) {
				t.Fatalf("stored formats = %v, %v; want %v", formats, err, tc.want)
			}
			if mock.Get("items").Length() != 1 {
				t.Fatal("expected one ClipboardItem")
			}
			for _, mime := range tc.want {
				got, err := cb.Read(ctx, mime).Await(ctx)
				if err != nil || !bytes.Equal(got, item[mime]) {
					t.Fatalf("read %s = %q, %v; want %q", mime, got, err, item[mime])
				}
			}
		})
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
