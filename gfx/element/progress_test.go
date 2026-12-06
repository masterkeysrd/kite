package element

import (
	"testing"

	"github.com/masterkeysrd/kite/gfx/style"
)

func TestProgressDeclarativeAnimationStyle(t *testing.T) {
	bar := Progress(0.4)
	if bar.fill.RawStyle().AnimationOpt().Value() != nil {
		t.Fatal("determinate progress bar should not carry an animation")
	}

	bar.SetIndeterminate(true)
	anim := bar.fill.RawStyle().AnimationOpt().Value()
	if anim == nil || !anim.Infinite {
		t.Fatalf("indeterminate progress bar animation = %v, want infinite animation", anim)
	}

	// Re-applying indeterminate or fill style keeps the same declarative animation.
	bar.SetIndeterminate(true)
	bar.FillStyle(style.S().Background(style.Hex("#116f73")))
	if got := bar.fill.RawStyle().AnimationOpt().Value(); got != anim {
		t.Fatal("re-rendering indeterminate bar should preserve the animation identity")
	}

	bar.SetValue(0.5)
	if bar.fill.RawStyle().AnimationOpt().Value() != nil {
		t.Fatal("switching back to determinate must clear the animation")
	}
}
