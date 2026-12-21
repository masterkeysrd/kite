//go:build linux && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

package x11

import (
	"encoding/binary"
	"time"
	"unsafe"

	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/gfx/backend"
)

// evSelectionRequest asks the selection owner for its data.
const evSelectionRequest = 30

// xdndDropTimeoutSeconds is how long a source waits for XdndFinished after
// XdndDrop before it gives up on a target that never answers.
const xdndDropTimeoutSeconds = 5

// maxDescent bounds the walk from the root to the window under the pointer.
const maxDescent = 16

// leftButton is the X button number of the primary button.
const leftButton = 1

// xSelectionRequestEvent mirrors XSelectionRequestEvent on 64-bit LP64.
type xSelectionRequestEvent struct {
	Type      int32
	_         int32
	Serial    uint64
	SendEvent int32
	_         int32
	Display   uintptr
	Owner     uintptr
	Requestor uintptr
	Selection uintptr
	Target    uintptr
	Property  uintptr
	Time      uint64
}

// outboundSource tracks the XDND session this window runs as the drag source.
type outboundSource struct {
	targets []outboundTarget
	// atoms holds the atom of each entry of targets, in the same order.
	atoms       []uintptr
	names       map[uintptr]string
	done        func(backend.DragEffect)
	action      uintptr
	awareAtom   uintptr
	targetsAtom uintptr
	target      uintptr
	version     int
	accepted    bool
	replyAction uintptr
	dropped     bool
	deadline    time.Time
}

// StartOutboundDrag claims XdndSelection and follows the pointer over other
// windows until the user drops or cancels. The pointer stays grabbed to this
// window because the button that began the drag is still down. It runs on the
// window thread and calls done once.
func (w *Window) StartOutboundDrag(req backend.OutboundDrag, done func(backend.DragEffect)) {
	targets := outboundTargets(req.Items)
	if !w.canStartOutbound() || len(targets) == 0 {
		done(backend.DragEffectNone)

		return
	}

	source := w.newOutboundSource(req, targets, done)

	w.activeButton = 0
	w.outbound = source

	xlib.setSelectionOwner(w.display, w.drop.selectionAtom, w.window, 0)
	xlib.flush(w.display)
}

// canStartOutbound reports whether the window can own a selection now.
func (w *Window) canStartOutbound() bool {
	return w.outbound == nil && !w.closed.Load() && w.display != 0 && w.window != 0 &&
		w.drop.selectionAtom != 0 && xlib.setSelectionOwner != nil
}

// newOutboundSource interns the atoms of a drag.
func (w *Window) newOutboundSource(
	req backend.OutboundDrag,
	targets []outboundTarget,
	done func(backend.DragEffect),
) *outboundSource {
	dpy := w.display
	move := internAtom(dpy, xdndActionMoveName, 0)
	link := internAtom(dpy, xdndActionLinkName, 0)

	source := &outboundSource{
		targets:     targets,
		done:        done,
		awareAtom:   internAtom(dpy, "XdndAware", 0),
		targetsAtom: internAtom(dpy, targetsName, 0),
		names: map[uintptr]string{
			w.drop.copyAtom: xdndActionCopyName,
			move:            xdndActionMoveName,
			link:            xdndActionLinkName,
		},
	}

	for _, target := range targets {
		source.atoms = append(source.atoms, internAtom(dpy, target.name, 0))
	}

	for atom, name := range source.names {
		if name == xdndActionName(req.Allowed) {
			source.action = atom
		}
	}

	return source
}

// outboundEvent handles an X event while a drag runs and reports whether it
// consumed it. The drag swallows pointer and key input.
func (w *Window) outboundEvent(ev *xEvent) bool {
	s := w.outbound
	if s.dropped && time.Now().After(s.deadline) {
		w.finishOutbound(backend.DragEffectNone)

		return false
	}

	switch ev.typ() {
	case evMotionNotify:
		me := (*xMotionEvent)(unsafe.Pointer(ev))
		w.outboundMove(me.XRoot, me.YRoot, me.Time)
	case evButtonRelease:
		be := (*xButtonEvent)(unsafe.Pointer(ev))
		if be.Button == leftButton {
			w.outboundRelease(be.Time)
		}
	case evKeyPress:
		ke := (*xKeyEvent)(unsafe.Pointer(ev))
		if w.translateKeyEvent(ke).Code == key.KeyEscape {
			w.outboundCancel()
		}
	case evSelectionRequest:
		w.outboundServe((*xSelectionRequestEvent)(unsafe.Pointer(ev)))
	case evClientMessage:
		return w.outboundMessage((*xClientMessageEvent)(unsafe.Pointer(ev)))
	case evButtonPress, evKeyRelease, evEnterNotify, evLeaveNotify:
	default:
		return false
	}

	return true
}

// outboundMessage consumes the replies of the target.
func (w *Window) outboundMessage(cm *xClientMessageEvent) bool {
	switch cm.MessageType {
	case w.drop.statusAtom:
		w.outboundStatus(parseXdndStatus(cm.Data))
	case w.drop.finishedAtom:
		w.outboundFinished(parseXdndFinished(cm.Data))
	default:
		return false
	}

	return true
}

// outboundMove follows the pointer to the window under it.
func (w *Window) outboundMove(rootX, rootY int32, at uint64) {
	s := w.outbound

	target, version := w.awareWindowAt(rootX, rootY)
	if target != s.target {
		w.outboundLeave()
		w.outboundEnter(target, version)
	}

	if s.target == 0 {
		return
	}

	w.sendDropMessage(buildXdndSourcePosition(
		w.window, s.target, w.drop.positionAtom, s.action, rootX, rootY, at,
	))
}

