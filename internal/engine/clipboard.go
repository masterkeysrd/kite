package engine

import (
	"context"
	"slices"
	"sync"

	"github.com/masterkeysrd/kite/core/blob"
	"github.com/masterkeysrd/kite/core/clipboard"
	"github.com/masterkeysrd/kite/core/datatransfer"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/scheduler"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
)

const (
	mimePlain   = "text/plain"
	mimeHTML    = "text/html"
	mimeURIList = "text/uri-list"
	mimePNG     = "image/png"

	// pastedImageName names the file a pasted image becomes, since the system
	// clipboard carries no file name.
	pastedImageName = "image.png"
)

// pasteStringTypes lists the clipboard formats a paste exposes as strings.
var pasteStringTypes = []string{mimePlain, mimeHTML, mimeURIList}

// ClipboardQueue runs provider calls one at a time in submission order, so a
// paste started after a copy reads what the copy wrote. Its zero value is
// ready for use.
type ClipboardQueue struct {
	mu      sync.Mutex
	jobs    []func(context.Context)
	running bool
}

// ClipboardAction is one trusted copy, cut or paste for a host loop. It is
// the user agent side of the W3C clipboard actions: it fires the clipboard
// event, then runs the default action unless a listener prevented it.
type ClipboardAction struct {
	// Document is the host document.
	Document dom.Document
	// Provider is the system clipboard, or nil when the host has none.
	Provider clipboard.Provider
	// Loop is the host loop that owns Document.
	Loop scheduler.Scheduler
	// Queue orders the provider calls of the host's actions. A nil queue
	// gives the action an order of its own.
	Queue *ClipboardQueue
	// Type is [event.EventCopy], [event.EventCut] or [event.EventPaste].
	Type event.EventType
	// RawText is text the host received with the paste, such as a bracketed
	// paste. It replaces the system clipboard when HasRawText is set.
	RawText string
	// HasRawText reports that RawText carries the pasted data.
	HasRawText bool
	// StyleOf resolves the formatting of an element for the text/html form
	// of a default copy. A nil StyleOf writes text/plain only.
	StyleOf func(dom.Node) CopyStyle
	// Selectable reports whether the text of a node may be copied. It should
	// match the check Selection.String applies.
	Selectable func(dom.Node) bool
	// Changed runs on the worker after a copy or cut changed the system
	// clipboard. Hosts use it to deliver clipboardchange. It may be nil.
	Changed func()
}

// RunClipboardAction runs a on the host loop. A paste that must read the
// system clipboard completes later on the same loop.
func RunClipboardAction(a ClipboardAction) {
	switch a.Type {
	case event.EventCopy:
		a.copy()
	case event.EventCut:
		a.cut()
	case event.EventPaste:
		a.paste()
	}
}

// copy runs the copy action: fire the event, then write the selection the
// listeners left behind, or the data they set when they prevented it.
func (a ClipboardAction) copy() {
	target := clipboardTarget(a.Document, event.EventCopy)
	if hasDisabledAncestor(target) {
		return
	}

	data, store := datatransfer.NewStore(datatransfer.ModeReadWrite)
	ev := newTrustedClipboardEvent(event.EventCopy, data)

	internaldom.Fire(target, ev)
	store.SetMode(datatransfer.ModeDisabled)

	if ev.DefaultPrevented() {
		a.writeStore(store)

		return
	}

	a.writeSelection(target)
}

// writeSelection writes what a default copy takes from target. A document
// selection with formatting also carries a text/html representation.
func (a ClipboardAction) writeSelection(target dom.Node) {
	plain := selectedClipboardText(a.Document, target)
	if internaldom.EditableClipboardOf(target) != nil {
		a.writeText(plain)

		return
	}

	markup := SerializeSelectionHTML(a.Document, a.StyleOf, a.Selectable)
	a.writeRich(plain, markup)
}

