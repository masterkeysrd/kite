package main

import (
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

type xmlProtocols struct {
	XMLName   xml.Name      `xml:"protocols"`
	Protocols []xmlProtocol `xml:"protocol"`
}

type xmlProtocol struct {
	XMLName    xml.Name       `xml:"protocol"`
	Name       string         `xml:"name,attr"`
	Interfaces []xmlInterface `xml:"interface"`
}

type xmlInterface struct {
	Name     string       `xml:"name,attr"`
	Version  int          `xml:"version,attr"`
	Requests []xmlMessage `xml:"request"`
	Events   []xmlMessage `xml:"event"`
}

type xmlMessage struct {
	Name  string   `xml:"name,attr"`
	Since int      `xml:"since,attr"`
	Type  string   `xml:"type,attr"`
	Args  []xmlArg `xml:"arg"`
}

type xmlArg struct {
	Name      string `xml:"name,attr"`
	Type      string `xml:"type,attr"`
	Interface string `xml:"interface,attr"`
	AllowNull bool   `xml:"allow-null,attr"`
}

func parseProtocolXML(pkgDir, specFile string) ([]xmlInterface, error) {
	path := filepath.Join(pkgDir, specFile)
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}

	var root xmlProtocols
	if err := xml.Unmarshal(raw, &root); err == nil && len(root.Protocols) > 0 {
		var out []xmlInterface
		for _, p := range root.Protocols {
			out = append(out, p.Interfaces...)
		}
		return out, nil
	}

	var single xmlProtocol
	if err := xml.Unmarshal(raw, &single); err != nil {
		return nil, fmt.Errorf("parse XML %s: %w", path, err)
	}
	if len(single.Interfaces) == 0 {
		return nil, fmt.Errorf("no <interface> elements found in %s", path)
	}
	return single.Interfaces, nil
}

// waylandSignature computes the exact wayland-scanner message signature string
// and corresponding type reference list (nil for non-object/untyped args).
func waylandSignature(msg xmlMessage, known map[string]bool) (sig string, types []string, err error) {
	var b strings.Builder
	if msg.Since > 1 {
		fmt.Fprintf(&b, "%d", msg.Since)
	}
	for _, arg := range msg.Args {
		switch arg.Type {
		case "int":
			b.WriteByte('i')
			types = append(types, "")
		case "uint":
			b.WriteByte('u')
			types = append(types, "")
		case "fixed":
			b.WriteByte('f')
			types = append(types, "")
		case "string":
			if arg.AllowNull {
				b.WriteByte('?')
			}
			b.WriteByte('s')
			types = append(types, "")
		case "array":
			b.WriteByte('a')
			types = append(types, "")
		case "fd":
			b.WriteByte('h')
			types = append(types, "")
		case "object":
			if arg.AllowNull {
				b.WriteByte('?')
			}
			b.WriteByte('o')
			if arg.Interface != "" && known[arg.Interface] {
				types = append(types, ifaceVarName(arg.Interface))
			} else {
				types = append(types, "")
			}
		case "new_id":
			if arg.Interface == "" {
				// Untyped new_id expands to "sun" (interface name, version, id) per wayland-scanner.
				b.WriteString("sun")
				types = append(types, "", "", "")
			} else {
				b.WriteByte('n')
				if known[arg.Interface] {
					types = append(types, ifaceVarName(arg.Interface))
				} else {
					types = append(types, "")
				}
			}
		default:
			return "", nil, fmt.Errorf("unknown Wayland arg type %q on %s.%s", arg.Type, msg.Name, arg.Name)
		}
	}
	return b.String(), types, nil
}

// ifaceVarName converts "wl_surface" -> "wlSurfaceIface", "zwp_text_input_v3" -> "zwpTextInputV3Iface".
func ifaceVarName(cName string) string {
	return snakeToLowerCamel(cName) + "Iface"
}

// opcodeConstName converts ("wl_surface", "attach") -> "wlSurfaceOpAttach".
func opcodeConstName(ifaceName, reqName string) string {
	return snakeToLowerCamel(ifaceName) + "Op" + snakeToUpperCamel(reqName)
}

func snakeToLowerCamel(s string) string {
	parts := strings.Split(s, "_")
	var b strings.Builder
	for i, part := range parts {
		if part == "" {
			continue
		}
		if i == 0 {
			b.WriteString(strings.ToLower(part))
			continue
		}
		runes := []rune(part)
		runes[0] = unicode.ToUpper(runes[0])
		b.WriteString(string(runes))
	}
	return b.String()
}

func snakeToUpperCamel(s string) string {
	parts := strings.Split(s, "_")
	var b strings.Builder
	for _, part := range parts {
		if part == "" {
			continue
		}
		runes := []rune(part)
		runes[0] = unicode.ToUpper(runes[0])
		b.WriteString(string(runes))
	}
	return b.String()
}