// outboundEnter opens a session with target, a window that speaks XDND.
func (w *Window) outboundEnter(target uintptr, version int) {
	s := w.outbound
	if target == 0 {
		return
	}

	s.target = target
	s.version = negotiatedVersion(version)
	s.accepted = false

	if len(s.atoms) > xdndInlineTypes {
		xlib.changeProperty(
			w.display, w.window, w.drop.typeListAtom, xaAtom, 32, propModeReplace,
			unsafe.Pointer(&s.atoms[0]), int32(len(s.atoms)),
		)
	}

	w.sendDropMessage(buildXdndSourceEnter(
		w.window, target, w.drop.enterAtom, s.version, s.atoms,
	))
}

// outboundLeave tells the current target the pointer left.
func (w *Window) outboundLeave() {
	s := w.outbound
	if s.target == 0 {
		return
	}

	w.sendDropMessage(buildXdndSourceLeave(w.window, s.target, w.drop.leaveAtom))

	s.target, s.accepted = 0, false
}

// outboundRelease drops on an accepting target or ends the drag unaccepted.
func (w *Window) outboundRelease(at uint64) {
	s := w.outbound
	if s.target == 0 || !s.accepted {
		w.outboundCancel()

		return
	}

	s.dropped = true
	s.deadline = time.Now().Add(xdndDropTimeoutSeconds * time.Second)

	w.sendDropMessage(buildXdndSourceDrop(w.window, s.target, w.drop.dropAtom, at))

	if s.version < 2 {
		w.finishOutbound(effectOfXdndAction(s.names[s.replyAction]))
	}
}

// outboundCancel ends the drag without a drop.
func (w *Window) outboundCancel() {
	w.outboundLeave()
	w.finishOutbound(backend.DragEffectNone)
}

// outboundStatus records whether the target would accept the drop.
func (w *Window) outboundStatus(reply xdndReply) {
	s := w.outbound
	if reply.target != s.target || s.dropped {
		return
	}

	s.accepted, s.replyAction = reply.accepted, reply.action
}

// outboundFinished ends the drag with what the target did.
func (w *Window) outboundFinished(reply xdndReply) {
	s := w.outbound
	if reply.target != s.target || !s.dropped {
		return
	}

	effect := backend.DragEffectNone
	if reply.accepted {
		effect = effectOfXdndAction(s.names[reply.action])
	}

	w.finishOutbound(effect)
}

// finishOutbound gives up XdndSelection and reports the outcome once.
func (w *Window) finishOutbound(effect backend.DragEffect) {
	s := w.outbound
	if s == nil {
		return
	}

	w.outbound = nil

	if w.display != 0 && xlib.setSelectionOwner != nil {
		xlib.setSelectionOwner(w.display, w.drop.selectionAtom, 0, 0)
		xlib.flush(w.display)
	}

	s.done(effect)
}

// outboundServe answers a target that converts XdndSelection.
func (w *Window) outboundServe(req *xSelectionRequestEvent) {
	s := w.outbound
	property := uintptr(0)

	if req.Selection == w.drop.selectionAtom {
		property = w.writeSelection(s, req)
	}

	reply := xSelectionEvent{
		Type:      evSelectionNotify,
		Requestor: req.Requestor,
		Selection: req.Selection,
		Target:    req.Target,
		Property:  property,
		Time:      req.Time,
	}

	var ev xEvent

	*(*xSelectionEvent)(unsafe.Pointer(&ev)) = reply

	xlib.sendEvent(w.display, req.Requestor, 0, 0, &ev)
	xlib.flush(w.display)
}

// writeSelection stores the answer on the requestor and returns the property
// it used, or 0 when the target is not served.
func (w *Window) writeSelection(s *outboundSource, req *xSelectionRequestEvent) uintptr {
	property := req.Property
	if property == 0 {
		property = req.Target
	}

	if req.Target == s.targetsAtom {
		atoms := append([]uintptr{s.targetsAtom}, s.atoms...)
		xlib.changeProperty(
			w.display, req.Requestor, property, xaAtom, 32, propModeReplace,
			unsafe.Pointer(&atoms[0]), int32(len(atoms)),
		)

		return property
	}

	for index, atom := range s.atoms {
		if atom != req.Target {
			continue
		}

		data := append([]byte(nil), s.targets[index].data...)
		data = append(data, 0)

		xlib.changeProperty(
			w.display, req.Requestor, property, req.Target, 8, propModeReplace,
			unsafe.Pointer(&data[0]), int32(len(data)-1),
		)

		return property
	}

	return 0
}

// awareWindowAt finds the XDND-aware window under a root point and the
// protocol version it speaks. This window itself never counts.
func (w *Window) awareWindowAt(rootX, rootY int32) (uintptr, int) {
	root := xlib.rootWindow(w.display, xlib.defaultScreen(w.display))
	current := root

	for range maxDescent {
		var x, y int32

		var child uintptr

		xlib.translateCoordinates(w.display, root, current, rootX, rootY, &x, &y, &child)

		if child == 0 {
			return 0, 0
		}

		if child == w.window {
			return 0, 0
		}

		if version := w.awareVersion(child); version > 0 {
			return child, version
		}

		current = child
	}

	return 0, 0
}

// awareVersion reads the XdndAware version of win, or 0 when it has none.
func (w *Window) awareVersion(win uintptr) int {
	raw := w.readPropertyType(win, w.outbound.awareAtom, xaAtom)
	if len(raw) < int(unsafe.Sizeof(uint64(0))) {
		return 0
	}

	return int(binary.NativeEndian.Uint64(raw))
}
