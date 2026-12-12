package style

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/animation"
)

func TestBackgroundClipJSON(t *testing.T) {
	for _, tc := range []struct {
		clip BackgroundClip
		want string
	}{
		{BackgroundClipBorderBox, `{"BackgroundClip":0}`},
		{BackgroundClipPaddingBox, `{"BackgroundClip":1}`},
		{BackgroundClipContentBox, `{"BackgroundClip":2}`},
	} {
		data, err := S().BackgroundClip(tc.clip).MarshalJSON()
		if err != nil || string(data) != tc.want {
			t.Errorf("JSON = %s, %v; want %s", data, err, tc.want)
		}
	}
}

func TestStyleAndComputedMarshalJSON(t *testing.T) {
	anim := &Animation{
		From:     S().TranslateX(Pct(0)),
		To:       S().TranslateX(Pct(100)),
		Duration: 500 * time.Millisecond,
		Ease:     animation.EaseInOutCubic,
		Infinite: true,
	}
	s := S().
		Width(Px(160)).
		Height(Pct(50)).
		Background(Hex("#116f73")).
		Color(RGBA(10, 20, 30, 128)).
		TranslateX(Px(12)).
		Animation(anim)

	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatalf("Marshal(Style): %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("Unmarshal(Style): %v", err)
	}
	if m["Width"] != "160px" {
		t.Errorf("Width = %v, want 160px", m["Width"])
	}
	if m["Height"] != "50%" {
		t.Errorf("Height = %v, want 50%%", m["Height"])
	}
	if m["Background"] != "#116f73" {
		t.Errorf("Background = %v, want #116f73", m["Background"])
	}
	if m["Color"] != "rgba(10, 20, 30, 128)" {
		t.Errorf("Color = %v, want rgba(10, 20, 30, 128)", m["Color"])
	}
	if _, ok := m["Padding"]; ok {
		t.Errorf("unset Padding should not appear in sparse Style JSON: %v", m)
	}

	computed := s.Apply(DefaultStyle())
	if _, err := json.Marshal(&computed); err != nil {
		t.Fatalf("Marshal(Computed) with Ease animation failed: %v", err)
	}
	if _, ok := m["Pseudo"]; ok {
		t.Errorf("Style without pseudo rules should omit Pseudo: %v", m)
	}
}

func TestStyleMarshalJSON_PseudoRules(t *testing.T) {
	hover := S().Background(Hex("#111111"))
	focus := S().Background(Hex("#222222"))
	focusVisible := S().Outline(Outline{Width: 2, Color: Hex("#333333")})
	focusWithin := S().Opacity(0.9)
	active := S().Background(Hex("#444444"))
	checked := S().Background(Hex("#555555"))
	indeterminate := S().Background(Hex("#666666"))
	disabled := S().Opacity(0.5)
	sel := S().Background(RGBA(10, 20, 30, 100))

	s := S().
		Background(White).
		Hover(&hover).
		Focus(&focus).
		FocusVisible(&focusVisible).
		FocusWithin(&focusWithin).
		Active(&active).
		Checked(&checked).
		Indeterminate(&indeterminate).
		Disabled(&disabled).
		Selection(&sel)

	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatalf("Marshal(Style): %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("Unmarshal(Style): %v", err)
	}
	pseudo, ok := m["Pseudo"].(map[string]any)
	if !ok {
		t.Fatalf("expected Pseudo map in JSON, got %v", m["Pseudo"])
	}
	for _, key := range []string{":hover", ":focus", ":focus-visible", ":focus-within", ":active", ":checked", ":indeterminate", ":disabled", "::selection"} {
		if _, exists := pseudo[key]; !exists {
			t.Errorf("missing %q in Pseudo JSON: %v", key, pseudo)
		}
	}
}

func TestStyleMarshalJSON_Scrollbar(t *testing.T) {
	s := S().
		ScrollbarMode(ScrollbarOverlay).
		ScrollbarWidth(8).
		ScrollbarColor(Hex("#123456"), Hex("#abcdef")).
		ScrollbarX(false)

	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatalf("Marshal(Style): %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("Unmarshal(Style): %v", err)
	}
	sb, ok := m["Scrollbar"].(map[string]any)
	if !ok {
		t.Fatalf("expected Scrollbar map in JSON, got %v", m["Scrollbar"])
	}
	if sb["Mode"] != "overlay" || sb["X"] != false || sb["Width"] != float64(8) {
		t.Fatalf("unexpected Scrollbar JSON: %v", sb)
	}
	if sb["ThumbColor"] != "#123456" || sb["TrackColor"] != "#abcdef" {
		t.Fatalf("unexpected Scrollbar colors in JSON: %v", sb)
	}
	if _, exists := sb["Y"]; exists {
		t.Fatalf("unset Y should not appear in sparse Scrollbar JSON: %v", sb)
	}
	computed := s.Apply(DefaultStyle())
	if _, err := json.Marshal(&computed); err != nil {
		t.Fatalf("Marshal(Computed) with Scrollbar failed: %v", err)
	}
}

func BenchmarkStyleMarshalJSON_WithPseudo(b *testing.B) {
	hover := S().Background(Hex("#111111"))
	focusVisible := S().Outline(Outline{Width: 2, Color: Hex("#116f73")})
	s := S().Width(Px(120)).Background(White).Hover(&hover).FocusVisible(&focusVisible)
	b.ReportAllocs()
	for b.Loop() {
		if _, err := json.Marshal(s); err != nil {
			b.Fatal(err)
		}
	}
}
