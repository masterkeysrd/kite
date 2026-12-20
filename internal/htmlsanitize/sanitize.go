package htmlsanitize

import (
	"html"
	"strings"
)

// allowedTags lists the rich-text elements that survive sanitizing.
var allowedTags = setOf(
	"a", "b", "blockquote", "br", "caption", "code", "del", "div", "em",
	"h1", "h2", "h3", "h4", "h5", "h6", "hr", "i", "img", "ins", "li", "mark",
	"ol", "p", "pre", "s", "small", "span", "strong", "sub", "sup", "table",
	"tbody", "td", "tfoot", "th", "thead", "tr", "u", "ul",
)

// voidTags lists allowed elements that have no end tag.
var voidTags = setOf("br", "hr", "img")

// droppedTags lists elements removed together with everything inside them.
var droppedTags = setOf(
	"applet", "head", "iframe", "math", "noembed", "noframes",
	"noscript", "object", "plaintext", "script", "style", "svg", "template",
	"textarea", "title", "xmp",
)

// globalAttrs lists the attributes every allowed element may carry.
var globalAttrs = setOf("dir", "lang", "style", "title")

// tagAttrs lists the extra attributes of single elements.
var tagAttrs = map[string]map[string]struct{}{
	"a":   setOf("href"),
	"img": setOf("alt", "height", "src", "width"),
	"ol":  setOf("start"),
	"td":  setOf("colspan", "rowspan"),
	"th":  setOf("colspan", "rowspan"),
}

// webSchemes lists the URL schemes a link may use.
var webSchemes = setOf("http", "https", "mailto")

// imageSchemes lists the URL schemes an image may use.
var imageSchemes = setOf("http", "https")

// rasterDataPrefixes lists the data URLs an image may use. SVG is excluded
// because it can carry script.
var rasterDataPrefixes = []string{
	"data:image/png;base64,",
	"data:image/jpeg;base64,",
	"data:image/gif;base64,",
	"data:image/webp;base64,",
}

// forbiddenStyle lists the normalized substrings that make a CSS
// declaration unsafe: anything that fetches, scripts or binds.
var forbiddenStyle = []string{
	"url(",
	"image(",
	"image-set(",
	"src(",
	"expression(",
	"@import",
	"-moz-binding",
	"behavior",
	"javascript:",
	"vbscript:",
}

// Sanitize returns input rebuilt from the allowed elements and attributes.
func Sanitize(input []byte) []byte {
	return []byte(SanitizeString(string(input)))
}

// SanitizeString is [Sanitize] for strings.
func SanitizeString(input string) string {
	s := &scanner{src: input, low: asciiLower(input)}

	s.out.Grow(len(input))

	for s.pos < len(s.src) {
		s.step()
	}

	return s.out.String()
}

// scanner walks the input once and writes the sanitized output.
type scanner struct {
	src string
	low string
	pos int
	out strings.Builder
}

// attr is one parsed attribute with its raw, still escaped value.
type attr struct {
	name  string
	value string
}

// step consumes one token at pos.
func (s *scanner) step() {
	if s.src[s.pos] != '<' {
		s.text()

		return
	}

	rest := s.src[s.pos:]

	switch {
	case strings.HasPrefix(rest, "<!--"):
		s.skipComment()
	case strings.HasPrefix(rest, "<!"), strings.HasPrefix(rest, "<?"):
		s.skipPast('>')
	case len(rest) > 2 && rest[1] == '/' && isLetter(rest[2]):
		s.endTag()
	case len(rest) > 1 && isLetter(rest[1]):
		s.startTag()
	default:
		s.out.WriteString("&lt;")
		s.pos++
	}
}

// text copies the text up to the next '<'.
func (s *scanner) text() {
	end := strings.IndexByte(s.src[s.pos:], '<')
	if end < 0 {
		end = len(s.src) - s.pos
	}

	s.out.WriteString(s.src[s.pos : s.pos+end])
	s.pos += end
}

// skipComment drops a comment, or the rest of the input when unterminated.
func (s *scanner) skipComment() {
	const open, closer = len("<!--"), "-->"

	end := strings.Index(s.src[s.pos+open:], closer)
	if end < 0 {
		s.pos = len(s.src)

		return
	}

	s.pos += open + end + len(closer)
}

