package clipboard

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"slices"
	"sync"

	coreclip "github.com/masterkeysrd/kite/core/clipboard"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
)

const (
	mimePNG = "image/png"

	// changeIDSize is the size of a clipboardchange identifier in bytes.
	changeIDSize = 16

	// bootNonceSize is the size of the per-process secret behind change IDs.
	bootNonceSize = 32

	// sizeofUint64 is the encoded size of a change count.
	sizeofUint64 = 8
)

// mandatoryTypes lists the formats a clipboardchange event reports, in the
// order it reports them. Optional and "web " custom formats stay hidden.
var mandatoryTypes = []string{mimePlain, mimeHTML, mimePNG}

// bootNonce is the random secret of this process. Change IDs derived from it
// cannot be predicted or correlated across processes.
var bootNonce = sync.OnceValue(func() [bootNonceSize]byte {
	var nonce [bootNonceSize]byte

	// crypto/rand.Read never returns an error.
	_, _ = rand.Read(nonce[:])

	return nonce
})

// Partition separates the change IDs of unrelated applications. Hosts that
// share a Partition see the same ID for the same clipboard change.
type Partition [changeIDSize]byte

// NewPartition returns a random Partition.
func NewPartition() Partition {
	var partition Partition

	// crypto/rand.Read never returns an error.
	_, _ = rand.Read(partition[:])

	return partition
}

// ChangeIDFor derives the 128-bit clipboardchange identifier of one change:
// the first 16 bytes of SHA-256 over the process boot nonce, the big-endian
// change count and the partition.
func ChangeIDFor(changeCount uint64, partition Partition) [changeIDSize]byte {
	nonce := bootNonce()

	input := make([]byte, 0, bootNonceSize+sizeofUint64+len(partition))
	input = append(input, nonce[:]...)
	input = binary.BigEndian.AppendUint64(input, changeCount)
	input = append(input, partition[:]...)

	sum := sha256.Sum256(input)

	var id [changeIDSize]byte

	copy(id[:], sum[:changeIDSize])

	return id
}

// MandatoryTypes returns the mandatory formats (text/plain, text/html and
// image/png) that at least one of items offers, in a fixed order. Optional
// formats and "web " custom formats are left out. The result is never nil.
func MandatoryTypes(items []coreclip.ProviderItem) []string {
	types := make([]string, 0, len(mandatoryTypes))

	for _, mime := range mandatoryTypes {
		if offers(items, mime) {
			types = append(types, mime)
		}
	}

	return types
}

// offers reports whether any item carries the well-known format mime.
func offers(items []coreclip.ProviderItem, mime string) bool {
	want := coreclip.Representation{MIME: mime}

	return slices.ContainsFunc(items, func(item coreclip.ProviderItem) bool {
		return slices.Contains(item.Types, want)
	})
}

// Hub connects the hosts of one application that share a clipboard. A change
// reported to the Hub reaches every host, and every host derives the same
// change ID from the Hub's [Partition]. Its zero value is not usable; create
// one with [NewHub].
type Hub struct {
	partition Partition

	mu    sync.Mutex
	hosts []*Host
}

// NewHub creates a Hub with a fresh random [Partition].
func NewHub() *Hub { return &Hub{partition: NewPartition()} }

// Partition returns the partition the Hub's hosts share.
func (h *Hub) Partition() Partition { return h.partition }

// Notify reports a change of the shared clipboard to every host. It is safe
// to call from any goroutine.
func (h *Hub) Notify() {
	h.mu.Lock()
	hosts := slices.Clone(h.hosts)
	h.mu.Unlock()

	for _, host := range hosts {
		host.NotifyChange()
	}
}

// join adds host to the notified hosts.
func (h *Hub) join(host *Host) {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.hosts = append(h.hosts, host)
}

// leave removes host from the notified hosts.
func (h *Hub) leave(host *Host) {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.hosts = slices.DeleteFunc(h.hosts, func(other *Host) bool {
		return other == host
	})
}

