package clipboard

import (
	"encoding/binary"
	"testing"
	"time"
)

func TestOwnerHolderReplacesAndReleases(t *testing.T) {
	t.Parallel()

	first := newFakeX11(t)
	second := newFakeX11(t)

	var holder ownerHolder

	if _, ok := holder.active(); ok {
		t.Fatal("empty holder reports an active owner")
	}

	err := holder.acquire(first.endpoint, newSelectionItem(payloads{"text/plain": []byte("one")}))
	if err != nil {
		t.Fatalf("first acquire: %v", err)
	}

	firstOwner := holder.owner

	item, ok := holder.active()
	if !ok || string(item.content()["text/plain"]) != "one" {
		t.Fatalf("active = %+v, %v", item, ok)
	}

	err = holder.acquire(second.endpoint, newSelectionItem(payloads{"text/plain": []byte("two")}))
	if err != nil {
		t.Fatalf("second acquire: %v", err)
	}

	select {
	case <-firstOwner.Done():
	default:
		t.Fatal("replacing the owner left the first one running")
	}

	item, ok = holder.active()
	if !ok || string(item.content()["text/plain"]) != "two" {
		t.Fatalf("active after replace = %+v, %v", item, ok)
	}

	secondOwner := holder.owner

	holder.release()

	select {
	case <-secondOwner.Done():
	default:
		t.Fatal("release left the owner running")
	}

	if _, ok := holder.active(); ok {
		t.Fatal("released holder reports an active owner")
	}

	holder.release()
}

func TestOwnerHolderDropsLostOwner(t *testing.T) {
	t.Parallel()

	server := newFakeX11(t)

	var holder ownerHolder

	err := holder.acquire(server.endpoint, newSelectionItem(payloads{"text/plain": []byte("x")}))
	if err != nil {
		t.Fatal(err)
	}

	event := make([]byte, x11PacketSize)
	event[0] = x11EventSelectionClear
	binary.LittleEndian.PutUint32(event[4:], 0)
	server.send(event)

	deadline := time.After(fakeWait)

	for {
		if _, ok := holder.active(); !ok {
			break
		}

		select {
		case <-deadline:
			t.Fatal("holder still active after SelectionClear")
		case <-time.After(time.Millisecond):
		}
	}

	if holder.owner != nil {
		t.Fatal("lost owner was not dropped")
	}
}

func TestOwnerHolderAcquireFailure(t *testing.T) {
	t.Parallel()

	var holder ownerHolder

	err := holder.acquire(
		x11Endpoint{network: "unix", address: "/nonexistent/x11"},
		newSelectionItem(payloads{"text/plain": []byte("x")}),
	)
	if err == nil {
		t.Fatal("acquire succeeded without a server")
	}

	if _, ok := holder.active(); ok {
		t.Fatal("failed acquire left an active owner")
	}
}
