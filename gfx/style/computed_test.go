package style

import "testing"

func TestComputedBackgroundClip(t *testing.T) {
	base := DefaultStyle()
	if base.BackgroundClip != BackgroundClipBorderBox {
		t.Errorf("default clip = %v, want border-box", base.BackgroundClip)
	}
	for _, clip := range []BackgroundClip{
		BackgroundClipBorderBox, BackgroundClipPaddingBox, BackgroundClipContentBox,
	} {
		before := S().BackgroundClip((clip + 1) % 3).Apply(base)
		after := S().BackgroundClip(clip).Apply(before)
		if after.BackgroundClip != clip || !before.AffectsPaint(&after) ||
			before.AffectsLayout(&after) {
			t.Errorf("setting %s must change only paint", clip)
		}
	}
}
