package abi

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// DefaultHeaderDirs lists the standard Vulkan header locations checked when VK_HEADER_DIR
// is unset.
var DefaultHeaderDirs = []string{
	"/opt/homebrew/include/vulkan",
	"/usr/local/include/vulkan",
	"/usr/include/vulkan",
}

// FindHeaderDir locates a directory containing vulkan_core.h. VK_HEADER_DIR wins when set;
// otherwise DefaultHeaderDirs are probed in order.
func FindHeaderDir() (string, bool) {
	if env := os.Getenv("VK_HEADER_DIR"); env != "" {
		if _, err := os.Stat(filepath.Join(env, "vulkan_core.h")); err == nil {
			return env, true
		}
		return "", false
	}
	for _, dir := range DefaultHeaderDirs {
		if _, err := os.Stat(filepath.Join(dir, "vulkan_core.h")); err == nil {
			return dir, true
		}
	}
	return "", false
}

// Headers holds the parsed declarations read from vulkan_core.h.
type Headers struct {
	headerPath    string
	src           string
	handles       map[string]bool
	structBodies  map[string]string
	uint32Aliases map[string]bool
	uint64Aliases map[string]bool
	orderedNames  []string
	prototypes    map[string]prototype
}

type param struct {
	cType string
	name  string
}

type prototype struct {
	ret    string
	params []param
}

type fieldDecl struct {
	name  string
	arr   string
	cType string
}

type resolvedConst struct {
	value  int64
	uvalue uint64
	isU64  bool
	goType string
}

var (
	reBlockComment = regexp.MustCompile(`(?s)/\*.*?\*/`)
	reLineComment  = regexp.MustCompile(`//[^\n]*`)
	reHandle       = regexp.MustCompile(`VK_DEFINE(?:_NON_DISPATCHABLE)?_HANDLE\s*\(\s*(Vk\w+)\s*\)`)
	reUint32Alias  = regexp.MustCompile(`typedef\s+VkFlags\s+(Vk\w+);`)
	reUint64Alias  = regexp.MustCompile(`typedef\s+VkFlags64\s+(Vk\w+);`)
	reStructStart  = regexp.MustCompile(`typedef\s+struct\s+(Vk\w+)\s*\{`)
	reStructEnd    = regexp.MustCompile(`^\s*(Vk\w+)\s*;`)
	reWhitespace   = regexp.MustCompile(`\s+`)
	reField        = regexp.MustCompile(`^(.*?)(\w+)\s*((?:\s*\[[^\]]*\])*)$`)
	reBrackets     = regexp.MustCompile(`\[[^\]]*\]`)
	reConstWord    = regexp.MustCompile(`\bconst\b`)
	reVkIdent      = regexp.MustCompile(`\bVk\w+\b`)
	reEnumBlock    = regexp.MustCompile(`(?s)typedef\s+enum\s+\w*\s*\{([^{}]*)\}\s*(\w+)\s*;`)
	reEnumAssign   = regexp.MustCompile(`^(VK_\w+)\s*=\s*(.+)$`)
	reEnumIdent    = regexp.MustCompile(`^(VK_\w+)$`)
	reMakeVersion  = regexp.MustCompile(`VK_MAKE_API_VERSION\s*\(\s*(\d+)\s*,\s*(\d+)\s*,\s*(\d+)\s*,\s*(\d+)\s*\)`)
	reProto        = regexp.MustCompile(`(?s)VKAPI_ATTR\s+([\w ]+?)\s+VKAPI_CALL\s+(vk\w+)\s*\(([^)]*)\)\s*;`)
	reParam        = regexp.MustCompile(`^(.*?)(\w+)\s*(\[[^\]]*\])?$`)
)

