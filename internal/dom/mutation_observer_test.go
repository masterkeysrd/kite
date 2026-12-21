package dom

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/scheduler"
)

// microLoop is a Loop whose microtasks run only when a test flushes them.
type microLoop struct {
	queued []func()
	closed bool
}

var (
	_ Loop                = (*microLoop)(nil)
	_ scheduler.Scheduler = (*microLoop)(nil)
)

func (l *microLoop) Scheduler() scheduler.Scheduler { return l }
func (l *microLoop) IsClosed() bool                 { return l.closed }
func (l *microLoop) OnStop(func())                  {}

func (l *microLoop) RunBackground(func(context.Context)) bool { return false }
func (l *microLoop) Spawn(func(context.Context)) bool         { return false }
func (l *microLoop) IsStopped() bool                          { return l.closed }
func (l *microLoop) QueueMicrotask(fn func())                 { l.queued = append(l.queued, fn) }
func (l *microLoop) QueueMacrotask(fn func())                 { l.queued = append(l.queued, fn) }

// flush runs microtasks, including ones queued while flushing, like a checkpoint.
func (l *microLoop) flush() {
	for len(l.queued) != 0 {
		fn := l.queued[0]
		l.queued = l.queued[1:]
		fn()
	}
}

// countingScope records how callbacks are invoked.
type countingScope struct {
	invocations int
	depth       int
}

var _ CallbackScope = (*countingScope)(nil)

func (*countingScope) AssertInTask() {}

func (*countingScope) InvokeListener(fn dom.Listener, e dom.Event) { fn(e) }

func (s *countingScope) Invoke(fn func()) {
	s.invocations++
	s.depth++
	defer func() { s.depth-- }()

	fn()
}

// observedHost is a test host with a manual microtask loop and callback scope.
type observedHost struct {
	testHost
	loop  *microLoop
	scope *countingScope
	idle  bool
}

func (h *observedHost) Loop() Loop     { return h.loop }
func (h *observedHost) Host() dom.Host { return h }
func (h *observedHost) AssertInTask() {
	if h.idle {
		panic("idle")
	}
}

func (h *observedHost) DispatchState() DispatchState {
	return DispatchState{DispatchScratch: &h.scratch, Scope: h.scope}
}

// observation is a hosted document ready for observers.
type observation struct {
	doc  *Document
	host *observedHost
}

func newObservation() *observation {
	doc := NewDocument()
	host := &observedHost{loop: new(microLoop), scope: new(countingScope)}
	host.doc = doc
	BindHost(doc, host)

	return &observation{doc: doc, host: host}
}

// collector is an observer that keeps every delivered batch.
type collector struct {
	observer dom.MutationObserver
	batches  [][]dom.MutationRecord
	scoped   []bool
	sources  []dom.MutationObserver
}

func (o *observation) collect() *collector {
	c := new(collector)
	c.observer = o.host.NewMutationObserver(
		func(records []dom.MutationRecord, source dom.MutationObserver) {
			c.batches = append(c.batches, records)
			c.scoped = append(c.scoped, o.host.scope.depth > 0)
			c.sources = append(c.sources, source)
		},
	)

	return c
}

func (c *collector) lines() []string {
	var lines []string
	for _, batch := range c.batches {
		for _, rec := range batch {
			lines = append(lines, describe(rec))
		}
	}

	return lines
}

func label(n dom.Node) string {
	switch {
	case n == nil:
		return "-"
	case n.Kind() == dom.KindText:
		return "'" + n.(dom.TextNode).Data() + "'"
	case n.Kind() == dom.KindElement:
		return n.(dom.Element).TagName()
	}

	return n.NodeName()
}

func labels(nodes []dom.Node) string {
	names := make([]string, len(nodes))
	for i, n := range nodes {
		names[i] = label(n)
	}

	return strings.Join(names, ",")
}

func describe(rec dom.MutationRecord) string {
	target := label(rec.Target)
	switch rec.Type {
	case dom.MutationChildList:
		return fmt.Sprintf(
			"childList %s +[%s] -[%s] prev=%s next=%s",
			target,
			labels(rec.AddedNodes),
			labels(rec.RemovedNodes),
			label(rec.PreviousSibling),
			label(rec.NextSibling),
		)
	case dom.MutationAttributes:
		return fmt.Sprintf(
			"attributes %s %s old=%q has=%v",
			target,
			rec.AttributeName,
			rec.OldValue,
			rec.HasOldValue,
		)
	}

	return fmt.Sprintf("%s %s old=%q has=%v", rec.Type, target, rec.OldValue, rec.HasOldValue)
}

func assertLines(t *testing.T, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("records:\n got %q\nwant %q", got, want)
	}
}

func mustObserve(t *testing.T, c *collector, target dom.Node, opts dom.MutationObserverInit) {
	t.Helper()
	if err := c.observer.Observe(target, opts); err != nil {
		t.Fatalf("Observe: %v", err)
	}
}

// mutationCase observes the body, runs the action built on a fresh document
// and compares the delivered records.
type mutationCase struct {
	name    string
	options dom.MutationObserverInit
	build   func(doc *Document, body dom.Element) func()
	want    []string
}

