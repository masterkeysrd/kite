package dom

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"

	"github.com/masterkeysrd/kite/core/dom"
)

// observerRegistration ties one observer to one node with the options it asked for.
type observerRegistration struct {
	observer *mutationObserver
	options  dom.MutationObserverInit
	// transient marks a copy placed on a removed node so mutations inside the
	// detached subtree still reach observers of its former ancestors.
	transient bool
	// source is the registration a transient copy came from.
	source *observerRegistration
}

// mutationObserver implements dom.MutationObserver for one document.
type mutationObserver struct {
	doc      *Document
	callback dom.MutationCallback
	serial   uint64
	records  []dom.MutationRecord
	// nodes lists the nodes holding this observer's own registrations.
	nodes    []*BaseNode
	attached bool
}

// mutationRegistry holds every registration of one document. The document
// allocates it with the first Observe and drops it with the last Disconnect,
// so an unobserved document pays one nil check per mutation.
type mutationRegistry struct {
	doc            *Document
	byNode         map[*BaseNode][]*observerRegistration
	observers      []*mutationObserver
	deliverScratch []*mutationObserver
	deliverFn      func()
	transientNodes []*BaseNode
	batch          *childListBatch
	scheduled      bool
}

// childListBatch folds the removals and insertions of one operation, such as
// ReplaceChildren, into a single childList record.
type childListBatch struct {
	registry *mutationRegistry
	target   *BaseNode
	outer    *childListBatch
	added    []dom.Node
	removed  []dom.Node
	previous dom.Node
	next     dom.Node
}

// interest is an observer that matched a mutation, with whether any of its
// matching registrations asked for the old value.
type interest struct {
	observer *mutationObserver
	wantsOld bool
}

// attributeWatch captures an attribute before a change so the change can be
// reported afterwards. The zero value watches nothing.
type attributeWatch struct {
	element *Element
	name    string
	old     string
	present bool
}

var _ dom.MutationObserver = (*mutationObserver)(nil)

// NewMutationObserver creates an observer of doc whose callback runs in a
// microtask on the document's loop.
func NewMutationObserver(doc dom.Document, cb dom.MutationCallback) dom.MutationObserver {
	d := doc.(*Document)
	d.assertInTask()

	return &mutationObserver{doc: d, callback: cb, serial: creationOrder.Add(1)}
}

// Observe registers or updates observation of target.
func (o *mutationObserver) Observe(target dom.Node, options dom.MutationObserverInit) error {
	o.doc.assertInTask()

	node, err := o.observable(target)
	if err != nil {
		return err
	}

	opts, err := normalizeMutationOptions(options)
	if err != nil {
		return err
	}

	o.doc.registry().register(o, node, opts)

	return nil
}

// Disconnect removes every registration and drops pending records.
func (o *mutationObserver) Disconnect() {
	o.doc.assertInTask()
	o.records = nil
	if reg := o.doc.mutations; reg != nil && o.attached {
		reg.forget(o)
	}
}

// TakeRecords returns and clears the pending records.
func (o *mutationObserver) TakeRecords() []dom.MutationRecord {
	o.doc.assertInTask()
	records := o.records
	o.records = nil

	return records
}

// observable resolves target to a public node owned by the observer's document.
func (o *mutationObserver) observable(target dom.Node) (*BaseNode, error) {
	if target == nil {
		return nil, fmt.Errorf("observe: target is nil: %w", dom.TypeError)
	}

	node := asBase(target)
	if node == nil {
		return nil, fmt.Errorf("observe: target is not a Kite node: %w", dom.TypeError)
	}
	if node.ownerDocument != dom.Document(o.doc) {
		return nil, fmt.Errorf("observe: target belongs to another document: %w", dom.TypeError)
	}
	if node.inUASubtree {
		return nil, fmt.Errorf("observe: target is inside a closed subtree: %w", dom.TypeError)
	}

	return node, nil
}

// normalizeMutationOptions applies the implied flags, rejects an option set
// that observes nothing and copies the attribute filter.
func normalizeMutationOptions(opts dom.MutationObserverInit) (dom.MutationObserverInit, error) {
	opts.AttributeFilter = slices.Clone(opts.AttributeFilter)
	if opts.AttributeOldValue || len(opts.AttributeFilter) > 0 {
		opts.Attributes = true
	}
	if opts.CharacterDataOldValue {
		opts.CharacterData = true
	}
	if !opts.ChildList && !opts.Attributes && !opts.CharacterData {
		return opts, fmt.Errorf("observe: no mutation kind to observe: %w", dom.TypeError)
	}

	return opts, nil
}

