package clipboard

import (
	"bytes"
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/masterkeysrd/kite/core/blob"
	coreclip "github.com/masterkeysrd/kite/core/clipboard"
)

// maxCustomFormats is the number of "web " custom formats one clipboard item
// can carry. Excess formats are ignored on write and on read.
const maxCustomFormats = 100

// maxCustomMapSize bounds an untrusted OS format map before it is decoded.
const maxCustomMapSize = 1 << 20

// customFormatSpec names the OS clipboard formats that carry the "web "
// custom format map and its indexed slots.
type customFormatSpec struct {
	mapName    string
	slotPrefix string
	slotSuffix string
}

// windowsCustomFormats names the Windows registered clipboard formats.
var windowsCustomFormats = customFormatSpec{
	mapName:    "Web Custom Format Map",
	slotPrefix: "Web Custom Format",
}

// darwinCustomFormats names the macOS pasteboard types.
var darwinCustomFormats = customFormatSpec{
	mapName:    "org.w3.web-custom-format.map",
	slotPrefix: "org.w3.web-custom-format.type-",
}

// linuxCustomFormats names the X11 targets and Wayland MIME types.
var linuxCustomFormats = customFormatSpec{
	mapName:    `application/web;type="custom/formatmap"`,
	slotPrefix: `application/web;type="custom/format`,
	slotSuffix: `"`,
}

// customEntry maps one custom MIME essence to its OS slot name.
type customEntry struct {
	mime string
	slot string
}

// customWrite is the OS representation of the custom formats of one item.
type customWrite struct {
	// mapData is the JSON format map, nil when the item has no custom format.
	mapData []byte
	// slots holds the payload of each OS slot by slot name.
	slots map[string][]byte
	// kept lists the "web "-prefixed formats that fit in the map.
	kept []string
}

// slotName returns the OS slot name of custom format index.
func (s customFormatSpec) slotName(index int) string {
	return s.slotPrefix + strconv.Itoa(index) + s.slotSuffix
}

// slotIndex reports the index a slot name stands for. Names that do not match
// the OS pattern exactly, or fall outside 0..maxCustomFormats-1, are invalid.
func (s customFormatSpec) slotIndex(name string) (int, bool) {
	digits, ok := strings.CutPrefix(name, s.slotPrefix)
	if !ok {
		return 0, false
	}

	digits, ok = strings.CutSuffix(digits, s.slotSuffix)
	if !ok || digits == "" || len(digits) > len(strconv.Itoa(maxCustomFormats)) {
		return 0, false
	}

	index, err := strconv.Atoi(digits)
	if err != nil || index < 0 || index >= maxCustomFormats {
		return 0, false
	}

	if strconv.Itoa(index) != digits {
		return 0, false
	}

	return index, true
}

// parseMap decodes an untrusted OS format map. Malformed JSON, invalid MIME
// keys and foreign slot names are dropped. The result is sorted by MIME type.
func (s customFormatSpec) parseMap(raw []byte) []customEntry {
	raw = bytes.TrimRight(raw, "\x00")
	if len(raw) == 0 || len(raw) > maxCustomMapSize {
		return nil
	}

	var decoded map[string]string
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return nil
	}

	var entries []customEntry
	usedSlots := make(map[string]bool, len(decoded))

	for mime, slot := range decoded {
		if !isEssence(mime) || usedSlots[slot] {
			continue
		}

		if _, ok := s.slotIndex(slot); !ok {
			continue
		}

		usedSlots[slot] = true
		entries = append(entries, customEntry{mime: mime, slot: slot})
	}

	slices.SortFunc(entries, func(a, b customEntry) int {
		return strings.Compare(a.mime, b.mime)
	})

	if len(entries) > maxCustomFormats {
		entries = entries[:maxCustomFormats]
	}

	return entries
}

// slotFor returns the slot that holds mime in the decoded format map.
func slotFor(entries []customEntry, mime string) (string, bool) {
	for _, entry := range entries {
		if entry.mime == mime {
			return entry.slot, true
		}
	}

	return "", false
}

// buildWrite collects the "web "-prefixed formats of item into a format map
// and indexed slots. Invalid MIME types are skipped and formats past
// maxCustomFormats are ignored, in MIME order.
func (s customFormatSpec) buildWrite(item payloads) customWrite {
	var out customWrite

	mapping := make(map[string]string)

	for _, key := range item.formats() {
		mime, ok := coreclip.ParseCustomType(key)
		if !ok || !isEssence(mime) {
			continue
		}

		if len(mapping) == maxCustomFormats {
			break
		}

		slot := s.slotName(len(mapping))
		mapping[mime] = slot

		if out.slots == nil {
			out.slots = make(map[string][]byte)
		}

		out.slots[slot] = item[key]
		out.kept = append(out.kept, key)
	}

	if len(mapping) == 0 {
		return out
	}

	// Marshalling a map of strings cannot fail.
	out.mapData, _ = json.Marshal(mapping)

	return out
}

// isName reports whether name is the format map or one slot of the spec.
func (s customFormatSpec) isName(name string) bool {
	if name == s.mapName {
		return true
	}

	_, ok := s.slotIndex(name)

	return ok
}

// writePayloads keeps the formats of item that known accepts and adds the
// custom format map and its slots under their OS names.
func (s customFormatSpec) writePayloads(
	item payloads,
	custom customWrite,
	known func(string) bool,
) payloads {
	out := make(payloads, len(item)+len(custom.slots)+1)

	for mime, data := range item {
		if known(mime) {
			out[mime] = data
		}
	}

	if custom.mapData == nil {
		return out
	}

	out[s.mapName] = custom.mapData
	maps.Copy(out, custom.slots)

	return out
}

// keptFormats turns the OS names that were written back into formats of the
// item: the known ones plus the custom formats once their map landed.
func (s customFormatSpec) keptFormats(
	written []string,
	custom customWrite,
	known func(string) bool,
) []string {
	var kept []string

	for _, name := range written {
		if known(name) {
			kept = append(kept, name)
		}
	}

	if slices.Contains(written, s.mapName) {
		kept = append(kept, custom.kept...)
	}

	slices.Sort(kept)

	return kept
}

// isEssence reports whether mime is a lowercase "type/subtype" without
// parameters.
func isEssence(mime string) bool {
	essence, _, err := blob.ParseMIME(mime)

	return err == nil && essence == mime
}

// isCustomKey reports whether a payload key names a "web " custom format.
func isCustomKey(key string) bool {
	return strings.HasPrefix(key, coreclip.CustomPrefix)
}

// normalizeWindowsCRLF turns every bare "\n" into "\r\n" and leaves existing
// "\r\n" pairs alone.
func normalizeWindowsCRLF(data []byte) []byte {
	if !bytes.Contains(data, []byte{'\n'}) {
		return data
	}

	out := make([]byte, 0, len(data)+bytes.Count(data, []byte{'\n'}))

	for i, b := range data {
		if b == '\n' && (i == 0 || data[i-1] != '\r') {
			out = append(out, '\r')
		}

		out = append(out, b)
	}

	return out
}