func runMutationCases(t *testing.T, cases []mutationCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newObservation()
			body := f.doc.Body()
			act := tc.build(f.doc, body)
			c := f.collect()
			mustObserve(t, c, body, tc.options)

			act()
			f.host.loop.flush()

			assertLines(t, c.lines(), tc.want)
		})
	}
}

func TestMutationObserveValidation(t *testing.T) {
	f := newObservation()
	host := f.doc.CreateElement("input").(*Element)
	inner := f.doc.CreateElement("inner")
	AttachUARoot(host, inner)
	other := NewDocument()

	tests := []struct {
		name    string
		target  dom.Node
		options dom.MutationObserverInit
		wantErr bool
	}{
		{name: "nil target", options: dom.MutationObserverInit{ChildList: true}, wantErr: true},
		{
			name:    "foreign document",
			target:  other.Body(),
			options: dom.MutationObserverInit{ChildList: true},
			wantErr: true,
		},
		{
			name:    "unrecognized node",
			target:  &struct{ dom.Element }{Element: f.doc.CreateElement("x")},
			options: dom.MutationObserverInit{ChildList: true},
			wantErr: true,
		},
		{
			name:    "closed subtree",
			target:  inner,
			options: dom.MutationObserverInit{ChildList: true},
			wantErr: true,
		},
		{name: "no options", target: f.doc.Body(), wantErr: true},
		{
			name:    "subtree alone",
			target:  f.doc.Body(),
			options: dom.MutationObserverInit{Subtree: true},
			wantErr: true,
		},
		{
			name:    "child list",
			target:  f.doc.Body(),
			options: dom.MutationObserverInit{ChildList: true},
		},
		{
			name:    "attributes",
			target:  f.doc.Body(),
			options: dom.MutationObserverInit{Attributes: true},
		},
		{
			name:    "character data",
			target:  f.doc.Body(),
			options: dom.MutationObserverInit{CharacterData: true},
		},
		{
			name:    "attribute old value implies attributes",
			target:  f.doc.Body(),
			options: dom.MutationObserverInit{AttributeOldValue: true},
		},
		{
			name:    "attribute filter implies attributes",
			target:  f.doc.Body(),
			options: dom.MutationObserverInit{AttributeFilter: []string{"a"}},
		},
		{
			name:    "character data old value implies character data",
			target:  f.doc.Body(),
			options: dom.MutationObserverInit{CharacterDataOldValue: true},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := f.collect().observer.Observe(tc.target, tc.options)
			if tc.wantErr != errors.Is(err, dom.TypeError) {
				t.Errorf("Observe error = %v, want TypeError: %v", err, tc.wantErr)
			}
			if !tc.wantErr && err != nil {
				t.Errorf("Observe error = %v", err)
			}
		})
	}
}

func TestMutationImpliedOptions(t *testing.T) {
	runMutationCases(t, []mutationCase{
		{
			name:    "attribute old value implies attributes",
			options: dom.MutationObserverInit{AttributeOldValue: true},
			build: func(_ *Document, body dom.Element) func() {
				body.SetAttribute("k", "1")

				return func() { body.SetAttribute("k", "2") }
			},
			want: []string{`attributes body k old="1" has=true`},
		},
		{
			name:    "attribute filter implies attributes",
			options: dom.MutationObserverInit{AttributeFilter: []string{"keep"}},
			build: func(_ *Document, body dom.Element) func() {
				return func() {
					body.SetAttribute("skip", "1")
					body.SetAttribute("keep", "1")
				}
			},
			want: []string{`attributes body keep old="" has=false`},
		},
		{
			name:    "character data old value implies character data",
			options: dom.MutationObserverInit{CharacterDataOldValue: true, Subtree: true},
			build: func(d *Document, body dom.Element) func() {
				text := d.CreateTextNode("a")
				body.AppendChild(text)

				return func() { text.SetData("b") }
			},
			want: []string{`characterData 'b' old="a" has=true`},
		},
	})
}

func TestMutationFilterIsCopied(t *testing.T) {
	f := newObservation()
	body := f.doc.Body()
	filter := []string{"keep"}
	c := f.collect()
	mustObserve(t, c, body, dom.MutationObserverInit{AttributeFilter: filter})

	filter[0] = "other"
	body.SetAttribute("other", "1")
	body.SetAttribute("keep", "1")
	f.host.loop.flush()

	assertLines(t, c.lines(), []string{`attributes body keep old="" has=false`})
}

func TestMutationReobserveReplacesOptions(t *testing.T) {
	f := newObservation()
	body := f.doc.Body()
	c := f.collect()
	mustObserve(t, c, body, dom.MutationObserverInit{ChildList: true})
	mustObserve(t, c, body, dom.MutationObserverInit{Attributes: true})

	body.AppendChild(f.doc.CreateElement("a"))
	body.SetAttribute("k", "v")
	f.host.loop.flush()

	assertLines(t, c.lines(), []string{`attributes body k old="" has=false`})
}

