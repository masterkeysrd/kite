package clipboard

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/masterkeysrd/kite/core/blob"
	coreclip "github.com/masterkeysrd/kite/core/clipboard"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/promise"
	"github.com/masterkeysrd/kite/core/scheduler"
	"github.com/masterkeysrd/kite/internal/htmlsanitize"
)

const (
	mimePlain = "text/plain"
	mimeHTML  = "text/html"
)

// HostConfig describes the host a [Host] belongs to.
type HostConfig struct {
	// Provider is the system clipboard behind the host. Nil makes every
	// operation reject with [dom.NotSupportedError].
	Provider coreclip.Provider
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
	// Hub joins the hosts of one application: every write through any of
	// them reaches all of them, and they share one change ID partition. Nil
	// gives the host a hub of its own.
	Hub *Hub
	// Dispatch delivers clipboardchange events. Hosts pass a function that
	// fires the event as trusted. Nil dispatches through Target.
	Dispatch func(dom.Event)
	// Policy gates reads, writes and clipboardchange. The zero value trusts
	// the application.
	Policy Policy
	// Now is the host clock behind user activation. Nil means [time.Now].
	Now func() time.Time
}

// Host is the per-host [coreclip.Clipboard]. It owns the W3C algorithms and
// leaves raw access to its [coreclip.Provider].
type Host struct {
	dom.EventTarget

	provider coreclip.Provider
	loop     scheduler.Scheduler
	ctx      context.Context
	settleOn context.Context
	hub      *Hub
	fire     func(dom.Event)
	notice   changeNotice

	policy     Policy
	activation Activation
}

var _ coreclip.Clipboard = (*Host)(nil)

// NewHost creates the clipboard of one host.
func NewHost(cfg HostConfig) *Host {
	h := &Host{
		EventTarget: cfg.Target,
		provider:    cfg.Provider,
		loop:        cfg.Loop,
		ctx:         cfg.Context,
		hub:         cfg.Hub,
		fire:        cfg.Dispatch,
		policy:      cfg.Policy,
	}

	h.activation.Now = cfg.Now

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

	if h.hub == nil {
		h.hub = NewHub()
	}

	h.notice.last = h.provider.ChangeCount()
	h.hub.join(h)
	context.AfterFunc(h.ctx, h.Close)

	return h
}

// Read resolves with lazy sanitized items; no payload is read before
// [coreclip.Item.GetType].
func (h *Host) Read() *promise.Promise[[]coreclip.Item] {
	return h.ReadWith(coreclip.ReadOptions{})
}

// ReadWith is [Host.Read] configured by opts. It rejects with
// [dom.NotAllowedError] when opts.Unsanitized names any format other than
// text/html. Without text/html there, GetType sanitizes text/html data.
func (h *Host) ReadWith(opts coreclip.ReadOptions) *promise.Promise[[]coreclip.Item] {
	if err := checkUnsanitized(opts.Unsanitized); err != nil {
		return failed[[]coreclip.Item](h, err)
	}

	if err := h.checkRead(); err != nil {
		return failed[[]coreclip.Item](h, err)
	}

	rawHTML := len(opts.Unsanitized) > 0

	return runWork(h, func(ctx context.Context) ([]coreclip.Item, error) {
		count, infos, err := h.provider.Snapshot(ctx)
		if err != nil {
			return nil, err
		}

		return h.lazyItems(count, infos, rawHTML), nil
	})
}

