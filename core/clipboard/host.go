package clipboard

import (
	"context"
	"fmt"
	"slices"

	"github.com/masterkeysrd/kite/core/blob"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/promise"
	"github.com/masterkeysrd/kite/core/scheduler"
)

const (
	mimePlain = "text/plain"
	mimeHTML  = "text/html"
)

// HostConfig describes the host a [HostClipboard] belongs to.
type HostConfig struct {
	// Provider is the system clipboard behind the host. Nil makes every
	// operation reject with [dom.NotSupportedError].
	Provider Provider
	// Loop is the host loop. Work runs on its background pool and every
	// promise settles on it. Nil runs work on plain goroutines and settles
	// in place.
	Loop scheduler.Scheduler
	// Target supplies the [dom.EventTarget] behavior, usually
	// [dom.Host.NewEventTarget]. Nil installs a target that ignores
	// listeners.
	Target dom.EventTarget
	// Context ends the clipboard's work when canceled. Nil means
	// [context.Background].
	Context context.Context
}

// HostClipboard is the per-host [Clipboard]. It owns the W3C algorithms and
// leaves raw access to its [Provider].
type HostClipboard struct {
	dom.EventTarget

	provider Provider
	loop     scheduler.Scheduler
	ctx      context.Context
	settleOn context.Context
}

var _ Clipboard = (*HostClipboard)(nil)

// NewHost creates the clipboard of one host.
func NewHost(cfg HostConfig) *HostClipboard {
	h := &HostClipboard{
		EventTarget: cfg.Target,
		provider:    cfg.Provider,
		loop:        cfg.Loop,
		ctx:         cfg.Context,
	}

	if h.EventTarget == nil {
		h.EventTarget = ignoringTarget{}
	}

	if h.provider == nil {
		h.provider = unavailable{}
	}

	if h.ctx == nil {
		h.ctx = context.Background()
	}

	h.settleOn = h.ctx
	if h.loop != nil {
		h.settleOn = scheduler.WithScheduler(h.ctx, h.loop)
	}

	return h
}

// Read resolves with lazy sanitized items; no payload is read before
// [Item.GetType].
func (h *HostClipboard) Read() *promise.Promise[[]*Item] {
	return h.ReadWith(ReadOptions{})
}

// ReadWith is [HostClipboard.Read] configured by opts. It rejects with
// [dom.NotAllowedError] when opts.Unsanitized names any format other than
// text/html.
func (h *HostClipboard) ReadWith(opts ReadOptions) *promise.Promise[[]*Item] {
	if err := checkUnsanitized(opts.Unsanitized); err != nil {
		return failed[[]*Item](h, err)
	}

	return runWork(h, func(ctx context.Context) ([]*Item, error) {
		count, infos, err := h.provider.Snapshot(ctx)
		if err != nil {
			return nil, err
		}

		return h.lazyItems(count, infos), nil
	})
}

// ReadText resolves with the text/plain data of the first item that has it
// and rejects with [dom.NotFoundError] when no item does.
func (h *HostClipboard) ReadText() *promise.Promise[string] {
	return runWork(h, func(ctx context.Context) (string, error) {
		_, infos, err := h.provider.Snapshot(ctx)
		if err != nil {
			return "", err
		}

		plain := Representation{MIME: mimePlain}
		for index, info := range infos {
			if !slices.Contains(info.Types, plain) {
				continue
			}

			data, err := h.provider.ReadRepresentation(ctx, index, mimePlain, false)

			return string(data), err
		}

		return "", fmt.Errorf("%w: the clipboard has no text/plain", dom.NotFoundError)
	})
}

// Write replaces the clipboard with items. No items clears it.
func (h *HostClipboard) Write(items ...*Item) *promise.Void {
	for _, item := range items {
		if err := checkWritable(item); err != nil {
			return failed[promise.None](h, err)
		}
	}

	items = slices.Clone(items)

	return runWork(h, func(ctx context.Context) (promise.None, error) {
		if len(items) == 0 {
			return promise.None{}, h.provider.Clear(ctx)
		}

		written, err := collectItems(ctx, items)
		if err != nil {
			return promise.None{}, err
		}

		return promise.None{}, h.provider.Write(ctx, written)
	})
}

// WriteText replaces the clipboard with one text/plain item.
func (h *HostClipboard) WriteText(text string) *promise.Void {
	item := WriteItem{
		Representations: []WriteRepresentation{{MIME: mimePlain, Data: []byte(text)}},
	}

	return runWork(h, func(ctx context.Context) (promise.None, error) {
		return promise.None{}, h.provider.Write(ctx, []WriteItem{item})
	})
}

// background starts fn on the host's worker pool.
func (h *HostClipboard) background(fn func(context.Context)) bool {
	if err := h.ctx.Err(); err != nil {
		return false
	}

	if h.loop == nil {
		go fn(h.ctx)

		return true
	}

	return h.loop.RunBackground(fn)
}

// settle runs fn on the host loop, or in place without a live loop.
func (h *HostClipboard) settle(fn func()) {
	if h.loop == nil || h.loop.IsStopped() {
		fn()

		return
	}

	h.loop.QueueMacrotask(fn)
}