func TestMutationChildList(t *testing.T) {
	list := dom.MutationObserverInit{ChildList: true}
	deep := dom.MutationObserverInit{ChildList: true, Subtree: true}

	runMutationCases(t, []mutationCase{
		{
			name:    "AppendChild",
			options: list,
			build: func(d *Document, body dom.Element) func() {
				a := d.CreateElement("a")

				return func() { body.AppendChild(a) }
			},
			want: []string{"childList body +[a] -[] prev=- next=-"},
		},
		{
			name:    "AppendChild after a sibling",
			options: list,
			build: func(d *Document, body dom.Element) func() {
				x, a := d.CreateElement("x"), d.CreateElement("a")
				body.AppendChild(x)

				return func() { body.AppendChild(a) }
			},
			want: []string{"childList body +[a] -[] prev=x next=-"},
		},
		{
			name:    "InsertBefore",
			options: list,
			build: func(d *Document, body dom.Element) func() {
				x, y, a := d.CreateElement("x"), d.CreateElement("y"), d.CreateElement("a")
				body.Append(x, y)

				return func() { body.InsertBefore(a, y) }
			},
			want: []string{"childList body +[a] -[] prev=x next=y"},
		},
		{
			name:    "RemoveChild",
			options: list,
			build: func(d *Document, body dom.Element) func() {
				x, y, z := d.CreateElement("x"), d.CreateElement("y"), d.CreateElement("z")
				body.Append(x, y, z)

				return func() { body.RemoveChild(y) }
			},
			want: []string{"childList body +[] -[y] prev=x next=z"},
		},
		{
			name:    "ReplaceChild",
			options: list,
			build: func(d *Document, body dom.Element) func() {
				x, old, z := d.CreateElement("x"), d.CreateElement("old"), d.CreateElement("z")
				n := d.CreateElement("n")
				body.Append(x, old, z)

				return func() { body.ReplaceChild(n, old) }
			},
			want: []string{"childList body +[n] -[old] prev=x next=z"},
		},
		{
			name:    "ReplaceChild with a fragment",
			options: list,
			build: func(d *Document, body dom.Element) func() {
				x, old, z := d.CreateElement("x"), d.CreateElement("old"), d.CreateElement("z")
				frag := d.CreateDocumentFragment()
				frag.Append(d.CreateElement("f1"), d.CreateElement("f2"))
				body.Append(x, old, z)

				return func() { body.ReplaceChild(frag, old) }
			},
			want: []string{"childList body +[f1,f2] -[old] prev=x next=z"},
		},
		{
			name:    "AppendChild of a fragment",
			options: list,
			build: func(d *Document, body dom.Element) func() {
				frag := d.CreateDocumentFragment()
				frag.Append(d.CreateElement("f1"), d.CreateElement("f2"))

				return func() { body.AppendChild(frag) }
			},
			want: []string{"childList body +[f1,f2] -[] prev=- next=-"},
		},
		{
			name:    "Append several",
			options: list,
			build: func(d *Document, body dom.Element) func() {
				x := d.CreateElement("x")
				body.AppendChild(x)

				return func() { body.Append(d.CreateElement("a"), d.CreateElement("b")) }
			},
			want: []string{"childList body +[a,b] -[] prev=x next=-"},
		},
		{
			name:    "Prepend several",
			options: list,
			build: func(d *Document, body dom.Element) func() {
				x := d.CreateElement("x")
				body.AppendChild(x)

				return func() { body.Prepend(d.CreateElement("a"), d.CreateElement("b")) }
			},
			want: []string{"childList body +[a,b] -[] prev=- next=x"},
		},
		{
			name:    "Prepend of the first child changes nothing",
			options: list,
			build: func(d *Document, body dom.Element) func() {
				x := d.CreateElement("x")
				body.AppendChild(x)

				return func() { body.Prepend(x) }
			},
		},
		{
			name:    "ReplaceChildren",
			options: list,
			build: func(d *Document, body dom.Element) func() {
				body.Append(d.CreateElement("x"), d.CreateElement("y"))

				return func() { body.ReplaceChildren(d.CreateElement("a"), d.CreateElement("b")) }
			},
			want: []string{"childList body +[a,b] -[x,y] prev=- next=-"},
		},
		{
			name:    "ReplaceChildren with nothing",
			options: list,
			build: func(d *Document, body dom.Element) func() {
				body.Append(d.CreateElement("x"), d.CreateElement("y"))

				return func() { body.ReplaceChildren() }
			},
			want: []string{"childList body +[] -[x,y] prev=- next=-"},
		},
		{
			name:    "ReplaceChildren of an empty parent with nothing",
			options: list,
			build: func(*Document, dom.Element) func() {
				return func() {}
			},
		},
		{
			name:    "Before several",
			options: list,
			build: func(d *Document, body dom.Element) func() {
				x, y := d.CreateElement("x"), d.CreateElement("y")
				body.Append(x, y)

				return func() { y.Before(d.CreateElement("a"), d.CreateElement("b")) }
			},
			want: []string{"childList body +[a,b] -[] prev=x next=y"},
		},
		{
			name:    "After several",
			options: list,
			build: func(d *Document, body dom.Element) func() {
				x, y := d.CreateElement("x"), d.CreateElement("y")
				body.Append(x, y)

				return func() { x.After(d.CreateElement("a"), d.CreateElement("b")) }
			},
			want: []string{"childList body +[a,b] -[] prev=x next=y"},
		},
		{
			name:    "Remove",
			options: list,
			build: func(d *Document, body dom.Element) func() {
				x, y := d.CreateElement("x"), d.CreateElement("y")
				body.Append(x, y)

				return func() { x.Remove() }
			},
			want: []string{"childList body +[] -[x] prev=- next=y"},
		},
		{
			name:    "ReplaceWith several",
			options: list,
			build: func(d *Document, body dom.Element) func() {
				x, old, z := d.CreateElement("x"), d.CreateElement("old"), d.CreateElement("z")
				body.Append(x, old, z)

				return func() { old.ReplaceWith(d.CreateElement("a"), d.CreateElement("b")) }
			},
			want: []string{"childList body +[a,b] -[old] prev=x next=z"},
		},
		{
			name:    "ReplaceWith nothing",
			options: list,
			build: func(d *Document, body dom.Element) func() {
				x, old, z := d.CreateElement("x"), d.CreateElement("old"), d.CreateElement("z")
				body.Append(x, old, z)

				return func() { old.ReplaceWith() }
			},
			want: []string{"childList body +[] -[old] prev=x next=z"},
		},
		{
			name:    "moving a child within its parent removes then inserts",
			options: list,
			build: func(d *Document, body dom.Element) func() {
				x, y, z := d.CreateElement("x"), d.CreateElement("y"), d.CreateElement("z")
				body.Append(x, y, z)

				return func() { body.AppendChild(x) }
			},
			want: []string{
				"childList body +[] -[x] prev=- next=y",
				"childList body +[x] -[] prev=z next=-",
			},
		},
		{
			name:    "moving a child between parents reports both",
			options: deep,
			build: func(d *Document, body dom.Element) func() {
				p, m := d.CreateElement("p"), d.CreateElement("m")
				body.AppendChild(p)
				p.AppendChild(m)

				return func() { body.AppendChild(m) }
			},
			want: []string{
				"childList p +[] -[m] prev=- next=-",
				"childList body +[m] -[] prev=p next=-",
			},
		},
		{
			name:    "descendants are ignored without subtree",
			options: list,
			build: func(d *Document, body dom.Element) func() {
				p := d.CreateElement("p")
				body.AppendChild(p)

				return func() { p.AppendChild(d.CreateElement("a")) }
			},
		},
		{
			name:    "descendants are reported with subtree",
			options: deep,
			build: func(d *Document, body dom.Element) func() {
				p := d.CreateElement("p")
				body.AppendChild(p)

				return func() { p.AppendChild(d.CreateElement("a")) }
			},
			want: []string{"childList p +[a] -[] prev=- next=-"},
		},
		{
			name:    "other mutation kinds are not reported",
			options: dom.MutationObserverInit{Attributes: true},
			build: func(d *Document, body dom.Element) func() {
				return func() { body.AppendChild(d.CreateElement("a")) }
			},
		},
	})
}

