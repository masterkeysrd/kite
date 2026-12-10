//go:build linux

package xdg

import (
	"slices"
	"strings"
	"testing"
)

func indexOfFunc(list []string, match func(string) bool) int {
	return slices.IndexFunc(list, match)
}

func TestFallbackFontsTryCJKLast(t *testing.T) {
	isCJKPattern := func(p string) bool {
		return p == ":lang=ja" || p == ":lang=zh-cn" || p == ":lang=ko"
	}
	isSymbolPattern := func(p string) bool {
		return p == "Noto Sans Symbols 2" || p == "DejaVu Sans"
	}
	isCJKPath := func(p string) bool { return strings.Contains(p, "CJK") }
	isSymbolPath := func(p string) bool {
		return strings.Contains(p, "Symbols2") || strings.Contains(p, "DejaVuSans")
	}
	isEmoji := func(s string) bool { return strings.Contains(strings.ToLower(s), "emoji") }

	tests := []struct {
		name     string
		list     []string
		isCJK    func(string) bool
		isSymbol func(string) bool
	}{
		{"fontconfig patterns", linuxFallbackFontPatterns, isCJKPattern, isSymbolPattern},
		{"candidate paths", linuxFallbackFontCandidates, isCJKPath, isSymbolPath},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			firstCJK := indexOfFunc(tc.list, tc.isCJK)
			if firstCJK < 0 {
				t.Fatal("no CJK entry")
			}
			for i, entry := range tc.list {
				if tc.isSymbol(entry) && i > firstCJK {
					t.Errorf("symbol entry %q comes after the CJK entry %q",
						entry, tc.list[firstCJK])
				}
			}
			if indexOfFunc(tc.list, tc.isSymbol) < 0 {
				t.Error("no symbol entry")
			}
			if !isEmoji(tc.list[0]) {
				t.Errorf("first entry %q, want the color emoji font", tc.list[0])
			}
			lastCJK := -1
			for i, entry := range tc.list {
				if tc.isCJK(entry) {
					lastCJK = i
				}
			}
			if lastCJK != len(tc.list)-1 {
				t.Errorf("entries after the CJK ones: %v", tc.list[lastCJK+1:])
			}
		})
	}
}
