package main

import (
	"context"

	"github.com/masterkeysrd/kite/examples/gfx/internal/preview"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/platform/open"
)

const (
	docsURL     = "https://masterkeysrd.github.io/kite/"
	defaultPath = "README.md"
	width       = 520
	height      = 360
)

type Styles struct {
	Page, Card, Title, Detail, Label, Field, Row, Button, Status style.Style
}

var (
	accent = style.Hex("#1e5b68")
	hover  = style.S().Background(style.Hex("#164550"))
	focus  = style.S().Outline(style.Outline{Width: 2, Offset: 1, Color: style.Hex("#db9b4b")})
)

var styles = Styles{
	Page: style.S().
		Width(style.Percent(100)).
		Height(style.Percent(100)).
		Padding(style.EdgesAll(24)).
		Background(style.Hex("#edf3f5")).
		Color(style.Hex("#203840")),
	Card: style.S().
		Padding(style.EdgesAll(20)).
		Background(style.Hex("#ffffff")).
		Border(style.BorderRounded(1, style.Hex("#c9d9df"), 12)),
	Title: style.S().FontSize(26).FontWeight(style.FontWeightBold),
	Detail: style.S().
		Color(style.Hex("#486670")).
		Margin(style.EdgesTRBL(4, 0, 10, 0)),
	Label: style.S().
		FontWeight(style.FontWeightBold).
		Margin(style.EdgesTRBL(16, 0, 4, 0)),
	Field: style.S().
		Display(style.DisplayBlock).
		Width(style.Percent(100)).
		Margin(style.EdgesTRBL(0, 0, 8, 0)),
	Row: style.S().Display(style.DisplayFlex).Gap(style.Gap{Column: 8}),
	Button: style.S().
		Background(accent).
		Color(style.Hex("#ffffff")).
		Border(style.BorderRounded(1, accent, 7)).
		Padding(style.EdgesXY(12, 6)).
		FocusVisible(&focus).
		Hover(&hover),
	Status: style.S().
		Color(style.Hex("#486670")).
		Margin(style.EdgesTRBL(12, 0, 0, 0)),
}

type action func(context.Context, string) error

type AppProps struct {
	OpenURL  action
	OpenPath action
	Reveal   action
}

type request struct {
	label  string
	target string
	run    action
}

type launchState struct {
	pending *request
	status  string
}

type LaunchButtonProps struct {
	ID        string
	Request   request
	Disabled  bool
	OnRequest func(request)
}

var LaunchButton = kitex.FC("LaunchButton", func(p LaunchButtonProps) kitex.Node {
	return gfx.Button(gfx.ButtonProps{
		ID:       p.ID,
		Style:    styles.Button,
		Disabled: p.Disabled,
		OnPress:  func() { p.OnRequest(p.Request) },
	}, kitex.Text(p.Request.label))
})

var App = kitex.FC("ResourceLauncher", func(p AppProps) kitex.Node {
	path, setPath := kitex.UseState(defaultPath)
	state, setState := kitex.UseState(launchState{
		status: "Choose a resource to send a request to your desktop.",
	})
	current := state()
	pending := current.pending
	kitex.UseAsyncEffect(func(ctx context.Context) {
		if pending == nil {
			return
		}
		err := pending.run(ctx, pending.target)
		if ctx.Err() != nil {
			return
		}
		status := pending.label + ": request sent."
		if err != nil {
			status = pending.label + ": " + err.Error()
		}
		setState(launchState{status: status})
	}, pending)

	submit := func(r request) {
		if state().pending != nil {
			return
		}
		if r.target == "" {
			setState(launchState{status: "Enter a local path."})
			return
		}
		setState(launchState{
			pending: &r,
			status:  r.label + ": sending request…",
		})
	}

	localPath := path()
	card := gfx.View(gfx.ViewProps{Style: styles.Card},
		gfx.View(gfx.ViewProps{Style: styles.Title},
			kitex.Text("Resource launcher"),
		),
		gfx.View(gfx.ViewProps{Style: styles.Detail},
			kitex.Text(docsURL),
		),
		LaunchButton.Props(LaunchButtonProps{
			ID: "open-url",
			Request: request{
				label:  "Open documentation",
				target: docsURL,
				run:    p.OpenURL,
			},
			Disabled:  pending != nil,
			OnRequest: submit,
		}),
		gfx.View(gfx.ViewProps{Style: styles.Label},
			kitex.Text("Local path (absolute or relative)"),
		),
		gfx.TextInput(gfx.TextInputProps{
			ID:              "local-path",
			Value:           localPath,
			AccessibleLabel: "Local path",
			Style:           styles.Field,
			OnChange:        setPath,
		}),
		gfx.View(gfx.ViewProps{Style: styles.Row},
			LaunchButton.Props(LaunchButtonProps{
				ID: "open-path",
				Request: request{
					label:  "Open path",
					target: localPath,
					run:    p.OpenPath,
				},
				Disabled:  pending != nil,
				OnRequest: submit,
			}),
			LaunchButton.Props(LaunchButtonProps{
				ID: "reveal-path",
				Request: request{
					label:  "Reveal path",
					target: localPath,
					run:    p.Reveal,
				},
				Disabled:  pending != nil,
				OnRequest: submit,
			}),
		),
		gfx.View(gfx.ViewProps{ID: "status", Style: styles.Status},
			kitex.Text(current.status),
		),
	)
	return gfx.View(gfx.ViewProps{Style: styles.Page}, card)
})

func main() {
	preview.Run("Resource launcher", width, height, App.Props(AppProps{
		OpenURL:  open.URLContext,
		OpenPath: open.PathContext,
		Reveal:   open.RevealContext,
	}))
}
