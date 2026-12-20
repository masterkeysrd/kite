package clipboard

import (
	"bytes"
	"slices"
	"testing"
)

func TestLinuxMIMEOfTarget(t *testing.T) {
	t.Parallel()

	tests := []struct {
		target string
		mime   string
		ok     bool
	}{
		{target: "text/plain;charset=utf-8", mime: "text/plain", ok: true},
		{target: "UTF8_STRING", mime: "text/plain", ok: true},
		{target: "STRING", mime: "text/plain", ok: true},
		{target: "TEXT", mime: "text/plain", ok: true},
		{target: "text/plain", mime: "text/plain", ok: true},
		{target: "text/html", mime: "text/html", ok: true},
		{target: "image/png", mime: "image/png", ok: true},
		{target: "image/svg+xml", mime: "image/svg+xml", ok: true},
		{target: "text/uri-list", mime: "text/uri-list", ok: true},
		{target: "image/jpeg"},
		{target: "TARGETS"},
		{target: ""},
	}
	for _, tc := range tests {
		mime, ok := linuxMIMEOfTarget(tc.target)
		if mime != tc.mime || ok != tc.ok {
			t.Errorf("linuxMIMEOfTarget(%q) = %q, %v; want %q, %v",
				tc.target, mime, ok, tc.mime, tc.ok)
		}
	}
}

func TestParseLinuxTargets(t *testing.T) {
	t.Parallel()

	got := parseLinuxTargets("TARGETS\n  text/plain \n\nimage/png\r\n")
	want := []string{"TARGETS", "text/plain", "image/png"}

	if !slices.Equal(got, want) {
		t.Fatalf("parseLinuxTargets = %v, want %v", got, want)
	}

	if got := parseLinuxTargets(""); got != nil {
		t.Fatalf("parseLinuxTargets(empty) = %v, want nil", got)
	}
}

func TestLinuxTargetsOfMIME(t *testing.T) {
	t.Parallel()

	want := []string{"text/plain;charset=utf-8", "UTF8_STRING", "text/plain"}
	if got := linuxTargetsOfMIME("text/plain"); !slices.Equal(got, want) {
		t.Errorf("text/plain targets = %v, want %v", got, want)
	}

	if got := linuxTargetsOfMIME("image/svg+xml"); !slices.Equal(got, []string{"image/svg+xml"}) {
		t.Errorf("svg targets = %v", got)
	}

	if got := linuxTargetsOfMIME("image/jpeg"); got != nil {
		t.Errorf("unknown MIME targets = %v, want none", got)
	}

	read := linuxReadTargets("text/plain")
	if !slices.Contains(read, "STRING") || !slices.Contains(read, "UTF8_STRING") {
		t.Errorf("read targets = %v", read)
	}

	if slices.Contains(linuxTargetsOfMIME("text/plain"), "STRING") {
		t.Error("legacy STRING target is advertised")
	}
}

func TestLinuxFormatsOfTargets(t *testing.T) {
	t.Parallel()

	slot0 := linuxCustomFormats.slotName(0)
	formats, hasMap, slots := linuxFormatsOfTargets([]string{
		"TARGETS", "TIMESTAMP", "MULTIPLE", "UTF8_STRING", "text/plain", "text/html",
		"image/svg+xml", "image/tiff", linuxCustomFormats.mapName, slot0,
		linuxCustomFormats.slotName(maxCustomFormats),
	})

	if want := []string{"text/plain", "text/html", "image/svg+xml"}; !slices.Equal(formats, want) {
		t.Errorf("formats = %v, want %v", formats, want)
	}

	if !hasMap || !slices.Equal(slots, []string{slot0}) {
		t.Errorf("hasMap = %v, slots = %v", hasMap, slots)
	}

	entries := []customEntry{
		{mime: "application/json", slot: slot0},
		{mime: "text/x-missing", slot: linuxCustomFormats.slotName(1)},
	}

	got := linuxCustomFormatsOf(entries, slots)
	if !slices.Equal(got, []string{"web application/json"}) {
		t.Errorf("custom formats = %v", got)
	}
}

func TestNewSelectionItem(t *testing.T) {
	t.Parallel()

	item := payloads{
		"text/plain":           []byte("plain"),
		"text/html":            []byte("<b>x</b>"),
		"image/png":            {1, 2},
		"image/svg+xml":        []byte("<svg/>"),
		"image/jpeg":           []byte("dropped"),
		"web application/json": []byte(`{}`),
	}

	selection := newSelectionItem(item)

	wantKept := []string{
		"image/png", "image/svg+xml", "text/html", "text/plain", "web application/json",
	}
	if !slices.Equal(selection.kept, wantKept) {
		t.Fatalf("kept = %v, want %v", selection.kept, wantKept)
	}

	for _, target := range []string{
		"text/plain;charset=utf-8", "UTF8_STRING", "text/plain", "text/html", "image/png",
		"image/svg+xml", linuxCustomFormats.mapName, linuxCustomFormats.slotName(0),
	} {
		if _, ok := selection.lookup(target); !ok {
			t.Errorf("target %q is not served", target)
		}
	}

	if _, ok := selection.lookup("image/jpeg"); ok {
		t.Error("unknown MIME type is served")
	}

	if data, _ := selection.lookup("UTF8_STRING"); string(data) != "plain" {
		t.Errorf("UTF8_STRING = %q", data)
	}

	content := selection.content()
	for _, mime := range wantKept {
		if !bytes.Equal(content[mime], item[mime]) {
			t.Errorf("content[%q] = %q, want %q", mime, content[mime], item[mime])
		}
	}
}

func TestNewSelectionItemWithoutSupportedFormats(t *testing.T) {
	t.Parallel()

	selection := newSelectionItem(payloads{"image/jpeg": {1}})
	if len(selection.targets) != 0 || len(selection.kept) != 0 {
		t.Fatalf("selection = %+v, want empty", selection)
	}
}
