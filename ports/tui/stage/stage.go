package stage

import (
	"context"
	"fmt"
	"os"

	"github.com/masterkeysrd/kite/x/stage"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitexdt"
	"github.com/masterkeysrd/kite/ports/tui"
	"github.com/masterkeysrd/kite/ports/tui/backend/uv"
	"github.com/masterkeysrd/kite/ports/tui/element"
	"github.com/masterkeysrd/kite/ports/tui/engine"
	"github.com/masterkeysrd/kite/ports/tui/style"
)

func Root(s *stage.Stage) kitex.Node { return renderUI(s) }

// Run launches the Stage TUI explorer.
func Run(s *stage.Stage) {
	b, err := uv.New()
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to initialize backend: %v\n", err)
		os.Exit(1)
	}

	eng := engine.New(b, engine.Options{})

	// Create root container element
	root := element.NewBox(eng.Document())
	root.Style(style.S().Width(style.Percent(100)).Height(style.Percent(100)))
	eng.Mount(root)

	kitex.EnableDevMode = true

	// Mount VDOM into host container
	tui.Render(Root(s), root)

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
