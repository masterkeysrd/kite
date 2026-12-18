package kitex

import (
	"fmt"
	"reflect"
	"runtime"
	"strings"
	"unicode"
)

type hookDescriptor interface {
	// hookKind identifies the hook under the inspection lock.
	hookKind() string
	// hookValue reads the current value under the inspection lock.
	hookValue() any
}

type namedHookDescriptor interface {
	// hookName supplies a label under the inspection lock.
	hookName() string
}

func (c *contextHookState[T]) hookKind() string { return "Context" }

func (c *contextHookState[T]) hookValue() any { return c.lastValue }

// HookSnapshot describes a single hook slot for DevTools.
type HookSnapshot struct {
	Kind  string `json:"kind"`
	Name  string `json:"name,omitempty"`
	Index int    `json:"index"`
	Value any    `json:"value"`
}

// VDOMSnapshot describes one mounted occurrence and its children.
type VDOMSnapshot struct {
	Kind        string          `json:"kind,omitempty"`
	Name        string          `json:"name"`
	Key         string          `json:"key,omitempty"`
	Props       any             `json:"props,omitempty"`
	State       []any           `json:"state,omitempty"`
	Hooks       []HookSnapshot  `json:"hooks,omitempty"`
	DeclFile    string          `json:"declFile,omitempty"`
	DeclLine    int             `json:"declLine,omitempty"`
	InstFile    string          `json:"instFile,omitempty"`
	InstLine    int             `json:"instLine,omitempty"`
	DomID       string          `json:"domId,omitempty"`
	DomUniqueID string          `json:"domUniqueId,omitempty"`
	UniqueID    string          `json:"uniqueId,omitempty"`
	Rect        any             `json:"rect"`
	Children    []*VDOMSnapshot `json:"children,omitempty"`
}

// inspectedRoots enumerates committed trees under renderMutex. Containers
// never identify roots, and mounting does not consult the inspector.
var inspectedRoots = make(map[*Root]struct{})

// BuildDevToolsSnapshot reads mounted trees under the render lock.
func BuildDevToolsSnapshot(lookup func(HostNode) (string, any)) []*VDOMSnapshot {
	renderMutex.Lock()
	defer renderMutex.Unlock()

	var roots []*VDOMSnapshot
	counter := 0
	for root := range inspectedRoots {
		snap := snapshotVDOMNode(root.tree, lookup, &counter)
		if snap != nil {
			roots = append(roots, snap)
		}
	}
	return roots
}

func snapshotVDOMNode(
	m *instance,
	lookup func(HostNode) (string, any),
	counter *int,
) *VDOMSnapshot {
	if m == nil || m.node == nil {
		return nil
	}
	node := m.node

	*counter++
	snap := &VDOMSnapshot{
		Name:     node.TagName(),
		Key:      node.Key(),
		UniqueID: fmt.Sprintf("vdom-%d", *counter),
	}

	if n := m.first(); n != nil {
		snap.DomID = m.host.root.host.NodeID(n)
		if lookup != nil {
			snap.DomUniqueID, snap.Rect = lookup(n)
		}
	}
	snap.Props = cleanProps(node.Props())
	snap.DeclFile, snap.DeclLine, snap.InstFile, snap.InstLine = SourceOf(node)

	switch {
	case m.component != nil:
		ci := m.component
		snap.Kind = "component"
		hooks := ci.hooks
		for idx, h := range hooks {
			if hd, ok := h.(hookDescriptor); ok {
				val := cleanProps(hd.hookValue())
				var hkName string
				if nh, ok := h.(namedHookDescriptor); ok {
					hkName = nh.hookName()
				}
				snap.Hooks = append(snap.Hooks, HookSnapshot{
					Kind:  hd.hookKind(),
					Name:  hkName,
					Index: idx,
					Value: val,
				})
				snap.State = append(snap.State, val)
			} else if hv, ok := h.(hookValuer); ok {
				val := cleanProps(hv.getValue())
				snap.Hooks = append(snap.Hooks, HookSnapshot{
					Kind:  "Hook",
					Index: idx,
					Value: val,
				})
				snap.State = append(snap.State, val)
			} else {
				val := cleanProps(h)
				snap.Hooks = append(snap.Hooks, HookSnapshot{
					Kind:  "Hook",
					Index: idx,
					Value: val,
				})
				snap.State = append(snap.State, val)
			}
		}
	case m.entry != nil:
		snap.Kind = "provider"
	case m.boundary != nil:
		snap.Kind = "boundary"
	default:
		snap.Kind = "element"
	}
	for _, child := range m.children {
		if s := snapshotVDOMNode(child, lookup, counter); s != nil {
			snap.Children = append(snap.Children, s)
		}
	}

	return snap
}

