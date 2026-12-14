package cocoa

import (
	"testing"

	"github.com/masterkeysrd/kite/internal/darwin/foundation"
	"github.com/masterkeysrd/kite/internal/gfx/platform/platformtest"
)

func TestCommandDispatch(t *testing.T) {
	onMainThread(t, func() {
		platformtest.Dispatch(t, &commands, foundation.IsMainThread, commands.Drain)
	})
}