// skipPast moves behind the next c, or to the end of the input.
func (s *scanner) skipPast(c byte) {
	end := strings.IndexByte(s.src[s.pos:], c)
	if end < 0 {
		s.pos = len(s.src)

		return
	}

	s.pos += end + 1
}

// endTag handles "</name ...>".
func (s *scanner) endTag() {
	name, next := s.readName(s.pos + len("</"))
	s.pos = next

	s.skipPast('>')

	_, ok := allowedTags[name]
	if !ok {
		return
	}

	if _, void := voidTags[name]; !void {
		s.out.WriteString("</" + name + ">")
	}
}

// startTag handles "<name attr=value ...>".
func (s *scanner) startTag() {
	name, next := s.readName(s.pos + 1)

	attrs, end, ok := s.readAttrs(next)
	if !ok {
		s.pos = len(s.src)

		return
	}

	s.pos = end

	if _, dropped := droppedTags[name]; dropped {
		s.skipContent(name)

		return
	}

	if _, allowed := allowedTags[name]; allowed {
		s.writeTag(name, attrs)
	}
}

// readName returns the lowercase tag name at from and the index behind it.
func (s *scanner) readName(from int) (string, int) {
	end := from
	for end < len(s.src) && !isTagEnd(s.src[end]) {
		end++
	}

	return s.low[from:end], end
}

// readAttrs parses attributes from from up to the closing '>'. It reports
// false for a tag the input ends inside.
func (s *scanner) readAttrs(from int) (attrs []attr, end int, ok bool) {
	pos := from

	for {
		pos = skipSpaceAndSlash(s.src, pos)
		if pos >= len(s.src) {
			return nil, 0, false
		}

		if s.src[pos] == '>' {
			return attrs, pos + 1, true
		}

		var item attr

		item, pos, ok = s.readAttr(pos)
		if !ok {
			return nil, 0, false
		}

		attrs = append(attrs, item)
	}
}

// readAttr parses one attribute at pos.
func (s *scanner) readAttr(pos int) (item attr, end int, ok bool) {
	nameEnd := pos + 1
	for nameEnd < len(s.src) && !isAttrNameEnd(s.src[nameEnd]) {
		nameEnd++
	}

	item.name = s.low[pos:nameEnd]

	pos = skipSpace(s.src, nameEnd)
	if pos >= len(s.src) || s.src[pos] != '=' {
		return item, nameEnd, true
	}

	pos = skipSpace(s.src, pos+1)
	if pos >= len(s.src) {
		return item, 0, false
	}

	return s.readValue(item, pos)
}

// readValue parses a quoted or bare attribute value at pos.
func (s *scanner) readValue(item attr, pos int) (attr, int, bool) {
	quote := s.src[pos]
	if quote == '"' || quote == '\'' {
		end := strings.IndexByte(s.src[pos+1:], quote)
		if end < 0 {
			return item, 0, false
		}

		item.value = s.src[pos+1 : pos+1+end]

		return item, pos + 1 + end + 1, true
	}

	end := pos
	for end < len(s.src) && !isSpace(s.src[end]) && s.src[end] != '>' {
		end++
	}

	item.value = s.src[pos:end]

	return item, end, true
}

// skipContent drops everything up to and including the end tag of name.
func (s *scanner) skipContent(name string) {
	closer := "</" + name

	for from := s.pos; ; {
		found := strings.Index(s.low[from:], closer)
		if found < 0 {
			s.pos = len(s.src)

			return
		}

		at := from + found
		after := at + len(closer)

		if after >= len(s.low) || isTagEnd(s.low[after]) {
			s.pos = at
			s.skipPast('>')

			return
		}

		from = after
	}
}

// writeTag writes an allowed start tag with its safe attributes.
func (s *scanner) writeTag(name string, attrs []attr) {
	s.out.WriteString("<" + name)

	seen := make(map[string]struct{}, len(attrs))

	for _, item := range attrs {
		if _, dup := seen[item.name]; dup {
			continue
		}

		seen[item.name] = struct{}{}

		value, ok := cleanAttr(name, item.name, html.UnescapeString(item.value))
		if !ok {
			continue
		}

		s.out.WriteString(" " + item.name + `="` + html.EscapeString(value) + `"`)
	}

	s.out.WriteString(">")
}