func TestMutationNormalize(t *testing.T) {
	opts := dom.MutationObserverInit{
		ChildList:             true,
		CharacterDataOldValue: true,
		Subtree:               true,
	}

	runMutationCases(t, []mutationCase{
		{
			name:    "merging text nodes",
			options: opts,
			build: func(d *Document, body dom.Element) func() {
				body.Append(d.CreateTextNode("a"), d.CreateTextNode("b"), d.CreateTextNode(""))

				return body.Normalize
			},
			want: []string{
				"childList body +[] -['b'] prev='ab' next=''",
				"childList body +[] -[''] prev='ab' next=-",
				`characterData 'ab' old="a" has=true`,
			},
		},
		{
			name:    "removing an empty text node",
			options: opts,
			build: func(d *Document, body dom.Element) func() {
				body.Append(d.CreateTextNode(""), d.CreateElement("a"))

				return body.Normalize
			},
			want: []string{"childList body +[] -[''] prev=- next=a"},
		},
	})
}

func TestMutationAttributes(t *testing.T) {
	withOld := dom.MutationObserverInit{AttributeOldValue: true}

	runMutationCases(t, []mutationCase{
		{
			name:    "SetAttribute adds",
			options: withOld,
			build: func(_ *Document, body dom.Element) func() {
				return func() { body.SetAttribute("k", "1") }
			},
			want: []string{`attributes body k old="" has=false`},
		},
		{
			name:    "SetAttribute changes",
			options: withOld,
			build: func(_ *Document, body dom.Element) func() {
				body.SetAttribute("k", "1")

				return func() { body.SetAttribute("k", "2") }
			},
			want: []string{`attributes body k old="1" has=true`},
		},
		{
			name:    "SetAttribute from an empty value keeps the old value",
			options: withOld,
			build: func(_ *Document, body dom.Element) func() {
				body.SetAttribute("k", "")

				return func() { body.SetAttribute("k", "x") }
			},
			want: []string{`attributes body k old="" has=true`},
		},
		{
			name:    "SetAttribute with the same value",
			options: withOld,
			build: func(_ *Document, body dom.Element) func() {
				body.SetAttribute("k", "1")

				return func() { body.SetAttribute("k", "1") }
			},
		},
		{
			name:    "RemoveAttribute",
			options: withOld,
			build: func(_ *Document, body dom.Element) func() {
				body.SetAttribute("k", "v")

				return func() { body.RemoveAttribute("k") }
			},
			want: []string{`attributes body k old="v" has=true`},
		},
		{
			name:    "RemoveAttribute of an absent attribute",
			options: withOld,
			build: func(_ *Document, body dom.Element) func() {
				return func() { body.RemoveAttribute("k") }
			},
		},
		{
			name:    "ToggleAttribute on and off",
			options: withOld,
			build: func(_ *Document, body dom.Element) func() {
				return func() {
					body.ToggleAttribute("hidden")
					body.ToggleAttribute("hidden")
				}
			},
			want: []string{
				`attributes body hidden old="" has=false`,
				`attributes body hidden old="" has=true`,
			},
		},
		{
			name:    "ToggleAttribute forced to its current state",
			options: withOld,
			build: func(_ *Document, body dom.Element) func() {
				return func() { body.ToggleAttribute("hidden", false) }
			},
		},
		{
			name:    "SetID",
			options: withOld,
			build: func(_ *Document, body dom.Element) func() {
				return func() {
					body.SetID("main")
					body.SetID("next")
					body.SetID("")
					body.SetID("")
				}
			},
			want: []string{
				`attributes body id old="" has=false`,
				`attributes body id old="main" has=true`,
				`attributes body id old="next" has=true`,
			},
		},
		{
			name:    "SetAttribute of id and class",
			options: withOld,
			build: func(_ *Document, body dom.Element) func() {
				return func() {
					body.SetAttribute("id", "a")
					body.SetAttribute("class", "b")
				}
			},
			want: []string{
				`attributes body id old="" has=false`,
				`attributes body class old="" has=false`,
			},
		},
		{
			name:    "SetClass",
			options: withOld,
			build: func(_ *Document, body dom.Element) func() {
				return func() {
					body.SetClass("a")
					body.SetClass("b")
					body.SetClass("")
				}
			},
			want: []string{
				`attributes body class old="" has=false`,
				`attributes body class old="a" has=true`,
				`attributes body class old="b" has=true`,
			},
		},
		{
			name:    "SetDraggable",
			options: withOld,
			build: func(_ *Document, body dom.Element) func() {
				return func() {
					body.SetDraggable(true)
					body.SetDraggable(false)
				}
			},
			want: []string{
				`attributes body draggable old="" has=false`,
				`attributes body draggable old="true" has=true`,
			},
		},
		{
			name:    "SetTabIndex",
			options: withOld,
			build: func(_ *Document, body dom.Element) func() {
				return func() {
					body.SetTabIndex(2)
					body.SetTabIndex(2)
					body.SetTabIndex(3)
				}
			},
			want: []string{
				`attributes body tabindex old="" has=false`,
				`attributes body tabindex old="2" has=true`,
			},
		},
		{
			name:    "no old value unless requested",
			options: dom.MutationObserverInit{Attributes: true},
			build: func(_ *Document, body dom.Element) func() {
				body.SetAttribute("k", "1")

				return func() { body.SetAttribute("k", "2") }
			},
			want: []string{`attributes body k old="" has=false`},
		},
		{
			name:    "attribute filter",
			options: dom.MutationObserverInit{AttributeFilter: []string{"a", "c"}},
			build: func(_ *Document, body dom.Element) func() {
				return func() {
					body.SetAttribute("b", "1")
					body.SetAttribute("a", "1")
					body.SetAttribute("c", "1")
				}
			},
			want: []string{
				`attributes body a old="" has=false`,
				`attributes body c old="" has=false`,
			},
		},
		{
			name:    "descendants need subtree",
			options: withOld,
			build: func(d *Document, body dom.Element) func() {
				child := d.CreateElement("child")
				body.AppendChild(child)

				return func() { child.SetAttribute("k", "1") }
			},
		},
		{
			name:    "descendants with subtree",
			options: dom.MutationObserverInit{AttributeOldValue: true, Subtree: true},
			build: func(d *Document, body dom.Element) func() {
				child := d.CreateElement("child")
				body.AppendChild(child)

				return func() { child.SetAttribute("k", "1") }
			},
			want: []string{`attributes child k old="" has=false`},
		},
	})
}

