package osdrive

import (
	"fmt"
	"time"
)

const (
	raiseAction = "AXRaise"             // Window action that moves it above its siblings.
	axSeconds   = 0.25                  // Bound each message to an unresponsive process.
	focusWait   = 2 * time.Second       // Allow asynchronous foreground activation.
	focusPoll   = 20 * time.Millisecond // Avoid spinning during activation.
)

// AXError codes. A timeout reports cannotComplete; a window that cannot be
// raised reports either unsupported code.
const (
	cannotComplete       = -25204
	attributeUnsupported = -25205
	actionUnsupported    = -25206
)

// axElement stops issuing messages after the first timeout on this node.
type axElement struct {
	id     uintptr
	failed bool
}

func element(id uintptr) *axElement {
	valid := id != 0 && cf.typeID(id) == cg.elementType() && cg.timeout(id, axSeconds) == 0

	return &axElement{id: id, failed: !valid}
}

// copy returns an owned reference, or zero for unavailable attributes.
func (e *axElement) copy(name string) uintptr {
	if e.failed {
		return 0
	}
	key := cf.create(0, name, utf8Encoding)
	if key == 0 {
		return 0
	}
	defer cf.release(key)

	var value uintptr
	status := cg.attribute(e.id, key, &value)
	if status != 0 {
		e.failed = status == cannotComplete

		return 0
	}

	return value
}

func (e *axElement) text(name string) string {
	ref := e.copy(name)
	if ref == 0 {
		return ""
	}
	defer cf.release(ref)

	return scalar(ref)
}

// flag reads a boolean attribute, returning fallback when it is absent or
// unsupported by the element.
func (e *axElement) flag(name string, fallback bool) bool {
	return parseAXBool(e.text(name), fallback)
}

// parseAXBool maps the scalar text of a boolean attribute to its value.
func parseAXBool(raw string, fallback bool) bool {
	switch raw {
	case "true":
		return true
	case "false":
		return false
	default:
		return fallback
	}
}

func (e *axElement) pair(name string, kind uint32) cgPoint {
	ref := e.copy(name)
	if ref == 0 {
		return cgPoint{}
	}
	defer cf.release(ref)

	var p cgPoint
	if cf.typeID(ref) == cg.valueType() {
		cg.value(ref, kind, &p)
	}

	return p
}

func (e *axElement) bounds() Rect {
	const pointType, sizeType = 1, 2 // AXValue CGPoint and CGSize tags.
	pos := e.pair("AXPosition", pointType)
	size := e.pair("AXSize", sizeType)

	return Rect{Origin: Point(pos), Size: Size{Width: size.X, Height: size.Y}}
}

func (e *axElement) actions() []string {
	if e.failed {
		return nil
	}
	var list uintptr
	status := cg.actions(e.id, &list)
	if status != 0 || list == 0 {
		e.failed = status == cannotComplete

		return nil
	}
	defer cf.release(list)

	var result []string
	for i := range cf.count(list) {
		result = append(result, scalar(cf.at(list, i)))
	}

	return result
}

func axNode(id uintptr, visit func(uintptr) bool) Node {
	e := element(id)
	n := Node{
		Role:        e.text("AXRole"),
		Subrole:     e.text("AXSubrole"),
		Title:       e.text("AXTitle"),
		Description: e.text("AXDescription"),
		Bounds:      e.bounds(),
		Actions:     e.actions(),
		Enabled:     e.flag("AXEnabled", true),
		Focused:     e.flag("AXFocused", false),
	}
	if !secure(n.Role, n.Subrole) {
		n.Value = e.text("AXValue")
	}

	children := e.copy("AXChildren")
	if e.failed {
		return Node{}
	}
	if children == 0 {
		return n
	}
	defer cf.release(children)

	if cf.typeID(children) == cf.arrayType() {
		for i := range cf.count(children) {
			if !visit(cf.at(children, i)) {
				break
			}
		}
	}

	return n
}

// withWindow keeps both the application and the owning array alive during use.
func withWindow(w Window, use func(uintptr, uintptr) error) error {
	live, err := w.refresh()
	if err != nil {
		return err
	}

	app := cg.app(int32(live.Owner.PID))
	if app == 0 {
		return fmt.Errorf("application %d: %w", live.Owner.PID, ErrNotFound)
	}
	defer cf.release(app)
	list := element(app).copy("AXWindows")
	if list == 0 {
		return fmt.Errorf("AXWindows for %d: %w", live.Owner.PID, ErrNotFound)
	}
	defer cf.release(list)
	if cf.typeID(list) != cf.arrayType() {
		return fmt.Errorf("AXWindows: %w", ErrNotFound)
	}

	candidates := make([]Window, cf.count(list))
	for i := range candidates {
		e := element(cf.at(list, i))
		candidates[i] = Window{Owner: live.Owner, Bounds: e.bounds(), Title: e.text("AXTitle")}
	}
	index := matchAX(live, candidates)
	if index < 0 {
		return fmt.Errorf("AX window %d: %w", w.ID, ErrNotFound)
	}

	return use(app, cf.at(list, index))
}

func read(w Window, opts ReadOptions) (*Tree, error) {
	var tree *Tree
	err := withWindow(w, func(_, root uintptr) error {
		tree = snapshot(root, opts, axNode)

		return nil
	})

	return tree, err
}

// raise makes the application frontmost, then raises the window. Some system
// windows, such as Calculator's, refuse the raise even though activating their
// application already shows them; focus then relies on the frontmost check.
func raise(app, window uintptr) error {
	front := cf.create(0, "AXFrontmost", utf8Encoding)
	action := cf.create(0, raiseAction, utf8Encoding)
	defer cf.release(front)
	defer cf.release(action)

	if status := cg.set(app, front, cf.booleanTrue); status != 0 {
		return fmt.Errorf("osdrive: AXFrontmost: %d", status)
	}

	status := cg.perform(window, action)
	if status != 0 && status != attributeUnsupported && status != actionUnsupported {
		return fmt.Errorf("osdrive: AXRaise: %d", status)
	}

	return nil
}

func focus(w Window) error {
	if err := withWindow(w, raise); err != nil {
		return err
	}

	deadline := time.NewTimer(focusWait)
	defer deadline.Stop()
	ticker := time.NewTicker(focusPoll)
	defer ticker.Stop()
	for {
		app, err := Frontmost()
		if err != nil {
			return err
		}
		if app.PID == w.Owner.PID {
			return nil
		}

		select {
		case <-deadline.C:
			return fmt.Errorf("osdrive: PID %d did not become frontmost", w.Owner.PID)
		case <-ticker.C:
		}
	}
}
