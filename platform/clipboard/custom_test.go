package clipboard

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"testing"
)

func TestCustomFormatSpecSlotNames(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		spec customFormatSpec
		want []string
	}{
		{
			name: "windows",
			spec: windowsCustomFormats,
			want: []string{"Web Custom Format Map", "Web Custom Format0", "Web Custom Format99"},
		},
		{
			name: "darwin",
			spec: darwinCustomFormats,
			want: []string{
				"org.w3.web-custom-format.map",
				"org.w3.web-custom-format.type-0",
				"org.w3.web-custom-format.type-99",
			},
		},
		{
			name: "linux",
			spec: linuxCustomFormats,
			want: []string{
				`application/web;type="custom/formatmap"`,
				`application/web;type="custom/format0"`,
				`application/web;type="custom/format99"`,
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if tc.spec.mapName != tc.want[0] {
				t.Errorf("mapName = %q, want %q", tc.spec.mapName, tc.want[0])
			}

			if got := tc.spec.slotName(0); got != tc.want[1] {
				t.Errorf("slotName(0) = %q, want %q", got, tc.want[1])
			}

			last := tc.spec.slotName(maxCustomFormats - 1)
			if last != tc.want[2] {
				t.Errorf("slotName(99) = %q, want %q", last, tc.want[2])
			}

			index, ok := tc.spec.slotIndex(last)
			if !ok || index != maxCustomFormats-1 {
				t.Errorf("slotIndex(%q) = %d, %v", last, index, ok)
			}
		})
	}
}

func TestCustomFormatSpecSlotIndexRejects(t *testing.T) {
	t.Parallel()

	for _, spec := range []customFormatSpec{
		windowsCustomFormats,
		darwinCustomFormats,
		linuxCustomFormats,
	} {
		for _, name := range []string{
			"",
			"text/plain",
			spec.slotPrefix,
			spec.slotPrefix + spec.slotSuffix,
			spec.slotName(maxCustomFormats),
			spec.slotPrefix + "-1" + spec.slotSuffix,
			spec.slotPrefix + "01" + spec.slotSuffix,
			spec.slotPrefix + "x" + spec.slotSuffix,
			spec.slotPrefix + "1",
		} {
			if spec.slotSuffix == "" && name == spec.slotPrefix+"1" {
				continue
			}

			if index, ok := spec.slotIndex(name); ok {
				t.Errorf("slotIndex(%q) = %d, true; want rejected", name, index)
			}
		}
	}
}

