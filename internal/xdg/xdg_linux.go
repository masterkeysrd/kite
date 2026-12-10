//go:build linux

package xdg

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

func SystemFontPaths() (sansPaths, monoPaths []string) {
	binary, err := exec.LookPath("fc-match")
	if err != nil {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	match := func(patterns ...string) []string {
		var paths []string
		for _, pattern := range patterns {
			output, err := exec.CommandContext(ctx, binary, "--format=%{file}", pattern).Output()
			path := string(output)
			if err == nil && filepath.IsAbs(path) && !slices.Contains(paths, path) {
				paths = append(paths, path)
			}
		}
		return paths
	}
	return match("sans-serif", "sans-serif:bold", "sans-serif:italic"), match("monospace", "monospace:bold")
}

// linuxFallbackFontPatterns are the fontconfig patterns whose matches seed
// the fallback list, in lookup order. The CJK collection comes last: it also
// covers arrows, checkmarks and technical symbols, but with CJK glyph shapes
// and at the cost of a very large face, so symbols resolve to the symbol and
// DejaVu fonts first and only CJK text reaches the collection.
var linuxFallbackFontPatterns = []string{
	"emoji:color=true",
	"Noto Color Emoji",
	":lang=ar",
	":lang=he",
	"Noto Sans Symbols 2",
	"DejaVu Sans",
	":lang=ja",
	":lang=zh-cn",
	":lang=ko",
}

// linuxFallbackFontCandidates are well-known fallback font files, in the
// same order as [linuxFallbackFontPatterns], for systems without fontconfig.
var linuxFallbackFontCandidates = []string{
	"/usr/share/fonts/truetype/noto/NotoColorEmoji.ttf",
	"/usr/share/fonts/noto-emoji/NotoColorEmoji.ttf",
	"/usr/share/fonts/google-noto-emoji/NotoColorEmoji.ttf",
	"/usr/share/fonts/truetype/noto/NotoSansArabic-Regular.ttf",
	"/usr/share/fonts/truetype/noto/NotoSansHebrew-Regular.ttf",
	"/usr/share/fonts/truetype/noto/NotoSansSymbols2-Regular.ttf",
	"/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf",
	"/usr/share/fonts/TTF/DejaVuSans.ttf",
	"/usr/share/fonts/dejavu/DejaVuSans.ttf",
	"/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc",
	"/usr/share/fonts/noto-cjk/NotoSansCJK-Regular.ttc",
	"/usr/share/fonts/google-noto-cjk/NotoSansCJK-Regular.ttc",
}

func FallbackFontPaths() []string {
	var paths []string
	appendExisting := func(path string) {
		path = strings.TrimSpace(path)
		if path == "" || !filepath.IsAbs(path) || slices.Contains(paths, path) {
			return
		}
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			paths = append(paths, path)
		}
	}
	if binary, err := exec.LookPath("fc-match"); err == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		for _, pattern := range linuxFallbackFontPatterns {
			output, err := exec.CommandContext(ctx, binary, "--format=%{file}", pattern).Output()
			if err == nil {
				appendExisting(string(output))
			}
		}
	}
	for _, path := range linuxFallbackFontCandidates {
		appendExisting(path)
	}
	return paths
}

func Open(ctx context.Context, target string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	xdgErr := exec.CommandContext(ctx, "xdg-open", target).Run()
	if xdgErr == nil {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	gioErr := exec.CommandContext(ctx, "gio", "open", target).Run()
	if err := ctx.Err(); err != nil {
		return err
	}
	if gioErr != nil {
		return errors.Join(xdgErr, gioErr)
	}
	return nil
}

func Reveal(ctx context.Context, absPath string) error {
	uri := strings.ReplaceAll(FileURI(absPath), ",", "%2C")
	err := exec.CommandContext(ctx, "dbus-send",
		"--session",
		"--dest=org.freedesktop.FileManager1",
		"--type=method_call",
		"--print-reply",
		"/org/freedesktop/FileManager1",
		"org.freedesktop.FileManager1.ShowItems",
		"array:string:"+uri, "string:",
	).Run()
	if err == nil {
		return nil
	}
	return Open(ctx, filepath.Dir(absPath))
}
