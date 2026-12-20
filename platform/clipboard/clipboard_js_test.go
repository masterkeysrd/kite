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

func writeOneItem(mime string, data []byte) []coreclip.WriteItem {
	return []coreclip.WriteItem{{
		Representations: []coreclip.WriteRepresentation{{MIME: mime, Data: data}},
	}}
}

func TestBrowserClipboardRoundTrip(t *testing.T) {
	installClipboard(t)
	provider := New()
	ctx := t.Context()

	if err := provider.Write(ctx, writeOneItem("text/plain", []byte("雪"))); err != nil {
		t.Fatal(err)
	}
	text, err := provider.ReadRepresentation(ctx, 0, "text/plain", false)
	if err != nil || string(text) != "雪" {
		t.Fatalf("read text/plain: %q, %v", text, err)
	}

	payload := []byte{0x89, 'P', 'N', 'G', 0, 0xff}
	before := provider.ChangeCount()
	if err := provider.Write(ctx, writeOneItem("image/png", payload)); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if provider.ChangeCount() == before {
		t.Fatal("Write did not advance the change count")
	}
	_, items, err := provider.Snapshot(ctx)
	want := []coreclip.Representation{{MIME: "image/png"}}
	if err != nil || len(items) != 1 || !slices.Equal(items[0].Types, want) {
		t.Fatalf("Snapshot: %v, %v; want %v", items, err, want)
	}
	data, err := provider.ReadRepresentation(ctx, 0, "image/png", false)
	if err != nil || !bytes.Equal(data, payload) {
		t.Fatalf("read image/png: %x, %v", data, err)
	}
	_, err = provider.ReadRepresentation(ctx, 0, "text/html", false)
	if !errors.Is(err, errNotPresent) {
		t.Fatalf("read text/html error = %v, want errNotPresent", err)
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
			item := payloads{
				"text/plain": []byte("Hello"),
				"text/html":  []byte("<b>Hello</b>"),
				"x/unknown":  {1},
			}
			backend := newPlatformBackend()
			kept, err := backend.write(ctx, item)
			if err != nil || !slices.Equal(kept, tc.want) || mock.Get("writes").Int() != 1 {
				t.Fatalf("write = %v, %v; want one write of %v", kept, err, tc.want)
			}
			formats, err := backend.listFormats(ctx)
			if err != nil || !slices.Equal(formats, tc.want) {
				t.Fatalf("stored formats = %v, %v; want %v", formats, err, tc.want)
			}
			if mock.Get("items").Length() != 1 {
				t.Fatal("expected one ClipboardItem")
			}
			for _, mime := range tc.want {
				got, err := backend.read(ctx, mime)
				if err != nil || !bytes.Equal(got, item[mime]) {
					t.Fatalf("read %s = %q, %v; want %q", mime, got, err, item[mime])
				}
			}
		})
	}
}

func TestBrowserClear(t *testing.T) {
	mock := installClipboard(t)
	provider := New()
	ctx := t.Context()

	if err := provider.Write(ctx, writeOneItem("text/plain", []byte("x"))); err != nil {
		t.Fatal(err)
	}
	before := provider.ChangeCount()
	if err := provider.Clear(ctx); err != nil {
		t.Fatalf("Clear: %v", err)
	}
	if provider.ChangeCount() == before || mock.Get("text").String() != "" {
		t.Fatalf(
			"Clear left text %q at count %d",
			mock.Get("text").String(), provider.ChangeCount(),
		)
	}
}

func TestBrowserClipboardPermissionDenied(t *testing.T) {
	mock := installClipboard(t)
	mock.Set("readText", js.Global().Get("Function").New(`
		return Promise.reject(new Error('permission denied'));
	`))

	_, err := New().ReadRepresentation(t.Context(), 0, "text/plain", false)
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