func TestParseCustomMap(t *testing.T) {
	t.Parallel()

	spec := darwinCustomFormats
	valid := fmt.Sprintf(
		`{"text/x-b":%q,"application/json":%q}`,
		spec.slotName(1),
		spec.slotName(0),
	)

	tests := []struct {
		name string
		raw  string
		want []customEntry
	}{
		{
			name: "valid sorted by mime",
			raw:  valid,
			want: []customEntry{
				{mime: "application/json", slot: spec.slotName(0)},
				{mime: "text/x-b", slot: spec.slotName(1)},
			},
		},
		{name: "trailing NUL", raw: valid + "\x00", want: []customEntry{
			{mime: "application/json", slot: spec.slotName(0)},
			{mime: "text/x-b", slot: spec.slotName(1)},
		}},
		{name: "malformed JSON", raw: `{"text/x-a":`},
		{name: "not an object", raw: `["text/x-a"]`},
		{name: "non-string value", raw: `{"text/x-a":1}`},
		{name: "empty", raw: ""},
		{name: "invalid mime key", raw: `{"nope":"` + spec.slotName(0) + `"}`},
		{name: "mime with parameters", raw: `{"text/x-a;q=1":"` + spec.slotName(0) + `"}`},
		{name: "uppercase mime", raw: `{"TEXT/X-A":"` + spec.slotName(0) + `"}`},
		{name: "foreign slot", raw: `{"text/x-a":"public.png"}`},
		{name: "slot out of range", raw: `{"text/x-a":"` + spec.slotName(100) + `"}`},
		{
			name: "shared slot keeps one",
			raw: `{"text/x-a":"` + spec.slotName(2) + `","text/x-b":"` +
				spec.slotName(2) + `"}`,
			want: nil,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := spec.parseMap([]byte(tc.raw))
			if tc.name == "shared slot keeps one" {
				if len(got) != 1 {
					t.Fatalf("parseMap = %v, want one entry", got)
				}

				return
			}

			if !slices.Equal(got, tc.want) {
				t.Fatalf("parseMap = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestParseCustomMapRejectsOversizedInput(t *testing.T) {
	t.Parallel()

	raw := bytes.Repeat([]byte(" "), maxCustomMapSize+1)

	if got := windowsCustomFormats.parseMap(raw); got != nil {
		t.Fatalf("parseMap = %v, want nil", got)
	}
}

func TestBuildCustomWriteRoundTrip(t *testing.T) {
	t.Parallel()

	for _, spec := range []customFormatSpec{
		windowsCustomFormats,
		darwinCustomFormats,
		linuxCustomFormats,
	} {
		item := payloads{
			"text/plain":               []byte("plain"),
			"web application/json":     []byte(`{"a":1}`),
			"web text/x-bad;charset=a": []byte("dropped"),
			"web not-a-mime":           []byte("dropped"),
			"web text/x-other":         []byte("other"),
		}

		out := spec.buildWrite(item)

		wantKept := []string{"web application/json", "web text/x-other"}
		if !slices.Equal(out.kept, wantKept) {
			t.Fatalf("kept = %v, want %v", out.kept, wantKept)
		}

		entries := spec.parseMap(out.mapData)
		if len(entries) != 2 {
			t.Fatalf("parseMap(%s) = %v", out.mapData, entries)
		}

		for _, entry := range entries {
			data := out.slots[entry.slot]
			if !bytes.Equal(data, item["web "+entry.mime]) {
				t.Errorf("slot %q = %q, want payload of %s", entry.slot, data, entry.mime)
			}
		}
	}
}

func TestBuildCustomWriteCapsFormats(t *testing.T) {
	t.Parallel()

	item := payloads{}
	for i := range maxCustomFormats + 20 {
		item[fmt.Sprintf("web text/x-%03d", i)] = []byte{byte(i)}
	}

	out := linuxCustomFormats.buildWrite(item)
	if len(out.kept) != maxCustomFormats || len(out.slots) != maxCustomFormats {
		t.Fatalf("kept %d formats and %d slots, want %d", len(out.kept), len(out.slots),
			maxCustomFormats)
	}

	var mapping map[string]string
	if err := json.Unmarshal(out.mapData, &mapping); err != nil {
		t.Fatal(err)
	}

	if _, ok := mapping["text/x-099"]; !ok {
		t.Error("lowest MIME types were not kept")
	}

	if _, ok := mapping["text/x-100"]; ok {
		t.Error("excess format was kept")
	}
}

func TestBuildCustomWriteWithoutCustomFormats(t *testing.T) {
	t.Parallel()

	out := windowsCustomFormats.buildWrite(payloads{"text/plain": []byte("a")})
	if out.mapData != nil || out.slots != nil || out.kept != nil {
		t.Fatalf("buildWrite = %+v, want empty", out)
	}
}

func TestCustomWritePayloadsAndKeptFormats(t *testing.T) {
	t.Parallel()

	spec := darwinCustomFormats
	known := func(mime string) bool { return mime == "text/plain" }
	item := payloads{
		"text/plain":     []byte("a"),
		"image/jpeg":     []byte("dropped"),
		"web text/x-one": []byte("one"),
	}

	custom := spec.buildWrite(item)
	out := spec.writePayloads(item, custom, known)

	wantNames := []string{spec.mapName, spec.slotName(0), "text/plain"}
	if got := out.formats(); !slices.Equal(got, wantNames) {
		t.Fatalf("writePayloads names = %v, want %v", got, wantNames)
	}

	if string(out[spec.slotName(0)]) != "one" {
		t.Fatalf("slot payload = %q", out[spec.slotName(0)])
	}

	kept := spec.keptFormats(out.formats(), custom, known)
	if want := []string{"text/plain", "web text/x-one"}; !slices.Equal(kept, want) {
		t.Fatalf("keptFormats = %v, want %v", kept, want)
	}

	withoutMap := spec.keptFormats([]string{"text/plain", spec.slotName(0)}, custom, known)
	if want := []string{"text/plain"}; !slices.Equal(withoutMap, want) {
		t.Fatalf("keptFormats without the map = %v, want %v", withoutMap, want)
	}

	plain := spec.writePayloads(item, spec.buildWrite(payloads{"text/plain": nil}), known)
	if len(plain) != 1 {
		t.Fatalf("writePayloads without custom formats = %v", plain.formats())
	}
}

func TestCustomFormatSpecIsName(t *testing.T) {
	t.Parallel()

	for _, spec := range []customFormatSpec{
		windowsCustomFormats,
		darwinCustomFormats,
		linuxCustomFormats,
	} {
		for _, name := range []string{spec.mapName, spec.slotName(0), spec.slotName(99)} {
			if !spec.isName(name) {
				t.Errorf("isName(%q) = false", name)
			}
		}

		for _, name := range []string{"text/plain", spec.slotName(100), ""} {
			if spec.isName(name) {
				t.Errorf("isName(%q) = true", name)
			}
		}
	}
}

func TestSlotFor(t *testing.T) {
	t.Parallel()

	entries := []customEntry{{mime: "text/x-a", slot: "s0"}}

	if slot, ok := slotFor(entries, "text/x-a"); !ok || slot != "s0" {
		t.Errorf("slotFor = %q, %v", slot, ok)
	}

	if _, ok := slotFor(entries, "text/x-b"); ok {
		t.Error("slotFor found a missing MIME type")
	}
}

func TestNormalizeWindowsCRLF(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "empty", in: "", want: ""},
		{name: "no newline", in: "abc", want: "abc"},
		{name: "bare LF", in: "a\nb\n", want: "a\r\nb\r\n"},
		{name: "existing CRLF", in: "a\r\nb", want: "a\r\nb"},
		{name: "mixed", in: "a\r\nb\nc", want: "a\r\nb\r\nc"},
		{name: "leading LF", in: "\na", want: "\r\na"},
		{name: "double LF", in: "\n\n", want: "\r\n\r\n"},
		{name: "lone CR", in: "a\rb", want: "a\rb"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := normalizeWindowsCRLF([]byte(tc.in))
			if string(got) != tc.want {
				t.Fatalf("normalizeWindowsCRLF(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestIsCustomKey(t *testing.T) {
	t.Parallel()

	if !isCustomKey("web text/x-a") || isCustomKey("text/plain") {
		t.Fatal("isCustomKey mismatch")
	}
}
