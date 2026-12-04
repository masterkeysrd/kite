package win32

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf16"
)

func EncodeUTF16LE(s string) []byte {
	units := utf16.Encode([]rune(s))
	data := make([]byte, 2*(len(units)+1))
	for i, unit := range units {
		binary.LittleEndian.PutUint16(data[2*i:], unit)
	}
	return data
}

func DecodeUTF16LE(data []byte) string {
	var units []uint16
	for len(data) >= 2 {
		unit := binary.LittleEndian.Uint16(data)
		if unit == 0 {
			break
		}
		units = append(units, unit)
		data = data[2:]
	}
	return string(utf16.Decode(units))
}

const (
	fragmentStart = "<!--StartFragment-->"
	fragmentEnd   = "<!--EndFragment-->"
	cfHTMLHeader  = "Version:0.9\r\nStartHTML:%010d\r\nEndHTML:%010d\r\nStartFragment:%010d\r\nEndFragment:%010d\r\n"
)

func EncodeCFHTML(fragment string) []byte {
	const prefix = "<html><body>" + fragmentStart
	const suffix = fragmentEnd + "</body></html>"

	startHTML := len(fmt.Sprintf(cfHTMLHeader, 0, 0, 0, 0))
	start := startHTML + len(prefix)
	end := start + len(fragment)
	header := fmt.Sprintf(cfHTMLHeader, startHTML, end+len(suffix), start, end)
	return []byte(header + prefix + fragment + suffix + "\x00")
}

func DecodeCFHTML(raw []byte) string {
	start, end := -1, -1
	for line := range bytes.Lines(raw) {
		key, value, ok := bytes.Cut(line, []byte(":"))
		if !ok || bytes.ContainsRune(key, '<') {
			break
		}
		n, err := strconv.Atoi(string(bytes.TrimSpace(value)))
		if err != nil {
			continue
		}
		switch string(key) {
		case "StartFragment":
			start = n
		case "EndFragment":
			end = n
		}
		if start >= 0 && end >= start && end <= len(raw) {
			return string(raw[start:end])
		}
	}

	_, body, found := bytes.Cut(raw, []byte(fragmentStart))
	if found {
		fragment, _, closed := bytes.Cut(body, []byte(fragmentEnd))
		if closed {
			return string(fragment)
		}
	}
	return ""
}

func DecodeHDrop(raw []byte) []string {
	const headerSize = 20
	if len(raw) < headerSize || binary.LittleEndian.Uint32(raw[16:]) == 0 {
		return nil
	}
	offset := binary.LittleEndian.Uint32(raw)
	if offset < headerSize || uint64(offset) > uint64(len(raw)) {
		return nil
	}

	var uris []string
	paths := raw[offset:]
	for i := 0; i+1 < len(paths); i += 2 {
		if binary.LittleEndian.Uint16(paths[i:]) != 0 {
			continue
		}
		if i == 0 {
			break
		}
		path := strings.ReplaceAll(DecodeUTF16LE(paths[:i]), `\`, "/")
		u := url.URL{Scheme: "file"}
		if unc, ok := strings.CutPrefix(path, "//"); ok {
			host, rest, _ := strings.Cut(unc, "/")
			u.Host = host
			u.Path = "/" + rest
		} else {
			u.Path = "/" + path
		}
		uris = append(uris, u.String())
		paths = paths[i+2:]
		i = -2
	}
	return uris
}