func TestMutationCharacterData(t *testing.T) {
	withOld := dom.MutationObserverInit{CharacterDataOldValue: true, Subtree: true}

	runMutationCases(t, []mutationCase{
		{
			name:    "SetData records the old value",
			options: withOld,
			build: func(d *Document, body dom.Element) func() {
				text := d.CreateTextNode("hello")
				body.AppendChild(text)

				return func() { text.SetData("bye") }
			},
			want: []string{`characterData 'bye' old="hello" has=true`},
		},
		{
			name:    "SetData without old value",
			options: dom.MutationObserverInit{CharacterData: true, Subtree: true},
			build: func(d *Document, body dom.Element) func() {
				text := d.CreateTextNode("hello")
				body.AppendChild(text)

				return func() { text.SetData("bye") }
			},
			want: []string{`characterData 'bye' old="" has=false`},
		},
		{
			name:    "SetData with the same data",
			options: withOld,
			build: func(d *Document, body dom.Element) func() {
				text := d.CreateTextNode("hello")
				body.AppendChild(text)

				return func() { text.SetData("hello") }
			},
		},
		{
			name:    "SetData of a descendant needs subtree",
			options: dom.MutationObserverInit{CharacterData: true},
			build: func(d *Document, body dom.Element) func() {
				text := d.CreateTextNode("hello")
				body.AppendChild(text)

				return func() { text.SetData("bye") }
			},
		},
		{
			name: "SplitText inserts then truncates",
			options: dom.MutationObserverInit{
				ChildList:             true,
				CharacterDataOldValue: true,
				Subtree:               true,
			},
			build: func(d *Document, body dom.Element) func() {
				text := d.CreateTextNode("hello")
				body.AppendChild(text)

				return func() { text.SplitText(2) }
			},
			want: []string{
				"childList body +['llo'] -[] prev='he' next=-",
				`characterData 'he' old="hello" has=true`,
			},
		},
		{
			name: "SplitText at the end keeps the data",
			options: dom.MutationObserverInit{
				ChildList:             true,
				CharacterDataOldValue: true,
				Subtree:               true,
			},
			build: func(d *Document, body dom.Element) func() {
				text := d.CreateTextNode("hello")
				body.AppendChild(text)

				return func() { text.SplitText(5) }
			},
			want: []string{"childList body +[''] -[] prev='hello' next=-"},
		},
	})
}

