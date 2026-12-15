package kitex

var InspectDeepEqual = deepEqualProps
var InspectDepsEqual = depsEqual
var InspectContextEqual = contextValuesEqual[any]
var InspectCleanProps = cleanProps
var InspectComparable = isSafelyComparable
var InspectComponents = &componentRegistry
var InspectSetters = &setterRegistry

const InspectMemoThreshold = memoComplexityThreshold

func InspectComplexityOf(n Node) int { return n.(nodeInternal).complexity() }
func (r *Root) MemoEnabled() bool {
	return r.ComplexityScore() > memoComplexityThreshold
}
func (r *Root) ComplexityScore() int { return r.tree.component.complexityScore }
func (r *Root) InspectDirty() bool   { return r.tree.component.dirty.Load() }
func (r *Root) InspectOutput() Node {
	if r.tree == nil || len(r.tree.children) == 0 || r.tree.children[0] == nil {
		return nil
	}
	return r.tree.children[0].node
}
func InspectSourceOf(n Node) (string, int, string, int) { return n.(sourceTracker).getSource() }
func InspectHookReader() func(int) (any, bool) {
	return getCurrentComponent().(componentInstance).getHookState
}
func InspectEntry[T any](n *ProviderNode[T]) *contextEntry[T] { return n.newEntry() }
func (e *contextEntry[T]) Apply(old, next *ProviderNode[T])   { e.update(old, next) }
func (e *contextEntry[T]) Value() T                           { return e.value }
