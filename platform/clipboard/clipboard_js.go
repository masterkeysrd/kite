//go:build js && wasm

package clipboard

import (
	"context"
	"errors"
	"syscall/js"
)

type browserBackend struct{ *changeCounter }

var _ platformBackend = browserBackend{}

func newPlatformBackend() platformBackend {
	return browserBackend{changeCounter: new(changeCounter)}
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

	return nil, errNotPresent
}

func (b browserBackend) clear(ctx context.Context) (err error) {
	defer catchException(&err)
	board, err := browserClipboard(ctx)
	if err != nil {
		return err
	}

	if board.Get("writeText").Type() != js.TypeFunction {
		return ErrUnsupported
	}

	if _, err := await(ctx, board.Call("writeText", "")); err != nil {
		return err
	}

	b.bump()

	return nil
}

func (b browserBackend) write(ctx context.Context, item payloads) (kept []string, err error) {
	defer catchException(&err)
	defer func() {
		if err == nil {
			b.bump()
		}
	}()
	board, err := browserClipboard(ctx)
	if err != nil {
		return nil, err
	}

	ctor := js.Global().Get("ClipboardItem")
	blob := js.Global().Get("Blob")
	constructors := ctor.Type() == js.TypeFunction && blob.Type() == js.TypeFunction
	rich := constructors && board.Get("write").Type() == js.TypeFunction
	plain := board.Get("writeText").Type() == js.TypeFunction
	if text, ok := item["text/plain"]; ok && (!rich || len(item) == 1) && plain {
		if _, err := await(ctx, board.Call("writeText", string(text))); err != nil {
			return nil, err
		}

		return []string{"text/plain"}, nil
	}
	if !rich {
		return nil, ErrUnsupported
	}

	payloads := js.Global().Get("Object").New()
	var formats []string
	for _, mime := range item.formats() {
		if !browserSupports(ctor, mime) {
			continue
		}

		data := item[mime]
		bytes := js.Global().Get("Uint8Array").New(len(data))
		js.CopyBytesToJS(bytes, data)
		payloads.Set(mime, blob.New([]any{bytes}, map[string]any{"type": mime}))
		formats = append(formats, mime)
	}
	if len(formats) == 0 {
		return nil, ErrUnsupported
	}

	entry := ctor.New(payloads)
	if _, err := await(ctx, board.Call("write", []any{entry})); err != nil {
		return nil, err
	}

	return formats, nil
}

func browserSupports(ctor js.Value, mime string) bool {
	if ctor.Get("supports").Type() == js.TypeFunction {
		return ctor.Call("supports", mime).Bool()
	}

	return mime == "text/plain" || mime == "text/html" || mime == "image/png"
}