func TestMutationSplitDetachedText(t *testing.T) {
	f := newObservation()
	text := f.doc.CreateTextNode("hello")
	c := f.collect()
	mustObserve(t, c, text, dom.MutationObserverInit{CharacterDataOldValue: true})

	if _, err := text.SplitText(2); err != nil {
		t.Fatal(err)
	}
	f.host.loop.flush()

	assertLines(t, c.lines(), []string{`characterData 'he' old="hello" has=true`})
}

func TestMutationDeduplicatesPerObserver(t *testing.T) {
	f := newObservation()
	body := f.doc.Body()
	child := f.doc.CreateElement("child")
	body.AppendChild(child)
	c := f.collect()
	mustObserve(t, c, body, dom.MutationObserverInit{Attributes: true, Subtree: true})
	mustObserve(t, c, child, dom.MutationObserverInit{AttributeOldValue: true})

	child.SetAttribute("k", "v")
	child.SetAttribute("k", "w")
	f.host.loop.flush()

	assertLines(t, c.lines(), []string{
		`attributes child k old="" has=false`,
		`attributes child k old="v" has=true`,
	})
	if len(c.batches) != 1 {
		t.Errorf("callbacks = %d, want 1", len(c.batches))
	}
}

func TestMutationTransientObservers(t *testing.T) {
	deep := dom.MutationObserverInit{ChildList: true, Attributes: true, Subtree: true}

	t.Run("removed subtrees stay observed until the checkpoint", func(t *testing.T) {
		f := newObservation()
		body := f.doc.Body()
		child, grand := f.doc.CreateElement("child"), f.doc.CreateElement("grand")
		child.AppendChild(grand)
		body.AppendChild(child)
		c := f.collect()
		mustObserve(t, c, body, deep)

		body.RemoveChild(child)
		grand.SetAttribute("x", "1")
		child.SetAttribute("y", "1")
		f.host.loop.flush()

		want := []string{
			"childList body +[] -[child] prev=- next=-",
			`attributes grand x old="" has=false`,
			`attributes child y old="" has=false`,
		}
		assertLines(t, c.lines(), want)

		child.SetAttribute("z", "1")
		f.host.loop.flush()
		assertLines(t, c.lines(), want)
	})

	t.Run("without subtree nothing follows the removed node", func(t *testing.T) {
		f := newObservation()
		body := f.doc.Body()
		child := f.doc.CreateElement("child")
		body.AppendChild(child)
		c := f.collect()
		mustObserve(t, c, body, dom.MutationObserverInit{ChildList: true, Attributes: true})

		body.RemoveChild(child)
		child.SetAttribute("y", "1")
		f.host.loop.flush()

		assertLines(t, c.lines(), []string{"childList body +[] -[child] prev=- next=-"})
	})

	t.Run("observing again drops the transient copies", func(t *testing.T) {
		f := newObservation()
		body := f.doc.Body()
		child := f.doc.CreateElement("child")
		body.AppendChild(child)
		c := f.collect()
		mustObserve(t, c, body, deep)

		body.RemoveChild(child)
		mustObserve(t, c, body, dom.MutationObserverInit{ChildList: true})
		child.SetAttribute("y", "1")
		f.host.loop.flush()

		assertLines(t, c.lines(), []string{"childList body +[] -[child] prev=- next=-"})
	})

	t.Run("replaced children are followed too", func(t *testing.T) {
		f := newObservation()
		body := f.doc.Body()
		child := f.doc.CreateElement("child")
		body.AppendChild(child)
		c := f.collect()
		mustObserve(t, c, body, deep)

		body.ReplaceChildren()
		child.SetAttribute("y", "1")
		f.host.loop.flush()

		assertLines(t, c.lines(), []string{
			"childList body +[] -[child] prev=- next=-",
			`attributes child y old="" has=false`,
		})
	})
}