// changeNotice is the clipboardchange state of one host. All fields are
// guarded by mu.
type changeNotice struct {
	mu sync.Mutex
	// focused reports system focus, which gates delivery.
	focused bool
	// pending reports a change that arrived while the host lacked focus.
	pending bool
	// last is the change count the host has already been told about.
	last uint64
	// inflight reports a delivery between its snapshot and its dispatch.
	inflight bool
	// rerun reports a change that arrived during a delivery.
	rerun bool
}

// NotifyChange reports that the clipboard changed. A focused host schedules
// one clipboardchange event for the latest change; changes that arrive before
// the event is built merge into it. An unfocused host remembers the change
// until [Host.SyncFocus] reports focus. It is safe to call from any
// goroutine.
func (h *Host) NotifyChange() {
	h.notice.mu.Lock()

	if !h.notice.focused {
		h.notice.pending = true
		h.notice.mu.Unlock()

		return
	}

	h.requestDelivery()
}

// SyncFocus records whether the host has system focus. Call it on the host
// loop whenever focus changes. A host that gains focus compares the system
// change count with the last one it reported and fires one clipboardchange
// event when the clipboard changed meanwhile, such as by another program.
func (h *Host) SyncFocus(focused bool) {
	h.notice.mu.Lock()
	h.notice.focused = focused

	if !focused {
		h.notice.mu.Unlock()

		return
	}

	if h.provider.ChangeCount() == h.notice.last && !h.notice.pending {
		h.notice.mu.Unlock()

		return
	}

	h.requestDelivery()
}

// Close detaches the host from its [Hub]. The host stops receiving change
// notifications.
func (h *Host) Close() { h.hub.leave(h) }

// requestDelivery starts a delivery unless one is running, in which case it
// asks the running one to look again. The caller holds h.notice.mu and
// requestDelivery releases it.
func (h *Host) requestDelivery() {
	if h.notice.inflight {
		h.notice.rerun = true
		h.notice.mu.Unlock()

		return
	}

	h.notice.inflight = true
	h.notice.mu.Unlock()

	if !h.background(h.snapshotChange) {
		h.finishDelivery()
	}
}

// snapshotChange runs on a worker: it reads the change count and the
// mandatory types together, then hands them to the host loop.
func (h *Host) snapshotChange(ctx context.Context) {
	count, items, err := h.provider.Snapshot(ctx)
	if err != nil {
		h.finishDelivery()

		return
	}

	types := MandatoryTypes(items)

	h.settle(func() { h.deliverChange(count, types) })
}

// deliverChange runs on the host loop. It fires the event when the host is
// focused and the count moved on, and remembers the change otherwise.
func (h *Host) deliverChange(count uint64, types []string) {
	h.notice.mu.Lock()

	fire := h.notice.focused && (count != h.notice.last || h.notice.pending)
	if h.notice.focused {
		h.notice.last = count
		h.notice.pending = false
	} else {
		h.notice.pending = true
	}

	h.notice.mu.Unlock()

	if fire && h.allowsChangeEvent() {
		h.dispatch(event.NewClipboardChangeEvent(event.ClipboardChangeEventInit{
			Types:    types,
			ChangeID: ChangeIDFor(count, h.hub.Partition()),
		}))
	}

	h.finishDelivery()
}

// finishDelivery ends the running delivery and starts another when a change
// arrived meanwhile.
func (h *Host) finishDelivery() {
	h.notice.mu.Lock()
	h.notice.inflight = false

	rerun := h.notice.rerun
	h.notice.rerun = false

	if !rerun || !h.notice.focused {
		h.notice.mu.Unlock()

		return
	}

	h.requestDelivery()
}

// dispatch hands ev to the configured dispatcher.
func (h *Host) dispatch(ev dom.Event) {
	if h.fire != nil {
		h.fire(ev)

		return
	}

	h.EventTarget.DispatchEvent(ev)
}
