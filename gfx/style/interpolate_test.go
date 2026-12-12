package style

import "testing"

func TestInterpolateBackgroundClip(t *testing.T) {
	for _, clip := range []BackgroundClip{
		BackgroundClipBorderBox, BackgroundClipPaddingBox, BackgroundClipContentBox,
	} {
		from := S().BackgroundClip((clip + 1) % 3)
		to := S().BackgroundClip(clip)
		if !Interpolate(from, to, 0.49).Equal(from) || !Interpolate(from, to, 0.5).Equal(to) {
			t.Errorf("clip must switch to %s at the midpoint", clip)
		}
	}
}
