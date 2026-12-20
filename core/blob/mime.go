package blob

import (
	"errors"
	"mime"
	"strings"
)

const (
	printableMin = 0x20
	printableMax = 0x7E
)

var (
	errMIMEEmpty   = errors.New("blob: empty MIME type")
	errMIMEASCII   = errors.New("blob: MIME type has non-printable ASCII bytes")
	errMIMEEssence = errors.New("blob: MIME type is not type/subtype")
	errMIMEToken   = errors.New("blob: MIME type has an invalid token")
	errMIMEFormat  = errors.New("blob: MIME type cannot be serialized")
	errMIMEInvalid = errors.New("blob: invalid MIME type")
)

// ParseMIME strictly parses a MIME type.
//
// It returns the lowercase essence ("type/subtype") and the serialized
// form with lowercase type, subtype and parameter names. The serialized form
// equals the essence when there are no parameters. Empty input, bytes outside
// printable ASCII, a missing slash and invalid token characters are errors.
func ParseMIME(raw string) (essence, normalized string, err error) {
	if raw == "" {
		return "", "", errMIMEEmpty
	}

	if !isPrintableASCII(raw) {
		return "", "", errMIMEASCII
	}

	mediaType, params, err := mime.ParseMediaType(raw)
	if err != nil {
		return "", "", errors.Join(errMIMEInvalid, err)
	}

	typ, subtype, ok := strings.Cut(mediaType, "/")
	if !ok || strings.Contains(subtype, "/") {
		return "", "", errMIMEEssence
	}

	if !isToken(typ) || !isToken(subtype) {
		return "", "", errMIMEToken
	}

	essence = typ + "/" + subtype
	if len(params) == 0 {
		return essence, essence, nil
	}

	normalized = mime.FormatMediaType(essence, params)
	if normalized == "" {
		return "", "", errMIMEFormat
	}

	return essence, normalized, nil
}

// NormalizeType applies the File API Blob.type rule. It returns "" when raw is
// empty or has a byte outside 0x20..0x7E, and the ASCII-lowercased raw
// otherwise. It does not validate the type/subtype structure.
func NormalizeType(raw string) string {
	if raw == "" || !isPrintableASCII(raw) {
		return ""
	}

	return strings.ToLower(raw)
}

// isPrintableASCII reports whether every byte of s is in 0x20..0x7E.
func isPrintableASCII(s string) bool {
	for i := range len(s) {
		if s[i] < printableMin || s[i] > printableMax {
			return false
		}
	}

	return true
}

// isToken reports whether s is a non-empty RFC 9110 HTTP token.
func isToken(s string) bool {
	if s == "" {
		return false
	}

	for i := range len(s) {
		if !isTokenByte(s[i]) {
			return false
		}
	}

	return true
}

// isTokenByte reports whether c is an RFC 9110 token character.
func isTokenByte(c byte) bool {
	switch {
	case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		return true
	}

	return strings.IndexByte("!#$%&'*+-.^_`|~", c) >= 0
}
