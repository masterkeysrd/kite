package term

import (
	"context"
	"fmt"
	"os"

	"github.com/masterkeysrd/kite/x/stage"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitexdt"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/backend/uv"
	"github.com/masterkeysrd/kite/term/ui"
)

func Root(s *stage.Stage) kitex.Node { return renderUI(s) }

// Run launches the Stage TUI explorer.
func Run(s *stage.Stage) {
	b, err := uv.New()
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to initialize backend: %v\n", err)
		os.Exit(1)
	}

	eng := term.New(b)

	kitex.EnableDevMode = true
	ui.CreateRoot(eng.Document().Body()).Render(Root(s))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Global key handler to quit Stage UI
	eng.Document().AddEventListener(event.EventKeyDown, func(e event.Event) {
		ke := e.(*event.KeyEvent)
		if ke.MatchString("ctrl+c") {
			cancel()
		}
	})

	insp, _ := devtools.Install(eng, devtools.Options{})
	kitexdt.Register(insp)

	if err := eng.Run(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "engine exited: %v\n", err)
	}
}