// cut runs the cut action. Only an unprevented cut on an enabled editable
// control with a selection changes the control.
func (a ClipboardAction) cut() {
	target := clipboardTarget(a.Document, event.EventCut)
	if hasDisabledAncestor(target) {
		return
	}

	data, store := datatransfer.NewStore(datatransfer.ModeReadWrite)
	ev := newTrustedClipboardEvent(event.EventCut, data)

	internaldom.Fire(target, ev)
	store.SetMode(datatransfer.ModeDisabled)

	if ev.DefaultPrevented() {
		a.writeStore(store)

		return
	}

	editable := internaldom.EditableClipboardOf(target)
	if editable == nil || !editable.CanEdit() || !editable.CanCopy() {
		return
	}

	a.writeText(editable.CutSelection())
}

// paste runs the paste action. It reads the system clipboard on a worker and
// fires the event on the host loop, even when nothing is on the clipboard.
func (a ClipboardAction) paste() {
	switch {
	case a.HasRawText:
		a.deliverPaste(a.rawSnapshot())
	case a.Provider == nil:
		a.deliverPaste(pasteSnapshot{})
	default:
		a.submit(func(ctx context.Context) {
			snapshot := readClipboard(ctx, a.Provider)

			a.onLoop(func() { a.deliverPaste(snapshot) })
		})
	}
}

// rawSnapshot wraps the text a host received as the whole clipboard.
func (a ClipboardAction) rawSnapshot() pasteSnapshot {
	snapshot := pasteSnapshot{}
	if a.Provider != nil {
		snapshot.changeCount = a.Provider.ChangeCount()
	}
	if a.RawText != "" {
		snapshot.strings = []pasteString{{mime: mimePlain, text: a.RawText}}
	}

	return snapshot
}

// deliverPaste fires paste with a read-only store, then inserts the plain
// text into an enabled editable target unless a listener prevented it.
func (a ClipboardAction) deliverPaste(snapshot pasteSnapshot) {
	target := clipboardTarget(a.Document, event.EventPaste)
	if hasDisabledAncestor(target) {
		return
	}

	data, store := datatransfer.NewStore(datatransfer.ModeReadOnly)
	snapshot.fill(store)

	if a.Provider != nil {
		store.SetSequenceGuard(snapshot.changeCount, a.Provider.ChangeCount)
	}

	ev := newTrustedClipboardEvent(event.EventPaste, data)

	internaldom.Fire(target, ev)

	plain := plainEntry(store.Snapshot())
	store.SetMode(datatransfer.ModeDisabled)

	if ev.DefaultPrevented() || plain == "" {
		return
	}

	editable := internaldom.EditableClipboardOf(target)
	if editable != nil && editable.CanEdit() {
		editable.PasteText(plain)
	}
}

// writeText replaces the clipboard with plain text. Empty text changes
// nothing.
func (a ClipboardAction) writeText(text string) {
	a.writeRich(text, "")
}

// writeRich replaces the clipboard with one item holding text/plain and, when
// markup is not empty, text/html. Empty text changes nothing.
func (a ClipboardAction) writeRich(text, markup string) {
	if a.Provider == nil || text == "" {
		return
	}

	item := clipboard.WriteItem{
		Representations: []clipboard.WriteRepresentation{
			{MIME: mimePlain, Data: []byte(text)},
		},
	}
	if markup != "" {
		item.Representations = append(item.Representations, clipboard.WriteRepresentation{
			MIME: mimeHTML,
			Data: []byte(markup),
		})
	}

	a.submit(func(ctx context.Context) {
		err := a.Provider.Write(ctx, []clipboard.WriteItem{item})
		if err != nil && markup != "" {
			plainOnly := clipboard.WriteItem{
				Representations: item.Representations[:1],
			}
			err = a.Provider.Write(ctx, []clipboard.WriteItem{plainOnly})
		}

		a.reportChange(err)
	})
}