// ReadText resolves with the text/plain data of the first item that has it
// and rejects with [dom.NotFoundError] when no item does.
func (h *Host) ReadText() *promise.Promise[string] {
	if err := h.checkRead(); err != nil {
		return failed[string](h, err)
	}

	return runWork(h, func(ctx context.Context) (string, error) {
		_, infos, err := h.provider.Snapshot(ctx)
		if err != nil {
			return "", err
		}

		plain := coreclip.Representation{MIME: mimePlain}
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
func (h *Host) Write(items ...coreclip.Item) *promise.Void {
	for _, item := range items {
		if err := checkWritable(item); err != nil {
			return failed[promise.None](h, err)
		}
	}

	if err := h.checkWrite(); err != nil {
		return failed[promise.None](h, err)
	}

	items = slices.Clone(items)

	return runWork(h, func(ctx context.Context) (promise.None, error) {
		if len(items) == 0 {
			return promise.None{}, h.changed(h.provider.Clear(ctx))
		}

		written, err := collectItems(ctx, items)
		if err != nil {
			return promise.None{}, err
		}

		return promise.None{}, h.changed(h.provider.Write(ctx, written))
	})
}

// WriteText replaces the clipboard with one text/plain item.
func (h *Host) WriteText(text string) *promise.Void {
	if err := h.checkWrite(); err != nil {
		return failed[promise.None](h, err)
	}

	item := coreclip.WriteItem{
		Representations: []coreclip.WriteRepresentation{{MIME: mimePlain, Data: []byte(text)}},
	}

	return runWork(h, func(ctx context.Context) (promise.None, error) {
		return promise.None{}, h.changed(h.provider.Write(ctx, []coreclip.WriteItem{item}))
	})
}

// changed reports a successful provider write to every host of the hub and
// passes err through.
func (h *Host) changed(err error) error {
	if err == nil {
		h.hub.Notify()
	}

	return err
}

// background starts fn on the host's worker pool.
func (h *Host) background(fn func(context.Context)) bool {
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
func (h *Host) settle(fn func()) {
	if h.loop == nil || h.loop.IsStopped() {
		fn()

		return
	}

	h.loop.QueueMacrotask(fn)
}

// lazyItems builds the items for one snapshot.
func (h *Host) lazyItems(
	count uint64,
	infos []coreclip.ProviderItem,
	rawHTML bool,
) []coreclip.Item {
	items := make([]coreclip.Item, len(infos))
	for index, info := range infos {
		style, err := normalizeStyle(info.PresentationStyle)
		if err != nil {
			style = coreclip.PresentationUnspecified
		}

		item := &lazyItem{
			host:              h,
			index:             index,
			changeCountAtRead: count,
			rawHTML:           rawHTML,
			style:             style,
			cache:             make(map[formatKey]*promise.Promise[*blob.Blob]),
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

// failed returns a promise on the host loop that is already rejected.
func failed[T any](h *Host, err error) *promise.Promise[T] {
	p, complete := promise.Deferred[T](h.settleOn)

	var zero T
	complete(zero, err)

	return p
}

// runWork runs fn on a worker and settles the result on the host loop.
func runWork[T any](h *Host, fn func(context.Context) (T, error)) *promise.Promise[T] {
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
func checkWritable(item coreclip.Item) error {
	if item == nil {
		return fmt.Errorf("%w: nil clipboard item", dom.NotAllowedError)
	}

	for _, typ := range item.Types() {
		if !coreclip.Supports(typ) {
			return fmt.Errorf("%w: cannot write %q", dom.NotAllowedError, typ)
		}
	}

	return nil
}

// collectItems resolves every representation of items into bytes. Any
// rejected representation rejects the whole write.
func collectItems(ctx context.Context, items []coreclip.Item) ([]coreclip.WriteItem, error) {
	written := make([]coreclip.WriteItem, 0, len(items))

	for _, item := range items {
		out := coreclip.WriteItem{PresentationStyle: item.PresentationStyle()}

		for _, typ := range item.Types() {
			key, _, err := parseFormat(typ)
			if err != nil {
				return nil, fmt.Errorf("%w: %w", dom.NotAllowedError, err)
			}

			data, err := representationBytes(ctx, item, typ)
			if err != nil {
				return nil, err
			}

			out.Representations = append(out.Representations, coreclip.WriteRepresentation{
				MIME:     key.essence,
				IsCustom: key.custom,
				Data:     sanitizeForKey(key, data),
			})
		}

		written = append(written, out)
	}

	return written, nil
}

// representationBytes awaits one representation and reads its bytes.
func representationBytes(ctx context.Context, item coreclip.Item, typ string) ([]byte, error) {
	b, err := item.GetType(typ).Await(ctx)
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

// sanitizeForKey sanitizes the bytes of a well-known text/html format. Other
// formats, including "web " custom ones and images, pass through.
func sanitizeForKey(key formatKey, data []byte) []byte {
	if key.custom || key.essence != mimeHTML {
		return data
	}

	return htmlsanitize.Sanitize(data)
}

// formatKey identifies a representation. Custom formats never collide with
// well-known formats of the same essence.
type formatKey struct {
	essence string
	custom  bool
}

// String returns the type string a page would see.
func (k formatKey) String() string {
	if k.custom {
		return coreclip.CustomPrefix + k.essence
	}

	return k.essence
}

// parseFormat splits the "web " prefix and parses the MIME type. It returns
// the key and the normalized MIME type for blobs.
func parseFormat(raw string) (key formatKey, mime string, err error) {
	rest, custom := strings.CutPrefix(raw, coreclip.CustomPrefix)

	essence, mime, err := blob.ParseMIME(rest)
	if err != nil {
		return formatKey{}, "", fmt.Errorf("%w: invalid clipboard type %q", dom.TypeError, raw)
	}

	return formatKey{essence: essence, custom: custom}, mime, nil
}

// normalizeStyle maps the zero value to unspecified and rejects unknown ones.
func normalizeStyle(style coreclip.PresentationStyle) (coreclip.PresentationStyle, error) {
	switch style {
	case "", coreclip.PresentationUnspecified:
		return coreclip.PresentationUnspecified, nil
	case coreclip.PresentationInline, coreclip.PresentationAttachment:
		return style, nil
	default:
		return "", fmt.Errorf("%w: unknown presentation style %q", dom.TypeError, style)
	}
}

// errStale reports a clipboard that changed after the item was read.
var errStale = fmt.Errorf("%w: the clipboard changed after it was read", dom.InvalidStateError)

// lazyItem is an [coreclip.Item] from [Host.Read]. It reads a payload from the
// provider only when asked, and only while the clipboard is unchanged.
type lazyItem struct {
	host              *Host
	index             int
	changeCountAtRead uint64
	rawHTML           bool
	style             coreclip.PresentationStyle
	keys              []formatKey

	mu    sync.Mutex
	cache map[formatKey]*promise.Promise[*blob.Blob]
}

var _ coreclip.Item = (*lazyItem)(nil)

// PresentationStyle returns the presentation hint, never empty.
func (it *lazyItem) PresentationStyle() coreclip.PresentationStyle { return it.style }

// Types returns a fresh copy of the type strings in item order.
func (it *lazyItem) Types() []string {
	types := make([]string, len(it.keys))
	for i, key := range it.keys {
		types[i] = key.String()
	}

	return types
}

// HasType reports whether the item has a representation named mimeType.
func (it *lazyItem) HasType(mimeType string) bool {
	key, _, err := parseFormat(mimeType)
	if err != nil {
		return false
	}

	return slices.Contains(it.keys, key)
}

// GetType resolves with the representation named mimeType as a Blob. It
// rejects with [dom.TypeError] for an invalid type and [dom.NotFoundError]
// for a missing one, and with [dom.InvalidStateError], even for a cached
// type, once the system clipboard changed after the read. Concurrent calls
// share one read.
func (it *lazyItem) GetType(mimeType string) *promise.Promise[*blob.Blob] {
	key, mime, err := parseFormat(mimeType)
	if err != nil {
		return it.rejected(err)
	}

	if !slices.Contains(it.keys, key) {
		return it.rejected(fmt.Errorf("%w: clipboard has no %q", dom.NotFoundError, mimeType))
	}

	it.mu.Lock()
	if it.host.provider.ChangeCount() != it.changeCountAtRead {
		it.mu.Unlock()

		return it.rejected(errStale)
	}

	if cached, ok := it.cache[key]; ok {
		it.mu.Unlock()

		return cached
	}

	p, complete := promise.Deferred[*blob.Blob](it.host.settleOn)
	it.cache[key] = p
	it.mu.Unlock()

	it.fetch(key, mime, func(b *blob.Blob, err error) {
		if err != nil {
			it.forget(key, p)
		}

		complete(b, err)
	})

	return p
}

// rejected returns a promise on the host loop already rejected with err.
func (it *lazyItem) rejected(err error) *promise.Promise[*blob.Blob] {
	return failed[*blob.Blob](it.host, err)
}

// forget drops a failed read so that a later call can try again.
func (it *lazyItem) forget(key formatKey, p *promise.Promise[*blob.Blob]) {
	it.mu.Lock()
	defer it.mu.Unlock()

	if it.cache[key] == p {
		delete(it.cache, key)
	}
}

// fetch reads one payload on a worker and calls done on the host loop.
func (it *lazyItem) fetch(key formatKey, mime string, done func(*blob.Blob, error)) {
	host := it.host

	accepted := host.background(func(ctx context.Context) {
		data, err := host.provider.ReadRepresentation(ctx, it.index, key.essence, key.custom)
		if err == nil && host.provider.ChangeCount() != it.changeCountAtRead {
			err = errStale
		}

		var b *blob.Blob
		if err == nil {
			if !it.rawHTML {
				data = sanitizeForKey(key, data)
			}

			b = blob.FromBytes(data, mime)
		}

		host.settle(func() { done(b, err) })
	})
	if !accepted {
		done(nil, context.Canceled)
	}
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

// unavailable is the [coreclip.Provider] of a host without a system clipboard.
type unavailable struct{}

var _ coreclip.Provider = unavailable{}

var errUnavailable = fmt.Errorf("%w: no system clipboard", dom.NotSupportedError)

// ChangeCount always returns zero.
func (unavailable) ChangeCount() uint64 { return 0 }

// Snapshot fails.
func (unavailable) Snapshot(context.Context) (uint64, []coreclip.ProviderItem, error) {
	return 0, nil, errUnavailable
}

// ReadRepresentation fails.
func (unavailable) ReadRepresentation(context.Context, int, string, bool) ([]byte, error) {
	return nil, errUnavailable
}

// Write fails.
func (unavailable) Write(context.Context, []coreclip.WriteItem) error { return errUnavailable }

// Clear fails.
func (unavailable) Clear(context.Context) error { return errUnavailable }
