package x11

import "slices"

// xdndVersion is the XDND protocol version the window advertises.
const xdndVersion = 5

const (
	// xdndMoreTypes marks an XdndEnter whose types live in XdndTypeList.
	xdndMoreTypes = 1

	// xdndAccept is the XdndStatus and XdndFinished accept bit.
	xdndAccept = 1

	// xdndVersionShift is the position of the version in XdndEnter data 1.
	xdndVersionShift = 24

	// xdndCoordShift splits the packed XdndPosition root coordinates.
	xdndCoordShift = 16

	// xdndCoordMask selects one 16-bit XdndPosition coordinate.
	xdndCoordMask = 0xffff

	// xdndInlineTypes is how many types an XdndEnter message carries.
	xdndInlineTypes = 3
)

// xdndEnter is the decoded payload of an XdndEnter client message.
type xdndEnter struct {
	source  uintptr
	version int
	// listed reports that the types are in the source's XdndTypeList.
	listed bool
	// types holds the inline type atoms that are set.
	types []uintptr
}

// parseXdndEnter decodes the data words of an XdndEnter client message.
func parseXdndEnter(data [5]uint64) xdndEnter {
	enter := xdndEnter{
		source:  uintptr(data[0]),
		version: int(data[1] >> xdndVersionShift),
		listed:  data[1]&xdndMoreTypes != 0,
	}

	for _, atom := range data[2 : 2+xdndInlineTypes] {
		if atom != 0 {
			enter.types = append(enter.types, uintptr(atom))
		}
	}

	return enter
}

// xdndPosition unpacks the root coordinates of an XdndPosition message.
func xdndPosition(packed uint64) (x, y int32) {
	x = int32(packed >> xdndCoordShift & xdndCoordMask)
	y = int32(packed & xdndCoordMask)

	return x, y
}

// buildXdndStatus builds the reply to XdndPosition.
func buildXdndStatus(
	target, source, statusAtom, action uintptr,
	accept bool,
) xClientMessageEvent {
	var flags uint64
	if accept {
		flags = xdndAccept
	}

	return xClientMessageEvent{
		Type:        evClientMessage,
		Window:      source,
		MessageType: statusAtom,
		Format:      32,
		Data: [5]uint64{
			uint64(target),
			flags,
			0,
			0,
			uint64(action),
		},
	}
}

// buildXdndFinished builds the reply to XdndDrop.
func buildXdndFinished(
	target, source, finishedAtom, action uintptr,
	accepted bool,
) xClientMessageEvent {
	var flags, result uint64
	if accepted {
		flags, result = xdndAccept, uint64(action)
	}

	return xClientMessageEvent{
		Type:        evClientMessage,
		Window:      source,
		MessageType: finishedAtom,
		Format:      32,
		Data:        [5]uint64{uint64(target), flags, result, 0, 0},
	}
}

// containsAtom reports whether atoms holds atom.
func containsAtom(atoms []uintptr, atom uintptr) bool {
	return atom != 0 && slices.Contains(atoms, atom)
}