func TestMutationMicrotaskBatching(t *testing.T) {
	f := newObservation()
	body := f.doc.Body()
	c := f.collect()
	mustObserve(t, c, body, dom.MutationObserverInit{ChildList: true, Attributes: true})

	body.AppendChild(f.doc.CreateElement("a"))
	body.SetAttribute("k", "1")
	body.AppendChild(f.doc.CreateElement("b"))

	if got := len(f.host.loop.queued); got != 1 {
		t.Fatalf("queued microtasks = %d, want 1", got)
	}
	if len(c.batches) != 0 {
		t.Fatal("records were delivered before the checkpoint")
	}

	f.host.loop.flush()
	if len(c.batches) != 1 || len(c.batches[0]) != 3 {
		t.Fatalf("batches = %v, want one batch of three", c.batches)
	}
	if !c.scoped[0] || f.host.scope.invocations != 1 {
		t.Errorf("callback scoped = %v, invocations = %d", c.scoped[0], f.host.scope.invocations)
	}
	if c.sources[0] != c.observer {
		t.Error("callback received a different observer")
	}

	body.AppendChild(f.doc.CreateElement("c"))
	if got := len(f.host.loop.queued); got != 1 {
		t.Errorf("queued microtasks after delivery = %d, want 1", got)
	}
	f.host.loop.flush()
	if len(c.batches) != 2 {
		t.Errorf("batches = %d, want 2", len(c.batches))
	}
}

func TestMutationDeliveryOrder(t *testing.T) {
	f := newObservation()
	body := f.doc.Body()
	var order []string
	first := f.host.NewMutationObserver(func([]dom.MutationRecord, dom.MutationObserver) {
		order = append(order, "first")
	})
	second := f.host.NewMutationObserver(func([]dom.MutationRecord, dom.MutationObserver) {
		order = append(order, "second")
	})
	opts := dom.MutationObserverInit{ChildList: true}
	if err := second.Observe(body, opts); err != nil {
		t.Fatal(err)
	}
	if err := first.Observe(body, opts); err != nil {
		t.Fatal(err)
	}

	body.AppendChild(f.doc.CreateElement("a"))
	f.host.loop.flush()

	if !slices.Equal(order, []string{"first", "second"}) {
		t.Errorf("order = %v, want creation order", order)
	}
}

func TestMutationTakeRecords(t *testing.T) {
	f := newObservation()
	body := f.doc.Body()
	c := f.collect()
	mustObserve(t, c, body, dom.MutationObserverInit{ChildList: true})

	body.AppendChild(f.doc.CreateElement("a"))
	taken := c.observer.TakeRecords()
	if len(taken) != 1 || describe(taken[0]) != "childList body +[a] -[] prev=- next=-" {
		t.Fatalf("TakeRecords = %v", taken)
	}
	if again := c.observer.TakeRecords(); len(again) != 0 {
		t.Errorf("second TakeRecords = %v, want none", again)
	}

	f.host.loop.flush()
	if len(c.batches) != 0 {
		t.Errorf("taken records were delivered again: %v", c.batches)
	}

	body.AppendChild(f.doc.CreateElement("b"))
	f.host.loop.flush()
	assertLines(t, c.lines(), []string{"childList body +[b] -[] prev=a next=-"})
}

func TestMutationDisconnect(t *testing.T) {
	f := newObservation()
	body := f.doc.Body()
	child := f.doc.CreateElement("child")
	body.AppendChild(child)
	c := f.collect()
	mustObserve(t, c, body, dom.MutationObserverInit{
		ChildList:  true,
		Attributes: true,
		Subtree:    true,
	})

	body.RemoveChild(child)
	body.AppendChild(f.doc.CreateElement("a"))
	c.observer.Disconnect()
	f.host.loop.flush()
	if len(c.batches) != 0 {
		t.Fatalf("disconnected observer was notified: %v", c.batches)
	}

	child.SetAttribute("k", "1")
	body.AppendChild(f.doc.CreateElement("b"))
	if len(f.host.loop.queued) != 0 {
		t.Error("a mutation scheduled work after the last observer disconnected")
	}
	if f.doc.mutations != nil {
		t.Error("registry kept after the last observer disconnected")
	}
	if got := c.observer.TakeRecords(); len(got) != 0 {
		t.Errorf("records after Disconnect = %v", got)
	}

	mustObserve(t, c, body, dom.MutationObserverInit{ChildList: true})
	body.AppendChild(f.doc.CreateElement("c"))
	f.host.loop.flush()
	assertLines(t, c.lines(), []string{"childList body +[c] -[] prev=b next=-"})
}