func cleanProps(val any) any {
	if val == nil {
		return nil
	}
	v := reflect.ValueOf(val)
	return make(snapshotPath).cleanValue(v)
}

func extractFuncName(v reflect.Value) string {
	if !v.IsValid() || v.Kind() != reflect.Func || v.IsNil() {
		return ""
	}
	fn := runtime.FuncForPC(v.Pointer())
	if fn == nil {
		return ""
	}
	return extractFuncNameFromFull(fn.Name())
}

func extractFuncNameFromFull(full string) string {
	if idx := strings.LastIndex(full, "/"); idx >= 0 {
		full = full[idx+1:]
	}
	parts := strings.Split(full, ".")
	if len(parts) < 2 {
		return ""
	}
	for _, raw := range parts[1:] {
		p := strings.TrimSuffix(raw, "-fm")
		if p == "" ||
			strings.HasPrefix(p, "func") ||
			strings.HasPrefix(p, "glob") ||
			strings.HasPrefix(p, "deferwrap") ||
			strings.HasPrefix(p, "gowrap") ||
			isAllDigits(p) {
			return ""
		}
	}
	last := strings.TrimSuffix(parts[len(parts)-1], "-fm")
	if !isGoIdentifier(last) {
		return ""
	}
	return last
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func isGoIdentifier(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		if i == 0 {
			if !unicode.IsLetter(r) && r != '_' {
				return false
			}
		} else {
			if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' {
				return false
			}
		}
	}
	return true
}

type snapshotRef struct {
	typ    reflect.Type
	ptr    uintptr
	length int
}

type snapshotPath map[snapshotRef]bool

func (path snapshotPath) cleanValue(v reflect.Value) any {
	switch v.Kind() {
	case reflect.Pointer, reflect.Map, reflect.Slice:
		ref := snapshotRef{typ: v.Type(), ptr: v.Pointer()}
		if v.Kind() == reflect.Slice {
			ref.length = v.Len()
		}
		if path[ref] {
			return "[Circular]"
		}
		path[ref] = true
		defer delete(path, ref)
	}
	cleanValue := path.cleanValue
	switch v.Kind() {
	case reflect.Func:
		if v.IsNil() {
			return nil
		}
		return "ƒ () {}"
	case reflect.Chan, reflect.UnsafePointer:
		return nil
	case reflect.Pointer:
		if v.IsNil() {
			return nil
		}
		return cleanValue(v.Elem())
	case reflect.Interface:
		if v.IsNil() {
			return nil
		}
		return cleanValue(v.Elem())
	case reflect.Struct:
		// Check if this struct implements dom.Node to avoid recursive DOM serialization
		if v.CanInterface() {
			if n, ok := reflect.TypeAssert[interface{ NodeName() string }](v); ok {
				return fmt.Sprintf("Node(%s)", n.NodeName())
			}
		}
		m := make(map[string]any)
		t := v.Type()
		for i := 0; i < v.NumField(); i++ {
			f := t.Field(i)
			if f.PkgPath != "" {
				continue // skip unexported fields
			}
			fv := v.Field(i)
			cleaned := cleanValue(fv)
			if cleaned != nil {
				m[f.Name] = cleaned
			}
		}
		return m
	case reflect.Map:
		m := make(map[string]any)
		for _, k := range v.MapKeys() {
			kv := v.MapIndex(k)
			cleaned := cleanValue(kv)
			if cleaned != nil {
				m[fmt.Sprint(k.Interface())] = cleaned
			}
		}
		return m
	case reflect.Slice, reflect.Array:
		if v.Kind() == reflect.Slice && v.IsNil() {
			return nil
		}
		list := make([]any, 0, v.Len())
		for i := 0; i < v.Len(); i++ {
			cleaned := cleanValue(v.Index(i))
			if cleaned != nil {
				list = append(list, cleaned)
			}
		}
		return list
	default:
		if v.IsValid() && v.CanInterface() {
			return v.Interface()
		}
		return nil
	}
}
