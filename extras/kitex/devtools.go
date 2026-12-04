package kitex

import (
	"fmt"
	"reflect"
	"runtime"
	"strings"
	"unicode"

	"github.com/masterkeysrd/kite/dom"
	"github.com/masterkeysrd/kite/engine"
	"github.com/masterkeysrd/kite/geom"
	"github.com/masterkeysrd/kite/internal/layout"
)

type hookDescriptor interface {
	hookKind() string
	hookValue() any
}

type namedHookDescriptor interface {
	hookName() string
}

func (c *contextHookState[T]) hookKind() string { return "Context" }
func (c *contextHookState[T]) hookValue() any   { return c.lastValue }

type HookSnapshot struct {
	Kind  string `json:"kind"`
	Name  string `json:"name,omitempty"`
	Index int    `json:"index"`
	Value any    `json:"value"`
}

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
	Rect        geom.Rect       `json:"rect"`
	Children    []*VDOMSnapshot `json:"children,omitempty"`
}

func BuildDevToolsSnapshot(eng *engine.Engine) []*VDOMSnapshot {
	renderMutex.Lock()
	defer renderMutex.Unlock()

	boundsMap := make(map[layout.Node]layout.Rect)
	if eng != nil {
		rv := eng.RenderView()
		if rv != nil {
			computeAllBounds(rv.Fragment(), layout.Point{X: 0, Y: 0}, boundsMap)
			for _, overlay := range rv.Overlays() {
				offset := overlay.Offset()
				computeAllBounds(overlay.Fragment(), offset, boundsMap)
			}
		}
	}

	var roots []*VDOMSnapshot
	counter := 0
	for container, root := range activeRoots {
		if root != nil {
			snap := snapshotVDOMNode(eng, root.tree, container, boundsMap, &counter)
			if snap != nil {
				roots = append(roots, snap)
			}
		}
	}
	return roots
}

func computeAllBounds(frag *layout.Fragment, origin layout.Point, m map[layout.Node]layout.Rect) {
	if frag == nil {
		return
	}
	rect := layout.Rect{Origin: origin, Size: frag.Size}
	if frag.Node != nil {
		if _, ok := m[frag.Node]; !ok {
			m[frag.Node] = rect
		} else {
			existing := m[frag.Node]
			newRect := layout.Rect{
				Origin: layout.Point{
					X: min(existing.Origin.X, rect.Origin.X),
					Y: min(existing.Origin.Y, rect.Origin.Y),
				},
			}
			newRect.Size = layout.Size{
				Width:  max(existing.Origin.X+existing.Size.Width, rect.Origin.X+rect.Size.Width) - newRect.Origin.X,
				Height: max(existing.Origin.Y+existing.Size.Height, rect.Origin.Y+rect.Size.Height) - newRect.Origin.Y,
			}
			m[frag.Node] = newRect
		}
	}
	for _, child := range frag.Children {
		offset := child.Offset
		childOrigin := layout.Point{X: origin.X + offset.X, Y: origin.Y + offset.Y}
		computeAllBounds(child.Fragment, childOrigin, m)
	}
}

func snapshotVDOMNode(eng *engine.Engine, node Node, container dom.Element, boundsMap map[layout.Node]layout.Rect, counter *int) *VDOMSnapshot {
	if node == nil {
		return nil
	}

	*counter++
	snap := &VDOMSnapshot{
		Name:     node.TagName(),
		Key:      node.Key(),
		UniqueID: fmt.Sprintf("vdom-%d", *counter),
	}

	var refNode dom.Node
	if ni, ok := node.(nodeInternal); ok {
		reals := ni.realNodes()
		if len(reals) > 0 {
			refNode, _ = reals[0].(dom.Node)
		}
	}

	if refNode != nil {
		if el, ok := refNode.(dom.Element); ok {
			snap.DomID = el.ID()
		}
		if eng != nil {
			if ro := eng.RenderObject(refNode); ro != nil {
				if r, ok := boundsMap[ro]; ok {
					snap.Rect = geom.Rect{Origin: geom.Point{X: float32(r.Origin.X), Y: float32(r.Origin.Y)}, Size: geom.Size{Width: float32(r.Size.Width), Height: float32(r.Size.Height)}}
					snap.DomUniqueID = fmt.Sprintf("%s:%s:%s:%d,%d", refNode.Kind().String(), refNode.NodeName(), snap.DomID, r.Origin.X, r.Origin.Y)
				}
			}
		}
	}

	snap.Props = cleanProps(node.Props())

	if st, ok := node.(sourceTracker); ok {
		snap.DeclFile, snap.DeclLine, snap.InstFile, snap.InstLine = st.getSource()
	}

	if ci, ok := node.(componentNodeInspector); ok {
		snap.Kind = "component"
		hooks := ci.getHooks()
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

		rendered := ci.getRendered()
		if rendered != nil {
			childSnap := snapshotVDOMNode(eng, rendered, container, boundsMap, counter)
			if childSnap != nil {
				snap.Children = append(snap.Children, childSnap)
			}
		}
	} else {
		if ni, ok := node.(nodeInternal); ok && ni.isProvider() {
			snap.Kind = "provider"
		} else if _, ok := node.(*ErrorBoundaryNode); ok {
			snap.Kind = "boundary"
		} else {
			snap.Kind = "element"
		}
		for _, child := range node.Children() {
			childSnap := snapshotVDOMNode(eng, child, container, boundsMap, counter)
			if childSnap != nil {
				snap.Children = append(snap.Children, childSnap)
			}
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
			if n, ok := reflect.TypeAssert[dom.Node](v); ok {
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