// Load parses vulkan_core.h (and vulkan.h when present) from headerDir.
func Load(headerDir string) (*Headers, error) {
	headerPath := filepath.Join(headerDir, "vulkan_core.h")
	raw, err := os.ReadFile(headerPath)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", headerPath, err)
	}
	src := stripComments(string(raw))

	handleSrc := src
	if extra, err := os.ReadFile(filepath.Join(headerDir, "vulkan.h")); err == nil {
		handleSrc = stripComments(string(extra)) + "\n" + src
	}
	handles := make(map[string]bool)
	for _, m := range reHandle.FindAllStringSubmatch(handleSrc, -1) {
		handles[m[1]] = true
	}
	if len(handles) == 0 {
		return nil, fmt.Errorf("no handles found in %s: check the Vulkan headers", headerPath)
	}

	uint32Aliases := make(map[string]bool)
	for _, m := range reUint32Alias.FindAllStringSubmatch(src, -1) {
		uint32Aliases[m[1]] = true
	}
	uint64Aliases := make(map[string]bool)
	for _, m := range reUint64Alias.FindAllStringSubmatch(src, -1) {
		uint64Aliases[m[1]] = true
	}

	structBodies := parseStructBodies(src)
	protos, err := parsePrototypes(src)
	if err != nil {
		return nil, err
	}

	h := &Headers{
		headerPath:    headerPath,
		src:           src,
		handles:       handles,
		structBodies:  structBodies,
		uint32Aliases: uint32Aliases,
		uint64Aliases: uint64Aliases,
		prototypes:    protos,
	}
	h.orderedNames, err = h.orderStructs(structsList)
	if err != nil {
		return nil, err
	}
	return h, nil
}

func stripComments(s string) string {
	s = reBlockComment.ReplaceAllString(s, " ")
	return reLineComment.ReplaceAllString(s, " ")
}

func parseStructBodies(src string) map[string]string {
	bodies := make(map[string]string)
	pos := 0
	for pos < len(src) {
		loc := reStructStart.FindStringSubmatchIndex(src[pos:])
		if loc == nil {
			break
		}
		name := src[pos+loc[2] : pos+loc[3]]
		bodyStart := pos + loc[1]
		depth := 1
		i := bodyStart
		for i < len(src) && depth > 0 {
			switch src[i] {
			case '{':
				depth++
			case '}':
				depth--
			}
			i++
		}
		if depth != 0 {
			break
		}
		body := src[bodyStart : i-1]
		if end := reStructEnd.FindStringSubmatch(src[i:]); end != nil && end[1] == name {
			bodies[name] = body
		}
		pos = i
	}
	return bodies
}

func parsePrototypes(src string) (map[string]prototype, error) {
	protos := make(map[string]prototype)
	for _, m := range reProto.FindAllStringSubmatch(src, -1) {
		ret := strings.TrimSpace(m[1])
		name := m[2]
		rawParams := strings.TrimSpace(m[3])
		if rawParams == "" || rawParams == "void" {
			protos[name] = prototype{ret: ret}
			continue
		}
		parts := strings.Split(rawParams, ",")
		parsed := make([]param, 0, len(parts))
		for _, part := range parts {
			part = strings.TrimSpace(reWhitespace.ReplaceAllString(part, " "))
			pm := reParam.FindStringSubmatch(part)
			if pm == nil {
				return nil, fmt.Errorf("cannot parse parameter %q of %s", part, name)
			}
			ctype := strings.TrimSpace(pm[1])
			if pm[3] != "" {
				// An array parameter decays to a pointer across the C ABI.
				ctype += "*"
			}
			parsed = append(parsed, param{cType: ctype, name: pm[2]})
		}
		protos[name] = prototype{ret: ret, params: parsed}
	}
	return protos, nil
}

func splitFields(body string) []string {
	var fields []string
	var cur strings.Builder
	depth := 0
	for i := 0; i < len(body); i++ {
		ch := body[i]
		switch ch {
		case '{':
			depth++
			cur.WriteByte(ch)
		case '}':
			depth--
			cur.WriteByte(ch)
		case ';':
			if depth == 0 {
				if s := strings.TrimSpace(cur.String()); s != "" {
					fields = append(fields, s)
				}
				cur.Reset()
			} else {
				cur.WriteByte(ch)
			}
		default:
			cur.WriteByte(ch)
		}
	}
	return fields
}