// failed returns a promise on the host loop that is already rejected.
func failed[T any](h *HostClipboard, err error) *promise.Promise[T] {
	p, complete := promise.Deferred[T](h.settleOn)

	var zero T
	complete(zero, err)

	return p
}

// lazyItems builds the items for one snapshot.
func (h *HostClipboard) lazyItems(count uint64, infos []ProviderItem) []*Item {
	items := make([]*Item, len(infos))
	for index, info := range infos {
		style, err := normalizeStyle(info.PresentationStyle)
		if err != nil {
			style = PresentationUnspecified
		}

		item := &Item{
			style: style,
			cache: make(map[formatKey]*promise.Promise[*blob.Blob]),
			source: &itemSource{
				host:        h,
				provider:    h.provider,
				ctx:         h.settleOn,
				index:       index,
				changeCount: count,
			},
		}

		for _, rep := range info.Types {
			key := formatKey{essence: rep.MIME, custom: rep.IsCustom}
			if !slices.Contains(item.keys, key) {
				item.keys = append(item.keys, key)
			}
		}

		items[index] = item
	}

	return items
}

// runWork runs fn on a worker and settles the result on the host loop.
func runWork[T any](h *HostClipboard, fn func(context.Context) (T, error)) *promise.Promise[T] {
	p, complete := promise.Deferred[T](h.settleOn)

	accepted := h.background(func(ctx context.Context) {
		value, err := fn(ctx)

		h.settle(func() { complete(value, err) })
	})
	if !accepted {
		var zero T
		complete(zero, context.Canceled)
	}

	return p
}

// checkUnsanitized allows only text/html in ReadOptions.Unsanitized.
func checkUnsanitized(formats []string) error {
	for _, raw := range formats {
		key, _, err := parseFormat(raw)
		if err != nil || key.custom || key.essence != mimeHTML {
			return fmt.Errorf("%w: cannot read %q unsanitized", dom.NotAllowedError, raw)
		}
	}

	return nil
}

// checkWritable rejects items the clipboard cannot carry.
func checkWritable(item *Item) error {
	if item == nil {
		return fmt.Errorf("%w: nil clipboard item", dom.NotAllowedError)
	}

	for _, key := range item.keys {
		if !Supports(key.String()) {
			return fmt.Errorf("%w: cannot write %q", dom.NotAllowedError, key.String())
		}
	}

	return nil
}

// collectItems resolves every representation of items into bytes. Any
// rejected representation rejects the whole write.
func collectItems(ctx context.Context, items []*Item) ([]WriteItem, error) {
	written := make([]WriteItem, 0, len(items))

	for _, item := range items {
		out := WriteItem{PresentationStyle: item.style}

		for _, key := range item.keys {
			data, err := representationBytes(ctx, item, key)
			if err != nil {
				return nil, err
			}

			out.Representations = append(out.Representations, WriteRepresentation{
				MIME:     key.essence,
				IsCustom: key.custom,
				Data:     data,
			})
		}

		written = append(written, out)
	}

	return written, nil
}

// representationBytes awaits one representation and reads its bytes.
func representationBytes(ctx context.Context, item *Item, key formatKey) ([]byte, error) {
	b, err := item.GetType(key.String()).Await(ctx)
	if err == nil {
		var data []byte

		data, err = b.Bytes()
		if err == nil {
			return data, nil
		}
	}

	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, ctxErr
	}

	return nil, fmt.Errorf("%w: %w", dom.NotAllowedError, err)
}

// ignoringTarget is the [dom.EventTarget] of a host without one.
type ignoringTarget struct{}

var _ dom.EventTarget = ignoringTarget{}

// AddEventListener ignores the listener.
func (ignoringTarget) AddEventListener(
	dom.EventType,
	dom.Listener,
	...dom.ListenerOption,
) dom.Subscription {
	return ignoredSubscription{}
}

// DispatchEvent reports that nothing prevented the event.
func (ignoringTarget) DispatchEvent(dom.Event) bool { return true }

// ignoredSubscription has nothing to cancel.
type ignoredSubscription struct{}

var _ dom.Subscription = ignoredSubscription{}

// Cancel does nothing.
func (ignoredSubscription) Cancel() {}

// unavailable is the [Provider] of a host without a system clipboard.
type unavailable struct{}

var _ Provider = unavailable{}

var errUnavailable = fmt.Errorf("%w: no system clipboard", dom.NotSupportedError)

// ChangeCount always returns zero.
func (unavailable) ChangeCount() uint64 { return 0 }

// Snapshot fails.
func (unavailable) Snapshot(context.Context) (uint64, []ProviderItem, error) {
	return 0, nil, errUnavailable
}

// ReadRepresentation fails.
func (unavailable) ReadRepresentation(context.Context, int, string, bool) ([]byte, error) {
	return nil, errUnavailable
}

// Write fails.
func (unavailable) Write(context.Context, []WriteItem) error { return errUnavailable }

// Clear fails.
func (unavailable) Clear(context.Context) error { return errUnavailable }