// writeStore runs the "write content to the clipboard" algorithm for the data
// a listener set on a prevented copy or cut. A store with items replaces the
// clipboard, a store cleared as a whole empties it, and anything else leaves
// it unchanged.
func (a ClipboardAction) writeStore(store *datatransfer.Store) {
	if a.Provider == nil {
		return
	}

	entries := store.Snapshot()
	cleared, typesToClear := store.ClearState()

	if len(entries) == 0 {
		if cleared && len(typesToClear) == 0 {
			a.submit(func(ctx context.Context) { a.reportChange(a.Provider.Clear(ctx)) })
		}

		return
	}

	a.submit(func(ctx context.Context) {
		item := writeItemOf(entries)
		if len(item.Representations) == 0 {
			return
		}

		a.reportChange(a.Provider.Write(ctx, []clipboard.WriteItem{item}))
	})
}

// reportChange tells the host that a provider write succeeded.
func (a ClipboardAction) reportChange(err error) {
	if err == nil && a.Changed != nil {
		a.Changed()
	}
}

// submit queues a provider call behind the host's earlier ones.
func (a ClipboardAction) submit(job func(context.Context)) {
	a.Queue.submit(a.Loop, job)
}

// onLoop runs fn on the host loop, or in place when the host has no loop.
func (a ClipboardAction) onLoop(fn func()) {
	if a.Loop == nil {
		fn()

		return
	}

	a.Loop.QueueMacrotask(fn)
}

// submit queues job on a worker of loop. Jobs run in submission order. Without
// a loop the job runs in place.
func (q *ClipboardQueue) submit(loop scheduler.Scheduler, job func(context.Context)) {
	if loop == nil {
		job(context.Background())

		return
	}
	if q == nil {
		q = new(ClipboardQueue)
	}

	q.mu.Lock()
	q.jobs = append(q.jobs, job)
	start := !q.running
	q.running = true
	q.mu.Unlock()

	if start && !loop.RunBackground(q.drain) {
		q.mu.Lock()
		q.jobs, q.running = nil, false
		q.mu.Unlock()
	}
}

// drain runs queued jobs until none are left.
func (q *ClipboardQueue) drain(ctx context.Context) {
	for {
		q.mu.Lock()
		if len(q.jobs) == 0 {
			q.running = false
			q.mu.Unlock()

			return
		}

		job := q.jobs[0]
		q.jobs = q.jobs[1:]
		q.mu.Unlock()

		job(ctx)
	}
}

// pasteString is one string format of a clipboard read.
type pasteString struct {
	mime string
	text string
}

// pasteSnapshot is what a paste read from the system clipboard.
type pasteSnapshot struct {
	changeCount uint64
	strings     []pasteString
	files       []*blob.File
}

// fill copies the snapshot into store as the user agent's own setup.
func (s pasteSnapshot) fill(store *datatransfer.Store) {
	for _, entry := range s.strings {
		store.PopulateString(entry.mime, entry.text)
	}
	for _, file := range s.files {
		store.PopulateFile(file)
	}
}

// has reports whether the snapshot already holds a string of mime.
func (s pasteSnapshot) has(mime string) bool {
	return slices.ContainsFunc(s.strings, func(entry pasteString) bool {
		return entry.mime == mime
	})
}

// readClipboard reads the paste formats of every provider item. The first
// item that offers a format supplies it, and a payload that fails to read is
// left out.
func readClipboard(ctx context.Context, board clipboard.Provider) pasteSnapshot {
	changeCount, items, err := board.Snapshot(ctx)
	snapshot := pasteSnapshot{changeCount: changeCount}
	if err != nil {
		return snapshot
	}

	for index, item := range items {
		for _, rep := range item.Types {
			if !rep.IsCustom {
				snapshot.read(ctx, board, index, rep.MIME)
			}
		}
	}

	return snapshot
}

// read adds the payload of mime from the item at index, if the format is one
// a paste exposes and no earlier item supplied it.
func (s *pasteSnapshot) read(
	ctx context.Context,
	board clipboard.Provider,
	index int,
	mime string,
) {
	isString := slices.Contains(pasteStringTypes, mime)
	if !isString && mime != mimePNG {
		return
	}
	if isString && s.has(mime) {
		return
	}

	data, err := board.ReadRepresentation(ctx, index, mime, false)
	if err != nil {
		return
	}

	if isString {
		s.strings = append(s.strings, pasteString{mime: mime, text: string(data)})

		return
	}

	file := blob.NewFile(data, pastedImageName, blob.FileOptions{Type: mime})
	s.files = append(s.files, file)
}

