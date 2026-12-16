package term

import (
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/term/termtest"
	"github.com/masterkeysrd/kite/term/ui/uitest"
	"github.com/masterkeysrd/kite/x/stage"
)

func TestLongLog(t *testing.T) {
	for theme, c := range map[string]*palette{"Dark": dark, "Light": light} {
		t.Run(theme, func(t *testing.T) {
			message := `record("` + strings.Repeat("word ", 10) + `tail", false)`
			entries := []stage.ActionLog{
				{Timestamp: "01:02:03", Message: message},
				{Timestamp: "01:02:04", Message: "Input value changed to: Ada"},
			}
			log := actionLog.Props(logProps{Entries: entries})
			root := workbench.Provider(viewState{colors: c}, log)
			h := uitest.Render(t, root, termtest.Config{Width: 100, Height: 16})
			checkInk(t, h, "01:02:03", c.muted)
			checkInk(t, h, "tail", c.green)
			checkInk(t, h, "false", c.accent)
			checkInk(t, h, "Input value", c.accent)
			checkInk(t, h, "Ada", c.green)
		})
	}
}
