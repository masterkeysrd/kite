package win32

import (
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

type logFont struct {
	height         int32
	width          int32
	escapement     int32
	orientation    int32
	weight         int32
	italic         byte
	underline      byte
	strikeOut      byte
	charSet        byte
	outPrecision   byte
	clipPrecision  byte
	quality        byte
	pitchAndFamily byte
	faceName       [32]uint16
}

type nonClientMetrics struct {
	size               uint32
	borderWidth        int32
	scrollWidth        int32
	scrollHeight       int32
	captionWidth       int32
	captionHeight      int32
	captionFont        logFont
	smallCaptionWidth  int32
	smallCaptionHeight int32
	smallCaptionFont   logFont
	menuWidth          int32
	menuHeight         int32
	menuFont           logFont
	statusFont         logFont
	messageFont        logFont
	paddedBorderWidth  int32
}

func messageFontName() string {
	const getNonClientMetrics = 0x0029
	var metrics nonClientMetrics
	metrics.size = uint32(unsafe.Sizeof(metrics))
	parameters := user32.NewProc("SystemParametersInfoW")
	ok, _, _ := parameters.Call(getNonClientMetrics, uintptr(metrics.size), uintptr(unsafe.Pointer(&metrics)), 0)
	if ok == 0 {
		return ""
	}
	return windows.UTF16ToString(metrics.messageFont.faceName[:])
}

func consoleFontName() string {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows NT\CurrentVersion\Console\TrueTypeFont`, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer key.Close()
	name, _, _ := key.GetStringValue("0")
	return strings.TrimPrefix(name, "*")
}

func readRegistryFontEntries() map[string]string {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows NT\CurrentVersion\Fonts`, registry.QUERY_VALUE)
	if err != nil {
		return nil
	}
	defer key.Close()
	names, err := key.ReadValueNames(-1)
	if err != nil {
		return nil
	}
	directory, err := windows.GetWindowsDirectory()
	if err != nil {
		return nil
	}
	entries := make(map[string]string, len(names))
	for _, name := range names {
		file, _, err := key.GetStringValue(name)
		if err != nil || file == "" {
			continue
		}
		if !filepath.IsAbs(file) {
			file = filepath.Join(directory, "Fonts", file)
		}
		entries[name] = file
	}
	return entries
}

func SystemFontPaths() (sansPaths, monoPaths []string) {
	entries := readRegistryFontEntries()
	if len(entries) == 0 {
		return nil, nil
	}
	return selectFontFiles(entries, sansFamilyOrder(messageFontName())),
		selectFontFiles(entries, monoFamilyOrder(consoleFontName()))
}

func FallbackFontPaths() []string {
	entries := readRegistryFontEntries()
	if len(entries) == 0 {
		return nil
	}
	candidates := selectFallbackFontFiles(entries, fallbackFamilies)
	var existing []string
	for _, path := range candidates {
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			existing = append(existing, path)
		}
	}
	return existing
}