func parseField(decl string) (fieldDecl, error) {
	decl = strings.TrimSpace(reWhitespace.ReplaceAllString(strings.ReplaceAll(decl, "struct ", " "), " "))
	m := reField.FindStringSubmatch(decl)
	if m == nil {
		return fieldDecl{}, fmt.Errorf("cannot parse struct field %q", decl)
	}
	ctype := strings.TrimSpace(m[1])
	name := strings.Trim(m[2], "*")
	arr := strings.ReplaceAll(strings.Join(reBrackets.FindAllString(m[3], -1), ""), " ", "")
	for macro, dim := range arrayDefines {
		arr = strings.ReplaceAll(arr, "["+macro+"]", fmt.Sprintf("[%d]", dim))
	}
	return fieldDecl{name: name, arr: arr, cType: ctype}, nil
}

func (h *Headers) orderStructs(names []string) ([]string, error) {
	var out []string
	seen := make(map[string]bool)

	var visit func(n string) error
	visit = func(n string) error {
		if seen[n] {
			return nil
		}
		if _, isUnion := unionBodies[n]; isUnion {
			seen[n] = true
			out = append(out, n)
			return nil
		}
		body, ok := h.structBodies[n]
		if !ok {
			return nil
		}
		seen[n] = true
		for _, decl := range splitFields(body) {
			f, err := parseField(decl)
			if err != nil {
				return fmt.Errorf("%s: %w", n, err)
			}
			for _, dep := range reVkIdent.FindAllString(f.cType, -1) {
				if err := visit(dep); err != nil {
					return err
				}
			}
		}
		out = append(out, n)
		return nil
	}

	for _, n := range names {
		if err := visit(n); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (h *Headers) fieldGoType(ctype, arr string) (string, error) {
	base := reConstWord.ReplaceAllString(ctype, " ")
	pointer := strings.Contains(base, "*")
	base = strings.TrimSpace(reWhitespace.ReplaceAllString(strings.ReplaceAll(base, "*", " "), " "))
	if pointer || base == "void" {
		// Handles and pointers are opaque: only width and alignment matter.
		return arr + "uintptr", nil
	}
	var goT string
	switch {
	case scalarTypes[base] != "":
		goT = scalarTypes[base]
	case base == "char":
		goT = "byte"
	case typeAliases[base] != "":
		goT = typeAliases[base]
	case h.handles[base]:
		goT = "uintptr"
	case h.uint32Aliases[base] || strings.HasSuffix(base, "Flags"):
		goT = "uint32"
	case h.uint64Aliases[base]:
		goT = "uint64"
	case h.structBodies[base] != "" || unionBodies[base] != "":
		goT = goStructName(base)
	case strings.HasPrefix(base, "Vk"):
		// Remaining Vk* names are enumerants: always 4 bytes in the C ABI.
		goT = "uint32"
	default:
		return "", fmt.Errorf("unmapped C type %q in %q", base, ctype)
	}
	return arr + goT, nil
}

func (h *Headers) apiGoType(ctype string) (string, error) {
	ctype = reConstWord.ReplaceAllString(ctype, " ")
	ctype = strings.TrimSpace(reWhitespace.ReplaceAllString(ctype, " "))
	trimmed := strings.TrimRight(ctype, "*")
	stars := len(ctype) - len(trimmed)
	base := strings.TrimSpace(trimmed)
	if stars > 0 {
		switch {
		case base == "void":
			if stars >= 2 {
				return "*unsafe.Pointer", nil
			}
			return "uintptr", nil
		case base == "char":
			return "*byte", nil
		case h.handles[base]:
			return "*uintptr", nil
		case h.structBodies[base] != "" && structSet[base]:
			return "*" + goStructName(base), nil
		case h.structBodies[base] != "" || unionBodies[base] != "":
			return "uintptr", nil
		case scalarTypes[base] != "":
			return "*" + scalarTypes[base], nil
		case typeAliases[base] != "":
			return "*" + typeAliases[base], nil
		case strings.HasPrefix(base, "Vk"):
			return "*uint32", nil
		default:
			return "", fmt.Errorf("unmapped parameter type %q", ctype)
		}
	}
	switch {
	case h.handles[base] || base == "void":
		return "uintptr", nil
	case scalarTypes[base] != "":
		return scalarTypes[base], nil
	case typeAliases[base] != "":
		return typeAliases[base], nil
	case strings.HasPrefix(base, "Vk"):
		return "uint32", nil
	default:
		return "", fmt.Errorf("unmapped parameter type %q", ctype)
	}
}

type enumEntry struct {
	value    uint64
	enumType string
}

func (h *Headers) allEnumValues() (map[string]enumEntry, error) {
	table := make(map[string]enumEntry)
	for _, m := range reEnumBlock.FindAllStringSubmatch(h.src, -1) {
		body, enumType := m[1], m[2]
		var auto uint64
		values := make(map[string]uint64)
		for entry := range strings.SplitSeq(body, ",") {
			entry = strings.TrimSpace(entry)
			if entry == "" {
				continue
			}
			if mm := reEnumAssign.FindStringSubmatch(entry); mm != nil {
				name, raw := mm[1], strings.TrimSpace(mm[2])
				if reEnumIdent.MatchString(raw) {
					v, ok := values[raw]
					if !ok {
						continue // alias to an enumerant declared in another block
					}
					values[name] = v
					auto = v + 1
					continue
				}
				v, err := evalCLiteral(raw)
				if err != nil {
					return nil, fmt.Errorf("enum %s.%s = %q: %w", enumType, name, raw, err)
				}
				values[name] = v
				auto = v + 1
			} else if mm := reEnumIdent.FindStringSubmatch(entry); mm != nil {
				values[mm[1]] = auto
				auto++
			}
		}
		for name, v := range values {
			if _, exists := table[name]; !exists {
				table[name] = enumEntry{value: v, enumType: enumType}
			}
		}
	}
	return table, nil
}

func (h *Headers) macroValue(name string) (uint64, error) {
	re := regexp.MustCompile(`#define\s+` + regexp.QuoteMeta(name) + `\s+([^\n]*)`)
	m := re.FindStringSubmatch(h.src)
	if m == nil {
		return 0, fmt.Errorf("macro %s not found", name)
	}
	raw := strings.TrimSpace(m[1])
	if strings.HasPrefix(name, "VK_API_VERSION") {
		mm := reMakeVersion.FindStringSubmatch(raw)
		if mm == nil {
			return 0, fmt.Errorf("cannot parse %s = %q", name, raw)
		}
		var parts [4]uint64
		for i := range parts {
			v, err := strconv.ParseUint(mm[i+1], 10, 32)
			if err != nil {
				return 0, err
			}
			parts[i] = v
		}
		return (parts[0] << 29) | (parts[1] << 22) | (parts[2] << 12) | parts[3], nil
	}
	return evalCLiteral(raw)
}

func (h *Headers) resolveConstants() (map[string]resolvedConst, error) {
	enums, err := h.allEnumValues()
	if err != nil {
		return nil, err
	}
	resolved := make(map[string]resolvedConst, len(useConstants))
	var missing []string
	for _, name := range useConstants {
		if e, ok := enums[name]; ok {
			if e.enumType == "VkResult" {
				resolved[name] = resolvedConst{value: int64(int32(e.value)), goType: "vkResult"}
			} else {
				resolved[name] = resolvedConst{uvalue: e.value, goType: "uint32"}
			}
			continue
		}
		v, err := h.macroValue(name)
		if err != nil {
			missing = append(missing, name)
			continue
		}
		gt := macroTypes[name]
		if gt == "" {
			gt = "uint32"
		}
		resolved[name] = resolvedConst{
			uvalue: v,
			isU64:  gt == "uint64",
			goType: gt,
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		return nil, fmt.Errorf("names absent from %s: %s", h.headerPath, strings.Join(missing, ", "))
	}
	return resolved, nil
}

// goStructName converts VkImageCreateInfo -> imageCreateInfo.
func goStructName(c string) string {
	return strings.ToLower(c[2:3]) + c[3:]
}

// goConstName converts VK_IMAGE_LAYOUT_TRANSFER_DST_OPTIMAL -> imageLayoutTransferDstOptimal.
func goConstName(c string) string {
	switch c {
	case "VK_TRUE":
		return "vkTrue"
	case "VK_FALSE":
		return "vkFalse"
	}
	parts := strings.Split(strings.TrimPrefix(c, "VK_"), "_")
	var b strings.Builder
	first := true
	for _, w := range parts {
		if w == "" {
			continue
		}
		if first {
			b.WriteString(strings.ToLower(w))
			first = false
		} else {
			b.WriteString(titleWord(w))
		}
	}
	s := b.String()
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}

// titleWord matches Python's str.title(): uppercase any letter following a non-letter (so
// "R8G8B8A8" stays "R8G8B8A8" and "2D" stays "2D", while "UNORM" becomes "Unorm").
func titleWord(w string) string {
	var b strings.Builder
	b.Grow(len(w))
	newWord := true
	for i := 0; i < len(w); i++ {
		c := w[i]
		isLetter := (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z')
		if isLetter {
			if newWord && c >= 'a' && c <= 'z' {
				c -= 'a' - 'A'
			} else if !newWord && c >= 'A' && c <= 'Z' {
				c += 'a' - 'A'
			}
			newWord = false
		} else {
			newWord = true
		}
		b.WriteByte(c)
	}
	return b.String()
}

// evalCLiteral evaluates a C integer constant expression (supporting ~, -, +, |, ^, &,
// <<, >>, parentheses, decimal/hex literals, and U/UL/ULL suffixes). Width follows C's
// suffix semantics so ~0U evaluates to 0xFFFFFFFF while ~0ULL evaluates to 0xFFFFFFFFFFFFFFFF.
func evalCLiteral(raw string) (uint64, error) {
	p := &exprParser{s: raw}
	v, err := p.parseOr()
	if err != nil {
		return 0, err
	}
	p.skipWS()
	if p.pos != len(p.s) {
		return 0, fmt.Errorf("unexpected trailing %q", p.s[p.pos:])
	}
	if p.width == 32 {
		v &= 0xFFFFFFFF
	}
	return v, nil
}

type exprParser struct {
	s     string
	pos   int
	width int // 32 for U, 64 for ULL, 0 for unsuffixed
}

func (p *exprParser) skipWS() {
	for p.pos < len(p.s) && (p.s[p.pos] == ' ' || p.s[p.pos] == '\t' || p.s[p.pos] == '\r' || p.s[p.pos] == '\n') {
		p.pos++
	}
}

func (p *exprParser) parseOr() (uint64, error) {
	v, err := p.parseXor()
	if err != nil {
		return 0, err
	}
	for {
		p.skipWS()
		if p.pos < len(p.s) && p.s[p.pos] == '|' {
			p.pos++
			rhs, err := p.parseXor()
			if err != nil {
				return 0, err
			}
			v |= rhs
			continue
		}
		return v, nil
	}
}

func (p *exprParser) parseXor() (uint64, error) {
	v, err := p.parseAnd()
	if err != nil {
		return 0, err
	}
	for {
		p.skipWS()
		if p.pos < len(p.s) && p.s[p.pos] == '^' {
			p.pos++
			rhs, err := p.parseAnd()
			if err != nil {
				return 0, err
			}
			v ^= rhs
			continue
		}
		return v, nil
	}
}

func (p *exprParser) parseAnd() (uint64, error) {
	v, err := p.parseShift()
	if err != nil {
		return 0, err
	}
	for {
		p.skipWS()
		if p.pos < len(p.s) && p.s[p.pos] == '&' {
			p.pos++
			rhs, err := p.parseShift()
			if err != nil {
				return 0, err
			}
			v &= rhs
			continue
		}
		return v, nil
	}
}

func (p *exprParser) parseShift() (uint64, error) {
	v, err := p.parseAdd()
	if err != nil {
		return 0, err
	}
	for {
		p.skipWS()
		if p.pos+1 < len(p.s) && p.s[p.pos:p.pos+2] == "<<" {
			p.pos += 2
			rhs, err := p.parseAdd()
			if err != nil {
				return 0, err
			}
			v <<= rhs
			continue
		}
		if p.pos+1 < len(p.s) && p.s[p.pos:p.pos+2] == ">>" {
			p.pos += 2
			rhs, err := p.parseAdd()
			if err != nil {
				return 0, err
			}
			v >>= rhs
			continue
		}
		return v, nil
	}
}

func (p *exprParser) parseAdd() (uint64, error) {
	v, err := p.parseUnary()
	if err != nil {
		return 0, err
	}
	for {
		p.skipWS()
		if p.pos < len(p.s) && (p.s[p.pos] == '+' || p.s[p.pos] == '-') {
			op := p.s[p.pos]
			p.pos++
			rhs, err := p.parseUnary()
			if err != nil {
				return 0, err
			}
			if op == '+' {
				v += rhs
			} else {
				v -= rhs
			}
			continue
		}
		return v, nil
	}
}

func (p *exprParser) parseUnary() (uint64, error) {
	p.skipWS()
	if p.pos >= len(p.s) {
		return 0, fmt.Errorf("unexpected end of expression")
	}
	switch p.s[p.pos] {
	case '~':
		p.pos++
		v, err := p.parseUnary()
		if err != nil {
			return 0, err
		}
		return ^v, nil
	case '-':
		p.pos++
		v, err := p.parseUnary()
		if err != nil {
			return 0, err
		}
		return -v, nil
	case '+':
		p.pos++
		return p.parseUnary()
	case '(':
		p.pos++
		v, err := p.parseOr()
		if err != nil {
			return 0, err
		}
		p.skipWS()
		if p.pos >= len(p.s) || p.s[p.pos] != ')' {
			return 0, fmt.Errorf("missing ')'")
		}
		p.pos++
		return v, nil
	default:
		return p.parseNumber()
	}
}

func (p *exprParser) parseNumber() (uint64, error) {
	p.skipWS()
	start := p.pos
	base := 10
	if p.pos+1 < len(p.s) && p.s[p.pos] == '0' && (p.s[p.pos+1] == 'x' || p.s[p.pos+1] == 'X') {
		base = 16
		p.pos += 2
		start = p.pos
		for p.pos < len(p.s) && isHexDigit(p.s[p.pos]) {
			p.pos++
		}
	} else {
		for p.pos < len(p.s) && p.s[p.pos] >= '0' && p.s[p.pos] <= '9' {
			p.pos++
		}
	}
	if p.pos == start {
		return 0, fmt.Errorf("expected number at %q", p.s[p.pos:])
	}
	digits := p.s[start:p.pos]
	sufStart := p.pos
	for p.pos < len(p.s) && (p.s[p.pos] == 'u' || p.s[p.pos] == 'U' || p.s[p.pos] == 'l' || p.s[p.pos] == 'L') {
		p.pos++
	}
	suffix := strings.ToUpper(p.s[sufStart:p.pos])
	if strings.Contains(suffix, "LL") {
		p.width = 64
	} else if strings.Contains(suffix, "U") && p.width < 64 {
		p.width = 32
	}
	v, err := strconv.ParseUint(digits, base, 64)
	if err != nil {
		return 0, err
	}
	return v, nil
}

func isHexDigit(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}
