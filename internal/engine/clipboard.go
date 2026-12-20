package engine

import (
	"context"
	"slices"

	"github.com/masterkeysrd/kite/core/clipboard"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/scheduler"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
)

// DispatchClipboard runs on the host loop. It loads a requested paste before
// dispatch and commits a copy or cut only after all listeners have returned.
func DispatchClipboard(
	doc dom.Document,
	board clipboard.Clipboard,
	loop scheduler.Scheduler,
	destination event.EventTarget,
	ev *event.ClipboardEvent,
) {
	target, ok := destination.(dom.Node)
	if !ok || target == doc {
		target = clipboardTarget(doc)
	}
	if hasDisabledAncestor(target) {
		return
	}

	if ev.Type() == event.EventPaste {
		readPaste(board, ev.Item, loop, func(paste *event.ClipboardEvent) {
			stale := target != clipboardTarget(doc) || !target.IsConnected()
			if !stale && !hasDisabledAncestor(target) {
				internaldom.Fire(target, paste)
			}
		})

		return
	}

	internaldom.Fire(target, ev)
	if board == nil || (ev.Type() != event.EventCopy && ev.Type() != event.EventCut) {
		return
	}

	if !ev.DefaultPrevented() {
		text := doc.Selection().String()
		if text == "" {
			return
		}

		ev.Item = clipboard.Item{event.MimeTextPlain: []byte(text)}
	}
	if len(ev.Item) != 0 {
		board.Write(ev.Context(), ev.Item)
	}
}

func clipboardTarget(doc dom.Document) dom.Node {
	if active := doc.ActiveElement(); active != nil {
		return active
	}

	return doc
}

func readPaste(
	board clipboard.Clipboard,
	item clipboard.Item,
	loop scheduler.Scheduler,
	deliver func(*event.ClipboardEvent),
) {
	if board == nil {
		if len(item) != 0 {
			deliver(event.NewPaste(nil, nil, item))
		}

		return
	}

	ctx := scheduler.WithTask(context.Background(), loop)
	listed := func(formats []string) {
		loop.QueueMicrotask(func() {
			if len(item) == 0 && len(formats) == 0 {
				return
			}
			paste := event.NewPaste(board, formats, item)
			if len(item) != 0 || !slices.Contains(formats, event.MimeTextPlain) {
				deliver(paste)

				return
			}

			board.Read(ctx, event.MimeTextPlain).Then(func(data []byte) {
				paste.Item[event.MimeTextPlain] = data
				deliver(paste)
			}, func(error) { deliver(paste) })
		})
	}
	board.ListFormats(ctx).Then(listed, func(error) { listed(nil) })
}

func hasDisabledAncestor(node dom.Node) bool {
	for cur := node; cur != nil; cur = cur.Parent() {
		if dis, ok := internaldom.Outer(cur).(dom.Disableable); ok && dis.IsDisabled() {
			return true
		}
	}

	return false
}
