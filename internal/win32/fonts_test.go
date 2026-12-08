package win32

import (
	"slices"
	"testing"
)

func TestMatchRegistryFontFamily(t *testing.T) {
	tests := []struct {
		name   string
		family string
		want   bool
	}{
		{"Segoe UI (TrueType)", "Segoe UI", true},
		{"Segoe UI Bold (TrueType)", "Segoe UI", true},
		{"Segoe UI Bold Italic (TrueType)", "Segoe UI", true},
		{"Segoe UI Semibold (TrueType)", "Segoe UI", true},
		{"Segoe UI Semilight Italic (TrueType)", "Segoe UI", true},
		{"Segoe UI Black (TrueType)", "Segoe UI", true},
		{"Segoe UI Emoji (TrueType)", "Segoe UI", false},
		{"Segoe UI Historic (TrueType)", "Segoe UI", false},
		{"Segoe UI Symbol (TrueType)", "Segoe UI", false},
		{"Segoe UI Variable (TrueType)", "Segoe UI", false},
		{"Segoe UI Variable (TrueType)", "Segoe UI Variable", true},
		{"Cascadia Mono Regular (TrueType)", "Cascadia Mono", true},
		{"Cascadia Mono SemiBold Italic (TrueType)", "Cascadia Mono", true},
		{"Cascadia Code (TrueType)", "Cascadia Mono", false},
		{"Consolas (TrueType)", "Consolas", true},
		{"Consolas Bold Italic (TrueType)", "Consolas", true},
		{"Arial (TrueType)", "", false},
	}
	for _, tc := range tests {
		if got := matchRegistryFontFamily(tc.name, tc.family); got != tc.want {
			t.Errorf("matchRegistryFontFamily(%q, %q) = %v, want %v", tc.name, tc.family, got, tc.want)
		}
	}
}

func TestSelectFontFilesWin11AndWin10(t *testing.T) {
	win11 := map[string]string{
		"Segoe UI (TrueType)":              "segoeui.ttf",
		"Segoe UI Bold (TrueType)":         "segoeuib.ttf",
		"Segoe UI Emoji (TrueType)":        "seguiemj.ttf",
		"Segoe UI Historic (TrueType)":     "seguihis.ttf",
		"Segoe UI Symbol (TrueType)":       "seguisym.ttf",
		"Segoe UI Variable (TrueType)":     "SegUIVar.ttf",
		"Cascadia Mono Regular (TrueType)": "CascadiaMono.ttf",
		"Consolas (TrueType)":              "consola.ttf",
		"Consolas Bold (TrueType)":         "consolab.ttf",
		"Lucida Console (TrueType)":        "lucon.ttf",
	}
	if got, want := selectFontFiles(win11, sansFamilyOrder("Segoe UI")), []string{"SegUIVar.ttf"}; !slices.Equal(got, want) {
		t.Fatalf("Win11 sans = %v, want %v", got, want)
	}
	if got, want := selectFontFiles(win11, monoFamilyOrder("Lucida Console")), []string{"CascadiaMono.ttf"}; !slices.Equal(got, want) {
		t.Fatalf("Win11 mono = %v, want %v", got, want)
	}

	win10 := map[string]string{
		"Segoe UI (TrueType)":          "segoeui.ttf",
		"Segoe UI Bold (TrueType)":     "segoeuib.ttf",
		"Segoe UI Emoji (TrueType)":    "seguiemj.ttf",
		"Segoe UI Historic (TrueType)": "seguihis.ttf",
		"Segoe UI Symbol (TrueType)":   "seguisym.ttf",
		"Consolas (TrueType)":          "consola.ttf",
		"Consolas Bold (TrueType)":     "consolab.ttf",
		"Lucida Console (TrueType)":    "lucon.ttf",
	}
	if got, want := selectFontFiles(win10, sansFamilyOrder("Segoe UI")), []string{"segoeui.ttf", "segoeuib.ttf"}; !slices.Equal(got, want) {
		t.Fatalf("Win10 sans = %v, want %v", got, want)
	}
	if got, want := selectFontFiles(win10, monoFamilyOrder("Lucida Console")), []string{"consola.ttf", "consolab.ttf"}; !slices.Equal(got, want) {
		t.Fatalf("Win10 mono = %v, want %v", got, want)
	}
}

func TestSelectFallbackFontFiles(t *testing.T) {
	entries := map[string]string{
		"Segoe UI (TrueType)":                "segoeui.ttf",
		"Segoe UI Emoji (TrueType)":          "seguiemj.ttf",
		"Segoe UI Symbol (TrueType)":         "seguisym.ttf",
		"Yu Gothic UI Regular (TrueType)":    "YuGothR.ttc",
		"Yu Gothic UI Bold (TrueType)":       "YuGothB.ttc",
		"Microsoft YaHei UI (TrueType)":      "msyh.ttc",
		"Microsoft YaHei UI Bold (TrueType)": "msyhbd.ttc",
		"Malgun Gothic (TrueType)":           "malgun.ttf",
		"Malgun Gothic Bold (TrueType)":      "malgunbd.ttf",
		"Nirmala UI (TrueType)":              "Nirmala.ttf",
		"Segoe UI Historic (TrueType)":       "seguihis.ttf",
		"Arial (TrueType)":                   "arial.ttf",
		"Arial Bold (TrueType)":              "arialbd.ttf",
	}
	got := selectFallbackFontFiles(entries, fallbackFamilies)
	want := []string{
		"seguiemj.ttf",
		"seguisym.ttf",
		"YuGothR.ttc",
		"msyh.ttc",
		"malgun.ttf",
		"Nirmala.ttf",
		"seguihis.ttf",
		"arial.ttf",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("selectFallbackFontFiles = %v, want %v", got, want)
	}
}