// cleanAttr returns the safe value of one decoded attribute, or false to
// drop the attribute.
func cleanAttr(tag, name, value string) (string, bool) {
	if !attrAllowed(tag, name) {
		return "", false
	}

	switch {
	case tag == "a" && name == "href":
		return value, safeURL(value, webSchemes, nil)
	case tag == "img" && name == "src":
		return value, safeURL(value, imageSchemes, rasterDataPrefixes)
	case name == "style":
		return cleanStyle(value)
	default:
		return value, true
	}
}

// attrAllowed reports whether tag may carry the attribute name.
func attrAllowed(tag, name string) bool {
	if _, ok := globalAttrs[name]; ok {
		return true
	}

	_, ok := tagAttrs[tag][name]

	return ok
}

// safeURL reports whether value is a relative URL, a fragment, or uses one of
// the schemes or data prefixes. Browsers ignore whitespace and control
// characters inside a scheme, so the check ignores them too.
func safeURL(value string, schemes map[string]struct{}, dataPrefixes []string) bool {
	compact := strings.Map(dropControl, strings.ToLower(value))

	scheme, _, found := strings.Cut(compact, ":")
	if !found || strings.ContainsAny(scheme, "/?#") {
		return true
	}

	if scheme == "data" {
		for _, prefix := range dataPrefixes {
			if strings.HasPrefix(compact, prefix) {
				return true
			}
		}

		return false
	}

	_, ok := schemes[scheme]

	return ok
}

// cleanStyle keeps the declarations of a style attribute that cannot fetch
// or run anything. It reports false when none remain.
func cleanStyle(value string) (string, bool) {
	var kept []string

	for decl := range strings.SplitSeq(value, ";") {
		decl = strings.TrimSpace(decl)
		if decl != "" && safeDeclaration(decl) {
			kept = append(kept, decl)
		}
	}

	return strings.Join(kept, ";"), len(kept) > 0
}

// safeDeclaration reports whether one CSS declaration is free of fetching,
// scripting and binding constructs. Escapes are refused outright because they
// can spell any of them.
func safeDeclaration(decl string) bool {
	if strings.ContainsRune(decl, '\\') {
		return false
	}

	normal := strings.Map(dropControl, strings.ToLower(stripCSSComments(decl)))

	for _, word := range forbiddenStyle {
		if strings.Contains(normal, word) {
			return false
		}
	}

	return true
}

// stripCSSComments removes /* ... */ comments. An unterminated comment
// swallows the rest.
func stripCSSComments(css string) string {
	var out strings.Builder

	for {
		start := strings.Index(css, "/*")
		if start < 0 {
			out.WriteString(css)

			return out.String()
		}

		out.WriteString(css[:start])

		end := strings.Index(css[start+len("/*"):], "*/")
		if end < 0 {
			return out.String()
		}

		css = css[start+len("/*")+end+len("*/"):]
	}
}

// dropControl removes whitespace and control characters.
func dropControl(r rune) rune {
	const del = 0x7f

	if r <= ' ' || r == del {
		return -1
	}

	return r
}

// skipSpace returns the first index at or after pos that is not whitespace.
func skipSpace(src string, pos int) int {
	for pos < len(src) && isSpace(src[pos]) {
		pos++
	}

	return pos
}

// skipSpaceAndSlash is [skipSpace] that also steps over '/'.
func skipSpaceAndSlash(src string, pos int) int {
	for pos < len(src) && (isSpace(src[pos]) || src[pos] == '/') {
		pos++
	}

	return pos
}

// isSpace reports HTML whitespace.
func isSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f'
}

// isTagEnd reports a byte that ends a tag name.
func isTagEnd(c byte) bool { return isSpace(c) || c == '/' || c == '>' }

// isAttrNameEnd reports a byte that ends an attribute name.
func isAttrNameEnd(c byte) bool { return isTagEnd(c) || c == '=' }

// isLetter reports an ASCII letter.
func isLetter(c byte) bool { return c|0x20 >= 'a' && c|0x20 <= 'z' }

// asciiLower lowercases ASCII letters only, so byte offsets stay valid.
func asciiLower(s string) string {
	buf := []byte(s)

	for i, c := range buf {
		if c >= 'A' && c <= 'Z' {
			buf[i] = c + ('a' - 'A')
		}
	}

	return string(buf)
}

// setOf builds a set of names.
func setOf(names ...string) map[string]struct{} {
	set := make(map[string]struct{}, len(names))
	for _, name := range names {
		set[name] = struct{}{}
	}

	return set
}
