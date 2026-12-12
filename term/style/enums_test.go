package style

import "testing"

func TestBackgroundClipString(t *testing.T) {
	for i, tc := range []struct {
		clip BackgroundClip
		want string
	}{
		{BackgroundClipBorderBox, "border-box"},
		{BackgroundClipPaddingBox, "padding-box"},
		{BackgroundClipContentBox, "content-box"},
	} {
		if int(tc.clip) != i || tc.clip.String() != tc.want {
			t.Errorf("clip %d (%s), want %d (%s)", tc.clip, tc.clip, i, tc.want)
		}
	}
}