// registry returns the document's registry, allocating it on first use.
func (d *Document) registry() *mutationRegistry {
	if d.mutations == nil {
		reg := &mutationRegistry{
			doc:    d,
			byNode: make(map[*BaseNode][]*observerRegistration),
		}
		reg.deliverFn = reg.deliver
		d.mutations = reg
	}

	return d.mutations
}

// observerRegistry returns the registry that records mutations of this node,
// or nil when nothing observes the document or the node is in a closed subtree.
func (b *BaseNode) observerRegistry() *mutationRegistry {
	if b.inUASubtree {
		return nil
	}
	d, ok := b.ownerDocument.(*Document)
	if !ok || d == nil {
		return nil
	}

	return d.mutations
}

// register adds or replaces o's registration on node.
func (r *mutationRegistry) register(
	o *mutationObserver,
	node *BaseNode,
	opts dom.MutationObserverInit,
) {
	for _, existing := range r.byNode[node] {
		if existing.observer == o && !existing.transient {
			r.dropTransients(func(g *observerRegistration) bool { return g.source == existing })
			existing.options = opts

			return
		}
	}

	r.byNode[node] = append(r.byNode[node], &observerRegistration{observer: o, options: opts})
	o.nodes = append(o.nodes, node)
	r.attach(o)
}

// attach lists o in creation order.
func (r *mutationRegistry) attach(o *mutationObserver) {
	if o.attached {
		return
	}

	o.attached = true
	at, _ := slices.BinarySearchFunc(r.observers, o, func(a, b *mutationObserver) int {
		return cmp.Compare(a.serial, b.serial)
	})
	r.observers = slices.Insert(r.observers, at, o)
}

// forget removes every registration of o, including transient ones, and drops
// the registry when no observer is left.
func (r *mutationRegistry) forget(o *mutationObserver) {
	for _, node := range o.nodes {
		r.filter(node, func(g *observerRegistration) bool { return g.observer == o })
	}
	o.nodes = nil
	r.dropTransients(func(g *observerRegistration) bool { return g.observer == o })

	o.attached = false
	r.observers = slices.DeleteFunc(r.observers, func(x *mutationObserver) bool { return x == o })
	if len(r.observers) == 0 && r.doc.mutations == r {
		r.doc.mutations = nil
	}
}

// filter deletes the registrations of node that drop selects.
func (r *mutationRegistry) filter(node *BaseNode, drop func(*observerRegistration) bool) {
	regs := slices.DeleteFunc(r.byNode[node], drop)
	if len(regs) == 0 {
		delete(r.byNode, node)

		return
	}

	r.byNode[node] = regs
}

// dropTransients deletes the transient registrations that drop selects.
func (r *mutationRegistry) dropTransients(drop func(*observerRegistration) bool) {
	nodes := r.transientNodes
	r.transientNodes = nil
	for _, node := range nodes {
		r.filter(node, func(g *observerRegistration) bool { return g.transient && drop(g) })
		if r.holdsTransient(node) && !slices.Contains(r.transientNodes, node) {
			r.transientNodes = append(r.transientNodes, node)
		}
	}
}

// holdsTransient reports whether node still has a transient registration.
func (r *mutationRegistry) holdsTransient(node *BaseNode) bool {
	return slices.ContainsFunc(r.byNode[node], func(g *observerRegistration) bool {
		return g.transient
	})
}

// addTransients copies the subtree registrations of parent's inclusive
// ancestors onto removed, which is about to leave parent.
func (r *mutationRegistry) addTransients(parent, removed *BaseNode) {
	for node := parent; node != nil; node = asBase(node.parent) {
		for _, reg := range r.byNode[node] {
			if reg.options.Subtree {
				r.addTransient(removed, reg)
			}
		}
	}
}

// addTransient places a transient copy of reg on node unless one exists.
func (r *mutationRegistry) addTransient(node *BaseNode, reg *observerRegistration) {
	source := reg
	if reg.source != nil {
		source = reg.source
	}

	for _, existing := range r.byNode[node] {
		if existing.transient && existing.source == source {
			return
		}
	}

	r.byNode[node] = append(r.byNode[node], &observerRegistration{
		observer:  reg.observer,
		options:   reg.options,
		transient: true,
		source:    source,
	})
	r.transientNodes = append(r.transientNodes, node)
}