func TestMutationDisconnectKeepsOtherObservers(t *testing.T) {
	f := newObservation()
	body := f.doc.Body()
	gone, kept := f.collect(), f.collect()
	opts := dom.MutationObserverInit{ChildList: true}
	mustObserve(t, gone, body, opts)
	mustObserve(t, kept, body, opts)

	gone.observer.Disconnect()
	body.AppendChild(f.doc.CreateElement("a"))
	f.host.loop.flush()

	if len(gone.batches) != 0 {
		t.Error("disconnected observer was notified")
	}
	assertLines(t, kept.lines(), []string{"childList body +[a] -[] prev=- next=-"})
}

func TestMutationWithoutObserversIsInert(t *testing.T) {
	f := newObservation()
	body := f.doc.Body()
	child := f.doc.CreateElement("child")

	body.AppendChild(child)
	child.SetAttribute("k", "1")
	body.RemoveChild(child)

	if f.doc.mutations != nil || len(f.host.loop.queued) != 0 {
		t.Error("an unobserved document allocated observer state")
	}
}

func TestMutationClosedLoopKeepsRecords(t *testing.T) {
	f := newObservation()
	body := f.doc.Body()
	c := f.collect()
	mustObserve(t, c, body, dom.MutationObserverInit{ChildList: true})
	f.host.loop.closed = true

	body.AppendChild(f.doc.CreateElement("a"))

	if len(f.host.loop.queued) != 0 {
		t.Error("work was queued on a closed loop")
	}
	if got := c.observer.TakeRecords(); len(got) != 1 {
		t.Errorf("TakeRecords = %v, want the record", got)
	}
}

func TestMutationWithoutLoop(t *testing.T) {
	doc := NewDocument()
	observer := NewMutationObserver(doc, nil)
	if err := observer.Observe(doc.Body(), dom.MutationObserverInit{ChildList: true}); err != nil {
		t.Fatal(err)
	}

	doc.Body().AppendChild(doc.CreateElement("a"))

	if got := observer.TakeRecords(); len(got) != 1 {
		t.Errorf("TakeRecords = %v, want the record", got)
	}
}

func TestMutationIgnoresUAShadowSubtree(t *testing.T) {
	f := newObservation()
	host := f.doc.CreateElement("input").(*Element)
	uaBox := f.doc.CreateElement("div")
	uaText := f.doc.CreateTextNode("ua")
	uaBox.AppendChild(uaText)
	f.doc.Body().AppendChild(host)
	AttachUARoot(host, uaBox)

	c := f.collect()
	mustObserve(t, c, f.doc.Body(), dom.MutationObserverInit{
		ChildList:             true,
		Attributes:            true,
		CharacterDataOldValue: true,
		Subtree:               true,
	})

	uaBox.SetAttribute("a", "b")
	uaBox.SetID("inner")
	uaBox.AppendChild(f.doc.CreateElement("extra"))
	uaText.SetData("changed")
	uaBox.RemoveChild(uaBox.LastChild())
	uaBox.ReplaceChildren(f.doc.CreateElement("other"))
	host.SetAttribute("public", "1")
	host.AppendChild(f.doc.CreateElement("kid"))
	f.host.loop.flush()

	assertLines(t, c.lines(), []string{
		`attributes input public old="" has=false`,
		"childList input +[kid] -[] prev=- next=-",
	})
}

func TestMutationStrictTaskScope(t *testing.T) {
	if !CheckPhases {
		t.Skip("requires kitestrict")
	}

	f := newObservation()
	c := f.collect()
	body := f.doc.Body()
	f.host.idle = true

	for name, call := range map[string]func(){
		"new": func() { NewMutationObserver(f.doc, nil) },
		"observe": func() {
			c.observer.Observe(body, dom.MutationObserverInit{ChildList: true})
		},
		"take":       func() { c.observer.TakeRecords() },
		"disconnect": func() { c.observer.Disconnect() },
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if got := recover(); got != "idle" {
					t.Errorf("expected idle access guard, got %v", got)
				}
			}()
			call()
		})
	}
}

// BenchmarkMutationIdleFastPath uses a detached parent: attaching to a
// connected one allocates in the lifecycle walks, which observers don't touch.
func BenchmarkMutationIdleFastPath(b *testing.B) {
	f := newObservation()
	parent := f.doc.CreateElement("parent")
	child := f.doc.CreateElement("child")
	text := f.doc.CreateTextNode("a")
	parent.AppendChild(text)
	values := [2]string{"a", "b"}

	b.ReportAllocs()
	for i := range b.N {
		child.SetAttribute("k", values[i&1])
		child.SetID(values[i&1])
		text.SetData(values[i&1])
		parent.AppendChild(child)
		parent.RemoveChild(child)
	}
}

func BenchmarkMutationObserverChildList(b *testing.B) {
	f := newObservation()
	body := f.doc.Body()
	child := f.doc.CreateElement("child")
	delivered := 0
	observer := f.host.NewMutationObserver(
		func(records []dom.MutationRecord, _ dom.MutationObserver) {
			delivered += len(records)
		},
	)
	if err := observer.Observe(body, dom.MutationObserverInit{ChildList: true}); err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	for range b.N {
		body.AppendChild(child)
		body.RemoveChild(child)
		f.host.loop.flush()
	}
	if delivered != 2*b.N {
		b.Fatalf("delivered %d records, want %d", delivered, 2*b.N)
	}
}
