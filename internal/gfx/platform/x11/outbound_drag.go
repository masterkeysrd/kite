package x11

import (
	"net/url"
	"path/filepath"
	"strings"

	"github.com/masterkeysrd/kite/gfx/backend"
)

// Names of the XDND action atoms a drag source offers and a target picks.
const (
	xdndActionCopyName = "XdndActionCopy"
	xdndActionMoveName = "XdndActionMove"
	xdndActionLinkName = "XdndActionLink"
)

// Names of the selection targets an outbound drag serves.
const (
	targetsName   = "TARGETS"
	utf8Name      = "UTF8_STRING"
	plainName     = "text/plain"
	plainUTF8Name = "text/plain;charset=utf-8"
	htmlName      = "text/html"
	uriListName   = "text/uri-list"
)

// xdndEnterVersionShift is the position of the version in XdndEnter data 1.
const xdndEnterVersionShift = 24

// outboundTarget is one selection target an outbound drag serves, and the
// bytes it answers with.
type outboundTarget struct {
	name string
	data []byte
}

// outboundTargets lists what a drag offers to XDND targets: text under the
// common text names, HTML, and one text/uri-list for all files with a path.
// The first item of a kind wins. Files held in memory have no path to offer.
func outboundTargets(items []backend.OutboundDragItem) []outboundTarget {
	var (
		targets []outboundTarget
		uris    strings.Builder
		seen    = map[string]bool{}
	)

	add := func(name string, data []byte) {
		if !seen[name] {
			seen[name] = true
			targets = append(targets, outboundTarget{name: name, data: data})
		}
	}

	for _, item := range items {
		switch {
		case item.IsFile:
			if item.File.Path != "" {
				uris.WriteString(fileURI(item.File.Path) + "\r\n")
			}
		case isPlainMIME(item.Type):
			for _, name := range []string{utf8Name, plainUTF8Name, plainName} {
				add(name, []byte(item.Data))
			}
		default:
			add(strings.ToLower(item.Type), []byte(item.Data))
		}
	}

	if uris.Len() > 0 {
		add(uriListName, []byte(uris.String()))
	}

	return targets
}

// isPlainMIME reports whether mime names plain text.
func isPlainMIME(mime string) bool {
	switch strings.ToLower(mime) {
	case "", "text", "text/plain":
		return true
	default:
		return false
	}
}

// fileURI formats a local path as a file:// URI with escaped characters.
func fileURI(path string) string {
	uri := url.URL{Scheme: "file", Path: filepath.ToSlash(path)}

	return uri.String()
}

// targetData returns the bytes served for the named target.
func targetData(targets []outboundTarget, name string) ([]byte, bool) {
	for _, target := range targets {
		if target.name == name {
			return target.data, true
		}
	}

	return nil, false
}

// xdndActionName names the XDND action that stands for the first effect of
// allowed, preferring copy, then move, then link.
func xdndActionName(allowed backend.DragEffect) string {
	switch {
	case allowed.Has(backend.DragEffectCopy):
		return xdndActionCopyName
	case allowed.Has(backend.DragEffectMove):
		return xdndActionMoveName
	case allowed.Has(backend.DragEffectLink):
		return xdndActionLinkName
	default:
		return xdndActionCopyName
	}
}

// effectOfXdndAction maps the name of the action a target performed to an
// effect. Other actions, such as ask or private, count as none.
func effectOfXdndAction(name string) backend.DragEffect {
	switch name {
	case xdndActionCopyName:
		return backend.DragEffectCopy
	case xdndActionMoveName:
		return backend.DragEffectMove
	case xdndActionLinkName:
		return backend.DragEffectLink
	default:
		return backend.DragEffectNone
	}
}

// packXdndPosition packs root coordinates for an XdndPosition message.
func packXdndPosition(x, y int32) uint64 {
	return uint64(uint16(x))<<xdndCoordShift | uint64(uint16(y))
}

// negotiatedVersion returns the XDND version to speak with a target.
func negotiatedVersion(target int) int {
	return min(target, xdndVersion)
}

// buildXdndSourceEnter builds the XdndEnter message that opens a session.
// Up to three types travel inline; more are listed in XdndTypeList.
func buildXdndSourceEnter(
	source, target, enterAtom uintptr,
	version int,
	types []uintptr,
) xClientMessageEvent {
	flags := uint64(version) << xdndEnterVersionShift

	var inline [xdndInlineTypes]uint64

	for index, atom := range types {
		if index == xdndInlineTypes {
			flags |= xdndMoreTypes

			break
		}

		inline[index] = uint64(atom)
	}

	return xClientMessageEvent{
		Type:        evClientMessage,
		Window:      target,
		MessageType: enterAtom,
		Format:      32,
		Data:        [5]uint64{uint64(source), flags, inline[0], inline[1], inline[2]},
	}
}

// buildXdndSourcePosition builds the XdndPosition message sent on each move.
func buildXdndSourcePosition(
	source, target, positionAtom, action uintptr,
	rootX, rootY int32,
	time uint64,
) xClientMessageEvent {
	return xClientMessageEvent{
		Type:        evClientMessage,
		Window:      target,
		MessageType: positionAtom,
		Format:      32,
		Data: [5]uint64{
			uint64(source),
			0,
			packXdndPosition(rootX, rootY),
			time,
			uint64(action),
		},
	}
}

// buildXdndSourceDrop builds the XdndDrop message.
func buildXdndSourceDrop(source, target, dropAtom uintptr, time uint64) xClientMessageEvent {
	return xClientMessageEvent{
		Type:        evClientMessage,
		Window:      target,
		MessageType: dropAtom,
		Format:      32,
		Data:        [5]uint64{uint64(source), 0, time, 0, 0},
	}
}

// buildXdndSourceLeave builds the XdndLeave message.
func buildXdndSourceLeave(source, target, leaveAtom uintptr) xClientMessageEvent {
	return xClientMessageEvent{
		Type:        evClientMessage,
		Window:      target,
		MessageType: leaveAtom,
		Format:      32,
		Data:        [5]uint64{uint64(source), 0, 0, 0, 0},
	}
}

// xdndReply is the decoded XdndStatus or XdndFinished a target sends back.
type xdndReply struct {
	target   uintptr
	accepted bool
	action   uintptr
}

// parseXdndStatus decodes XdndStatus: the accept bit is in data 1 and the
// action the target would perform in data 4.
func parseXdndStatus(data [5]uint64) xdndReply {
	return xdndReply{
		target:   uintptr(data[0]),
		accepted: data[1]&xdndAccept != 0,
		action:   uintptr(data[4]),
	}
}

// parseXdndFinished decodes XdndFinished: the accept bit is in data 1 and the
// action performed in data 2.
func parseXdndFinished(data [5]uint64) xdndReply {
	return xdndReply{
		target:   uintptr(data[0]),
		accepted: data[1]&xdndAccept != 0,
		action:   uintptr(data[2]),
	}
}