// queueChildList records a change of target's children.
func (r *mutationRegistry) queueChildList(
	target *BaseNode,
	added []dom.Node,
	removed []dom.Node,
	previous dom.Node,
	next dom.Node,
) {
	r.queue(target, dom.MutationRecord{
		Type:            dom.MutationChildList,
		AddedNodes:      added,
		RemovedNodes:    removed,
		PreviousSibling: previous,
		NextSibling:     next,
	})
}

// queueAttribute records a change of an attribute of target.
func (r *mutationRegistry) queueAttribute(target *BaseNode, name, old string, present bool) {
	r.queue(target, dom.MutationRecord{
		Type:          dom.MutationAttributes,
		AttributeName: name,
		OldValue:      old,
		HasOldValue:   present,
	})
}

// queueCharacterData records a change of target's text data.
func (r *mutationRegistry) queueCharacterData(target *BaseNode, old string) {
	r.queue(target, dom.MutationRecord{
		Type:        dom.MutationCharacterData,
		OldValue:    old,
		HasOldValue: true,
	})
}

// queue gives rec to every observer interested in a mutation of target, once
// per observer, and schedules their delivery.
func (r *mutationRegistry) queue(target *BaseNode, rec dom.MutationRecord) {
	rec.Target = target.self

	var buf [4]interest
	for _, in := range r.interested(buf[:0], target, &rec) {
		r.enqueue(in, rec)
	}
}

// interested collects the observers of target and its ancestors that match rec.
func (r *mutationRegistry) interested(
	list []interest,
	target *BaseNode,
	rec *dom.MutationRecord,
) []interest {
	for node := target; node != nil; node = asBase(node.parent) {
		for _, reg := range r.byNode[node] {
			if reg.matches(rec, node == target) {
				list = noteInterest(list, reg, rec.Type)
			}
		}
	}

	return list
}

// noteInterest adds reg's observer to list or merges into its entry.
func noteInterest(list []interest, reg *observerRegistration, typ dom.MutationType) []interest {
	wantsOld := reg.wantsOldValue(typ)
	for i := range list {
		if list[i].observer == reg.observer {
			list[i].wantsOld = list[i].wantsOld || wantsOld

			return list
		}
	}

	return append(list, interest{observer: reg.observer, wantsOld: wantsOld})
}

// matches reports whether the registration wants rec. direct is true when the
// registration sits on the record's target rather than an ancestor.
func (g *observerRegistration) matches(rec *dom.MutationRecord, direct bool) bool {
	opts := &g.options
	if !direct && !opts.Subtree {
		return false
	}

	switch rec.Type {
	case dom.MutationChildList:
		return opts.ChildList
	case dom.MutationAttributes:
		return opts.Attributes && g.allowsAttribute(rec.AttributeName)
	case dom.MutationCharacterData:
		return opts.CharacterData
	}

	return false
}

// allowsAttribute applies the attribute filter.
func (g *observerRegistration) allowsAttribute(name string) bool {
	filter := g.options.AttributeFilter

	return len(filter) == 0 || slices.Contains(filter, name)
}

// wantsOldValue reports whether the registration asked for old values of typ.
func (g *observerRegistration) wantsOldValue(typ dom.MutationType) bool {
	switch typ {
	case dom.MutationAttributes:
		return g.options.AttributeOldValue
	case dom.MutationCharacterData:
		return g.options.CharacterDataOldValue
	}

	return false
}

// enqueue appends rec to the observer's queue, hiding the old value unless
// the observer asked for it.
func (r *mutationRegistry) enqueue(in interest, rec dom.MutationRecord) {
	if !in.wantsOld {
		rec.OldValue = ""
		rec.HasOldValue = false
	}

	in.observer.records = append(in.observer.records, rec)
	r.schedule()
}

// schedule queues one microtask that delivers every pending record.
func (r *mutationRegistry) schedule() {
	if r.scheduled {
		return
	}

	loop := LoopFor(r.doc)
	if loop == nil || loop.IsClosed() {
		return
	}

	r.scheduled = true
	loop.Scheduler().QueueMicrotask(r.deliverFn)
}

// deliver notifies each observer in creation order.
func (r *mutationRegistry) deliver() {
	r.scheduled = false
	if r.doc.mutations != r {
		return
	}

	r.deliverScratch = append(r.deliverScratch[:0], r.observers...)
	observers := r.deliverScratch

	defer func() {
		clear(r.deliverScratch)
		r.deliverScratch = r.deliverScratch[:0]
	}()

	for _, o := range observers {
		r.notify(o)
	}
}

