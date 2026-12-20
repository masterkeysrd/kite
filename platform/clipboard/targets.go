package clipboard

import (
	"slices"
	"strings"

	coreclip "github.com/masterkeysrd/kite/core/clipboard"
)

// linuxTextTargets are the targets that carry text/plain, in the order they
// are advertised and tried.
var linuxTextTargets = []string{
	"text/plain;charset=utf-8",
	"UTF8_STRING",
	"text/plain",
}

// linuxLegacyTextTargets are read as text/plain but never advertised.
var linuxLegacyTextTargets = []string{"STRING", "TEXT"}

// linuxWellKnown lists the MIME types read from and written to X11 and
// Wayland selections, other than text/plain and the custom formats.
var linuxWellKnown = []string{
	"text/html",
	"image/png",
	"image/svg+xml",
	"text/uri-list",
}

// parseLinuxTargets splits the output of a clipboard tool that lists targets,
// one per line.
func parseLinuxTargets(raw string) []string {
	var out []string

	for line := range strings.SplitSeq(raw, "\n") {
		if target := strings.TrimSpace(line); target != "" {
			out = append(out, target)
		}
	}

	return out
}

// linuxMIMEOfTarget maps a selection target to the MIME type it carries.
func linuxMIMEOfTarget(target string) (string, bool) {
	if slices.Contains(linuxTextTargets, target) ||
		slices.Contains(linuxLegacyTextTargets, target) {
		return "text/plain", true
	}

	if slices.Contains(linuxWellKnown, target) {
		return target, true
	}

	return "", false
}

// isWellKnownLinux reports whether mime is written as a selection target.
func isWellKnownLinux(mime string) bool {
	return mime == "text/plain" || slices.Contains(linuxWellKnown, mime)
}

// linuxTargetsOfMIME returns the selection targets that carry a well-known
// MIME type, preferred first.
func linuxTargetsOfMIME(mime string) []string {
	if mime == "text/plain" {
		return slices.Clone(linuxTextTargets)
	}

	if slices.Contains(linuxWellKnown, mime) {
		return []string{mime}
	}

	return nil
}

// linuxReadTargets returns the targets to try when reading a well-known MIME
// type from an external selection owner.
func linuxReadTargets(mime string) []string {
	targets := linuxTargetsOfMIME(mime)
	if mime == "text/plain" {
		targets = append(targets, linuxLegacyTextTargets...)
	}

	return targets
}

// linuxFormatsOfTargets turns a TARGETS list into well-known MIME types. It
// reports whether the custom format map is offered and which slot targets
// exist. Unknown and housekeeping targets are dropped.
func linuxFormatsOfTargets(targets []string) (formats []string, hasMap bool, slots []string) {
	for _, target := range targets {
		if target == linuxCustomFormats.mapName {
			hasMap = true

			continue
		}

		if linuxCustomFormats.isName(target) {
			slots = append(slots, target)

			continue
		}

		if mime, ok := linuxMIMEOfTarget(target); ok {
			formats = append(formats, mime)
		}
	}

	return dedupeStrings(formats), hasMap, slots
}

// linuxCustomFormatsOf returns the "web " formats that a decoded format map
// and the offered slot targets describe.
func linuxCustomFormatsOf(entries []customEntry, slots []string) []string {
	var formats []string

	for _, entry := range entries {
		if slices.Contains(slots, entry.slot) {
			formats = append(formats, coreclip.CustomType(entry.mime))
		}
	}

	return formats
}

// selectionItem is the multi-format content an owner serves: every target it
// advertises with its payload.
type selectionItem struct {
	// targets lists the advertised targets in a stable order.
	targets []string
	// data holds the payload of each target.
	data map[string][]byte
	// kept lists the formats of the written item that the selection carries.
	kept []string
}

// newSelectionItem builds the selection content of a written item: the
// well-known formats under each of their targets and the custom formats
// through the format map and its slots. Other MIME types are dropped.
func newSelectionItem(item payloads) selectionItem {
	out := selectionItem{data: make(map[string][]byte)}

	for _, mime := range item.formats() {
		for _, target := range linuxTargetsOfMIME(mime) {
			out.targets = append(out.targets, target)
			out.data[target] = item[mime]
		}

		if isWellKnownLinux(mime) {
			out.kept = append(out.kept, mime)
		}
	}

	custom := linuxCustomFormats.buildWrite(item)
	if custom.mapData == nil {
		return out
	}

	out.targets = append(out.targets, linuxCustomFormats.mapName)
	out.data[linuxCustomFormats.mapName] = custom.mapData

	for slot, data := range custom.slots {
		out.targets = append(out.targets, slot)
		out.data[slot] = data
	}

	out.kept = append(out.kept, custom.kept...)
	slices.Sort(out.kept)

	return out
}

// content returns what the selection holds, keyed by MIME type, with custom
// formats under their "web " type string.
func (s selectionItem) content() payloads {
	out := make(payloads)

	for _, mime := range s.kept {
		if custom, ok := coreclip.ParseCustomType(mime); ok {
			out[mime] = s.customData(custom)

			continue
		}

		for _, target := range linuxTargetsOfMIME(mime) {
			out[mime] = s.data[target]

			break
		}
	}

	return out
}

// customData returns the payload of a custom MIME type through the map.
func (s selectionItem) customData(mime string) []byte {
	entries := linuxCustomFormats.parseMap(s.data[linuxCustomFormats.mapName])

	slot, ok := slotFor(entries, mime)
	if !ok {
		return nil
	}

	return s.data[slot]
}

// lookup returns the payload served for a target.
func (s selectionItem) lookup(target string) ([]byte, bool) {
	data, ok := s.data[target]

	return data, ok
}
