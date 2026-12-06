package win32

import (
	"slices"
	"strings"
)

var fontStyleTokens = map[string]struct{}{
	"regular":    {},
	"normal":     {},
	"book":       {},
	"roman":      {},
	"thin":       {},
	"hairline":   {},
	"extralight": {},
	"ultralight": {},
	"extra":      {},
	"ultra":      {},
	"light":      {},
	"semilight":  {},
	"demilight":  {},
	"semi":       {},
	"demi":       {},
	"medium":     {},
	"semibold":   {},
	"demibold":   {},
	"bold":       {},
	"extrabold":  {},
	"ultrabold":  {},
	"black":      {},
	"heavy":      {},
	"italic":     {},
	"oblique":    {},
	"slanted":    {},
}

// matchRegistryFontFamily reports whether a Windows Fonts registry value name
// (such as "Segoe UI Bold (TrueType)") belongs to family and carries only
// standard weight/slant style suffixes — excluding distinct subfamilies like
// "Segoe UI Emoji", "Segoe UI Historic", or "Segoe UI Symbol".
func matchRegistryFontFamily(registryName, family string) bool {
	family = strings.ToLower(strings.TrimSpace(family))
	if family == "" {
		return false
	}
	label, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(registryName)), " (")
	if label == family {
		return true
	}
	if !strings.HasPrefix(label, family+" ") {
		return false
	}
	rest := strings.TrimSpace(label[len(family):])
	if rest == "" {
		return false
	}
	for token := range strings.FieldsSeq(rest) {
		if _, ok := fontStyleTokens[token]; !ok {
			return false
		}
	}
	return true
}

// selectFontFiles resolves candidate font filenames for the ordered family
// preferences using registry values (sorted deterministically). Only the first
// matching family is returned for non-variable fallback chains when preferred
// families exist, preserving Windows 11's variable Segoe UI Variable ahead of
// static Segoe UI and Cascadia Mono / Consolas ahead of Lucida Console.
func selectFontFiles(entries map[string]string, preferredFamilies []string) []string {
	if len(entries) == 0 || len(preferredFamilies) == 0 {
		return nil
	}
	names := make([]string, 0, len(entries))
	for name := range entries {
		names = append(names, name)
	}
	slices.Sort(names)

	var result []string
	for _, family := range preferredFamilies {
		family = strings.TrimSpace(family)
		if family == "" {
			continue
		}
		for _, name := range names {
			if !matchRegistryFontFamily(name, family) {
				continue
			}
			file := strings.TrimSpace(entries[name])
			if file == "" {
				continue
			}
			if !slices.Contains(result, file) {
				result = append(result, file)
			}
		}
		if len(result) > 0 {
			return result
		}
	}
	return result
}

// sansFamilyOrder returns the ordered sans-serif family preference given the
// Windows NONCLIENTMETRICS message font name. On Windows 11 the legacy GDI
// message font still reports "Segoe UI", so "Segoe UI Variable" is tried first.
func sansFamilyOrder(messageFont string) []string {
	msg := strings.TrimSpace(messageFont)
	if msg == "" || strings.EqualFold(msg, "Segoe UI") {
		return []string{"Segoe UI Variable", "Segoe UI"}
	}
	return []string{msg, "Segoe UI Variable", "Segoe UI"}
}

// monoFamilyOrder returns the ordered monospace family preference, preferring
// modern Windows monospace fonts (Cascadia Mono, Consolas) ahead of the legacy
// Console\TrueTypeFont\0 entry (typically Lucida Console).
func monoFamilyOrder(consoleFont string) []string {
	out := []string{"Cascadia Mono", "Consolas"}
	cf := strings.TrimSpace(consoleFont)
	if cf != "" && !strings.EqualFold(cf, "Cascadia Mono") && !strings.EqualFold(cf, "Consolas") {
		out = append(out, cf)
	}
	return out
}

var fallbackFamilies = []string{
	"Segoe UI Emoji",
	"Segoe UI Symbol",
	"Yu Gothic UI",
	"Microsoft YaHei UI",
	"Malgun Gothic",
	"Nirmala UI",
	"Leelawadee UI",
	"Segoe UI Historic",
	"Arial",
}

// selectFallbackFontFiles resolves one primary font file per requested fallback
// family in priority order, preferring the regular face over bold/italic variants.
func selectFallbackFontFiles(entries map[string]string, families []string) []string {
	if len(entries) == 0 || len(families) == 0 {
		return nil
	}
	names := make([]string, 0, len(entries))
	for name := range entries {
		names = append(names, name)
	}
	slices.Sort(names)

	var result []string
	for _, family := range families {
		family = strings.TrimSpace(family)
		if family == "" {
			continue
		}
		lowerFamily := strings.ToLower(family)
		var regular, fallback string
		for _, name := range names {
			if !matchRegistryFontFamily(name, family) {
				continue
			}
			file := strings.TrimSpace(entries[name])
			if file == "" {
				continue
			}
			label, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(name)), " (")
			if label == lowerFamily || label == lowerFamily+" regular" {
				regular = file
				break
			}
			if fallback == "" {
				fallback = file
			}
		}
		chosen := regular
		if chosen == "" {
			chosen = fallback
		}
		if chosen != "" && !slices.Contains(result, chosen) {
			result = append(result, chosen)
		}
	}
	return result
}