// notify hands o its pending records in the document's callback scope.
func (r *mutationRegistry) notify(o *mutationObserver) {
	records := o.records
	o.records = nil
	if len(r.transientNodes) > 0 {
		r.dropTransients(func(g *observerRegistration) bool { return g.observer == o })
	}

	if len(records) == 0 || o.callback == nil {
		return
	}

	r.invoke(func() { o.callback(records, o) })
}

// invoke runs fn in the loop's callback scope, or directly without one.
func (r *mutationRegistry) invoke(fn func()) {
	if rt := r.doc.runtime; rt != nil {
		if scope := rt.DispatchState().Scope; scope != nil {
			scope.Invoke(fn)

			return
		}
	}

	fn()
}

// beginBatch makes the registry fold every removal and insertion on b into
// one record until flush, or returns nil when nothing observes b.
func (b *BaseNode) beginBatch(previous, next dom.Node) *childListBatch {
	reg := b.observerRegistry()
	if reg == nil {
		return nil
	}

	batch := &childListBatch{
		registry: reg,
		target:   b,
		outer:    reg.batch,
		previous: previous,
		next:     next,
	}
	reg.batch = batch

	return batch
}

// flush ends the batch and queues its record. It is safe on a nil batch.
func (c *childListBatch) flush() {
	if c == nil {
		return
	}

	c.registry.batch = c.outer
	if len(c.added)+len(c.removed) != 0 {
		c.registry.queueChildList(c.target, c.added, c.removed, c.previous, c.next)
	}
}

// batchFor returns the active batch if it collects changes of target.
func (r *mutationRegistry) batchFor(target *BaseNode) *childListBatch {
	if r.batch != nil && r.batch.target == target {
		return r.batch
	}

	return nil
}

// detach unlinks child from b and reports the removal to observers.
func (b *BaseNode) detach(child *BaseNode) {
	if reg := b.observerRegistry(); reg != nil {
		reg.noteRemoval(b, child)
	}

	b.unlink(child)
}

// noteRemoval places transient registrations on child and records its removal.
func (r *mutationRegistry) noteRemoval(parent, child *BaseNode) {
	r.addTransients(parent, child)
	if batch := r.batchFor(parent); batch != nil {
		batch.removed = append(batch.removed, child.self)

		return
	}

	r.queueChildList(parent, nil, []dom.Node{child.self}, child.prev, child.next)
}

// noteInsertion records nodes added to parent before next.
func (r *mutationRegistry) noteInsertion(
	parent *BaseNode,
	added []dom.Node,
	previous dom.Node,
	next dom.Node,
) {
	if batch := r.batchFor(parent); batch != nil {
		batch.added = append(batch.added, added...)

		return
	}
	if len(added) != 0 {
		r.queueChildList(parent, added, nil, previous, next)
	}
}

// insertionPrevious returns the sibling that will precede nodes inserted
// before ref.
func (b *BaseNode) insertionPrevious(ref dom.Node) dom.Node {
	if ref == nil {
		return b.lastChild
	}

	return asBase(ref).prev
}

// watchAttribute snapshots name when an observer could see its change.
func (e *Element) watchAttribute(name string) attributeWatch {
	if e.observerRegistry() == nil {
		return attributeWatch{}
	}

	old, present := e.Attribute(name)

	return attributeWatch{element: e, name: name, old: old, present: present}
}

// commit reports the attribute if it differs from the snapshot.
func (w attributeWatch) commit() {
	if w.element == nil {
		return
	}

	reg := w.element.observerRegistry()
	if reg == nil {
		return
	}

	current, present := w.element.Attribute(w.name)
	if current == w.old && present == w.present {
		return
	}

	reg.queueAttribute(w.element.asBase(), w.name, w.old, w.present)
}

// recordTabIndex reports a tabindex change. The index is not stored with the
// other attributes, so the record carries its decimal form.
func (e *Element) recordTabIndex(hadIndex bool, old int) {
	reg := e.observerRegistry()
	if reg == nil || (hadIndex && old == e.tabIndex) {
		return
	}

	var previous string
	if hadIndex {
		previous = strconv.Itoa(old)
	}

	reg.queueAttribute(e.asBase(), "tabindex", previous, hadIndex)
}

// recordData reports a change of the text data from old.
func (t *TextNode) recordData(old string) {
	if reg := t.observerRegistry(); reg != nil {
		reg.queueCharacterData(&t.BaseNode, old)
	}
}
