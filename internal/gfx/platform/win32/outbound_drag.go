package win32

import (
	"fmt"
	"strings"
	"unicode/utf16"

	"github.com/masterkeysrd/kite/gfx/backend"
)

// The DROPEFFECT values OLE uses. They match the bits of backend.DragEffect.
const (
	dropEffectCopy uint32 = 1
	dropEffectMove uint32 = 2
	dropEffectLink uint32 = 4
)

// dropFilesHeaderSize is the size of the DROPFILES header of an HDROP.
const dropFilesHeaderSize = 20

// dropFilesWideOffset is where the fWide flag sits in the DROPFILES header.
const dropFilesWideOffset = 16

// dropEffectsOf maps the effects a source allows to DROPEFFECT flags.
func dropEffectsOf(effects backend.DragEffect) uint32 {
	var flags uint32

	if effects.Has(backend.DragEffectCopy) {
		flags |= dropEffectCopy
	}

	if effects.Has(backend.DragEffectMove) {
		flags |= dropEffectMove
	}

	if effects.Has(backend.DragEffectLink) {
		flags |= dropEffectLink
	}

	return flags
}

// dragEffectOfDrop maps the DROPEFFECT a target performed to an effect.
func dragEffectOfDrop(flags uint32) backend.DragEffect {
	switch {
	case flags&dropEffectCopy != 0:
		return backend.DragEffectCopy
	case flags&dropEffectMove != 0:
		return backend.DragEffectMove
	case flags&dropEffectLink != 0:
		return backend.DragEffectLink
	default:
		return backend.DragEffectNone
	}
}

// payload is what an outbound drag offers, flattened into the formats a
// Windows target reads.
type payload struct {
	text  string
	html  string
	paths []string
}

// payloadOf collects the text, HTML and file paths of items. The first item
// of a type wins; files held in memory have no path to offer and are skipped.
func payloadOf(items []backend.OutboundDragItem) payload {
	var out payload

	for _, item := range items {
		switch {
		case item.IsFile:
			if item.File.Path != "" {
				out.paths = append(out.paths, item.File.Path)
			}
		case strings.EqualFold(item.Type, "text/html") && out.html == "":
			out.html = item.Data
		case isPlainText(item.Type) && out.text == "":
			out.text = item.Data
		}
	}

	return out
}

// isPlainText reports whether mime names plain text.
func isPlainText(mime string) bool {
	switch strings.ToLower(mime) {
	case "", "text", "text/plain":
		return true
	default:
		return false
	}
}

// utf16z encodes s as UTF-16 with a terminating NUL, as CF_UNICODETEXT wants.
func utf16z(s string) []uint16 {
	return append(utf16.Encode([]rune(s)), 0)
}

// hdropBytes builds the DROPFILES block of CF_HDROP: a header, then each path
// as NUL-terminated UTF-16 and one final NUL.
func hdropBytes(paths []string) []byte {
	var units []uint16

	for _, path := range paths {
		units = append(units, utf16z(path)...)
	}

	units = append(units, 0)

	data := make([]byte, dropFilesHeaderSize, dropFilesHeaderSize+len(units)*2)
	data[0] = dropFilesHeaderSize
	data[dropFilesWideOffset] = 1

	for _, unit := range units {
		data = append(data, byte(unit), byte(unit>>8))
	}

	return data
}

// cfHTMLBytes wraps fragment in the "HTML Format" clipboard envelope, whose
// header holds byte offsets of the markup and of the fragment inside it.
func cfHTMLBytes(fragment string) []byte {
	const (
		headerFormat = "Version:0.9\r\nStartHTML:%010d\r\nEndHTML:%010d\r\n" +
			"StartFragment:%010d\r\nEndFragment:%010d\r\n"
		prefix = "<html><body>\r\n<!--StartFragment-->"
		suffix = "<!--EndFragment-->\r\n</body></html>"
	)

	headerLen := len(fmt.Sprintf(headerFormat, 0, 0, 0, 0))
	startHTML := headerLen
	startFragment := startHTML + len(prefix)
	endFragment := startFragment + len(fragment)
	endHTML := endFragment + len(suffix)

	header := fmt.Sprintf(headerFormat, startHTML, endHTML, startFragment, endFragment)

	return []byte(header + prefix + fragment + suffix + "\x00")
}