// plainEntry returns the text/plain string among entries.
func plainEntry(entries []datatransfer.Entry) string {
	for _, entry := range entries {
		if entry.Kind == datatransfer.KindString && entry.Type == mimePlain {
			return entry.Data
		}
	}

	return ""
}

// writeItemOf builds the one clipboard item a store's entries describe. A
// file whose bytes cannot be read is left out.
func writeItemOf(entries []datatransfer.Entry) clipboard.WriteItem {
	var item clipboard.WriteItem

	for _, entry := range entries {
		data := []byte(entry.Data)
		if entry.Kind == datatransfer.KindFile {
			bytes, err := entry.File.Bytes()
			if err != nil {
				continue
			}

			data = bytes
		}

		item.Representations = append(item.Representations, clipboard.WriteRepresentation{
			MIME: entry.Type,
			Data: data,
		})
	}

	return item
}

// newTrustedClipboardEvent creates the event of a host clipboard action. All
// three actions bubble, can be canceled and cross control boundaries.
func newTrustedClipboardEvent(
	typ event.EventType,
	data *datatransfer.DataTransfer,
) *event.ClipboardEvent {
	return event.NewClipboardEvent(typ, event.ClipboardEventInit{
		Bubbles:       true,
		Cancelable:    true,
		Composed:      true,
		ClipboardData: data,
	})
}

// selectedClipboardText returns the text a default copy writes: the selection
// of an enabled editable target, or the document selection otherwise.
func selectedClipboardText(doc dom.Document, target dom.Node) string {
	if editable := internaldom.EditableClipboardOf(target); editable != nil {
		if !editable.CanCopy() {
			return ""
		}

		return editable.SelectedText()
	}

	return doc.Selection().String()
}

// clipboardTarget picks where a clipboard event fires: the focused editable
// control, else the element holding the document selection, else the active
// element, the body, and finally the document. A copy or cut keeps the
// document selection when the focused control has no selection of its own.
func clipboardTarget(doc dom.Document, action event.EventType) dom.Node {
	active := doc.ActiveElement()
	if active != nil && isEnabledEditable(active) && prefersEditable(doc, active, action) {
		return active
	}
	if owner := selectionOwner(doc); owner != nil {
		return owner
	}
	if active != nil {
		return active
	}
	if body := doc.Body(); body != nil {
		return body
	}

	return doc
}

// prefersEditable reports whether action should fire on the focused editable
// control rather than on the document selection.
func prefersEditable(doc dom.Document, active dom.Node, action event.EventType) bool {
	if action == event.EventPaste {
		return true
	}

	selection := doc.Selection()
	if selection == nil || selection.IsCollapsed() {
		return true
	}

	editable := internaldom.EditableClipboardOf(active)

	return editable != nil && editable.SelectedText() != ""
}

// isEnabledEditable reports whether node is an editable control that accepts
// edits.
func isEnabledEditable(node dom.Node) bool {
	editable := internaldom.EditableClipboardOf(node)

	return editable != nil && editable.CanEdit() && !hasDisabledAncestor(node)
}

// selectionOwner returns the element that contains the start of a non-empty
// document selection, or the body when the start has no element.
func selectionOwner(doc dom.Document) dom.Node {
	selection := doc.Selection()
	if selection == nil || selection.IsCollapsed() || selection.RangeCount() == 0 {
		return nil
	}

	var start dom.Node
	if selected := selection.GetRangeAt(0); selected != nil {
		start = selected.StartContainer()
	}
	if start != nil {
		for node := internaldom.Outer(start); node != nil; node = node.Parent() {
			if element, ok := node.(dom.Element); ok {
				return element
			}
		}
	}

	if body := doc.Body(); body != nil {
		return body
	}

	return nil
}

func hasDisabledAncestor(node dom.Node) bool {
	for cur := node; cur != nil; cur = cur.Parent() {
		if dis, ok := internaldom.Outer(cur).(dom.Disableable); ok && dis.IsDisabled() {
			return true
		}
	}

	return false
}
