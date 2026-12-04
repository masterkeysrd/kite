//go:build js && wasm

package clipboard

import (
	"context"
	"errors"
	"syscall/js"
)

type browserBackend struct{}

var _ platformBackend = browserBackend{}

func newPlatformBackend() platformBackend {
	return browserBackend{}
}

func browserClipboard(ctx context.Context) (js.Value, error) {
	if err := ctx.Err(); err != nil {
		return js.Undefined(), err
	}

	navigator := js.Global().Get("navigator")
	if navigator.Truthy() {
		clipboard := navigator.Get("clipboard")
		if clipboard.Truthy() {
			return clipboard, nil
		}
	}
	return js.Undefined(), ErrUnsupported
}

func catchException(err *error) {
	if failure := recover(); failure != nil {
		if exception, ok := failure.(js.Error); ok {
			*err = exception
			return
		}
		panic(failure)
	}
}

func await(ctx context.Context, operation js.Value) (js.Value, error) {
	return awaitWithRelease(ctx, operation, js.Func.Release)
}

func awaitWithRelease(
	ctx context.Context,
	operation js.Value,
	release func(js.Func),
) (js.Value, error) {
	type result struct {
		value js.Value
		err   error
	}
	settled := make(chan result, 1)

	var cancelWait js.Value
	executor := js.FuncOf(func(_ js.Value, args []js.Value) any {
		resolve, reject := args[0], args[1]
		cancelWait = resolve
		operation.Call("then", resolve, reject)
		return nil
	})
	defer release(executor)
	wait := js.Global().Get("Promise").New(executor)

	fulfilled := js.FuncOf(func(_ js.Value, args []js.Value) any {
		settled <- result{value: args[0]}
		return nil
	})
	defer release(fulfilled)

	rejected := js.FuncOf(func(_ js.Value, args []js.Value) any {
		message := js.Global().Get("String").Invoke(args[0]).String()
		settled <- result{err: errors.New(message)}
		return nil
	})
	defer release(rejected)
	wait.Call("then", fulfilled, rejected)

	select {
	case answer := <-settled:
		if err := ctx.Err(); err != nil {
			return js.Undefined(), err
		}
		return answer.value, answer.err
	case <-ctx.Done():
		cancelWait.Invoke(js.Undefined())
		<-settled
		return js.Undefined(), ctx.Err()
	}
}

func (browserBackend) listFormats(ctx context.Context) (formats []string, err error) {
	defer catchException(&err)
	clipboard, err := browserClipboard(ctx)
	if err != nil {
		return nil, err
	}

	if clipboard.Get("read").Type() != js.TypeFunction {
		if clipboard.Get("readText").Type() == js.TypeFunction {
			return []string{"text/plain"}, nil
		}
		return nil, ErrUnsupported
	}

	items, err := await(ctx, clipboard.Call("read"))
	if err != nil {
		return nil, err
	}
	for index := range items.Length() {
		types := items.Index(index).Get("types")
		for format := range types.Length() {
			formats = append(formats, types.Index(format).String())
		}
	}
	return formats, nil
}

func (browserBackend) read(ctx context.Context, mime string) (data []byte, err error) {
	defer catchException(&err)
	clipboard, err := browserClipboard(ctx)
	if err != nil {
		return nil, err
	}

	if mime == "text/plain" && clipboard.Get("readText").Type() == js.TypeFunction {
		text, err := await(ctx, clipboard.Call("readText"))
		if err != nil {
			return nil, err
		}
		return []byte(text.String()), nil
	}
	if clipboard.Get("read").Type() != js.TypeFunction {
		return nil, ErrUnsupported
	}

	items, err := await(ctx, clipboard.Call("read"))
	if err != nil {
		return nil, err
	}
	for index := range items.Length() {
		item := items.Index(index)
		if !item.Get("types").Call("includes", mime).Bool() {
			continue
		}

		blob, err := await(ctx, item.Call("getType", mime))
		if err != nil {
			return nil, err
		}
		buffer, err := await(ctx, blob.Call("arrayBuffer"))
		if err != nil {
			return nil, err
		}

		bytes := js.Global().Get("Uint8Array").New(buffer)
		data = make([]byte, bytes.Length())
		js.CopyBytesToGo(data, bytes)
		return data, nil
	}
	return nil, ErrUnsupported
}

func (browserBackend) write(ctx context.Context, mime string, data []byte) (err error) {
	defer catchException(&err)
	clipboard, err := browserClipboard(ctx)
	if err != nil {
		return err
	}

	if mime == "text/plain" && clipboard.Get("writeText").Type() == js.TypeFunction {
		_, err := await(ctx, clipboard.Call("writeText", string(data)))
		return err
	}

	itemConstructor := js.Global().Get("ClipboardItem")
	blobConstructor := js.Global().Get("Blob")
	if itemConstructor.Type() != js.TypeFunction || blobConstructor.Type() != js.TypeFunction {
		return ErrUnsupported
	}
	if clipboard.Get("write").Type() != js.TypeFunction {
		return ErrUnsupported
	}

	bytes := js.Global().Get("Uint8Array").New(len(data))
	js.CopyBytesToJS(bytes, data)
	blob := blobConstructor.New([]any{bytes}, map[string]any{"type": mime})
	item := itemConstructor.New(map[string]any{mime: blob})
	_, err = await(ctx, clipboard.Call("write", []any{item}))
	return err
}
