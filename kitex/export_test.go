package kitex

var InspectDeepEqual = deepEqualProps
var InspectDepsEqual = depsEqual
var InspectContextEqual = contextValuesEqual[any]
var InspectCleanProps = cleanProps
var InspectComparable = isSafelyComparable
var InspectComponents = &componentRegistry
var InspectSetters = &setterRegistry

const InspectMemoThreshold = memoComplexityThreshold

func InspectComplexityOf(n Node) int                    { return n.(nodeInternal).complexity() }
func (c *ComponentNode[P]) MemoEnabled() bool           { return c.shouldMemo }
func (c *ComponentNode[P]) ComplexityScore() int        { return c.complexityScore }
func InspectSourceOf(n Node) (string, int, string, int) { return n.(sourceTracker).getSource() }
func InspectHookReader() func(int) (any, bool) {
	return getCurrentComponent().(componentInstance).getHookState
}
func (p *ProviderNode[T]) InitInspectEntry()                       { p.initEntry() }
func (p *ProviderNode[T]) UpdateInspectEntry(old *ProviderNode[T]) { p.updateFrom(old) }
func (p *ProviderNode[T]) InspectEntryValue() T                    { return p.entry.value }
