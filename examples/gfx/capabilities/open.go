package main

import (
	"context"

	"github.com/masterkeysrd/kite/core/promise"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/platform/open"
)

const (
	openDocsURL     = "https://masterkeysrd.github.io/kite/"
	openRepoURL     = "https://github.com/masterkeysrd/kite"
	openDefaultPath = "README.md"
)

type openRequest struct {
	label    string
	target   string
	emptyMsg string
	run      openAction
}

func (r openRequest) execute(ctx context.Context) (promise.None, error) {
	return promise.None{}, r.run(ctx, r.target)
}

type openLaunchState struct {
	pending *openRequest
	status  string
	failed  bool
}

// OpenCardProps configures OpenCard.
type OpenCardProps struct {
	Store   *capabilitiesStore
	Actions hostActions
}

// OpenCard is the launcher card that sends open requests to the desktop.
var OpenCard = kitex.FC("OpenCard", func(p OpenCardProps) kitex.Node {
	openURLFn := p.Actions.OpenURL
	if openURLFn == nil {
		openURLFn = open.URLContext
	}
	openPathFn := p.Actions.OpenPath
	if openPathFn == nil {
		openPathFn = open.PathContext
	}
	revealFn := p.Actions.RevealPath
	if revealFn == nil {
		revealFn = open.RevealContext
	}

	state, setState := kitex.UseState(openLaunchState{
		status: "Choose a resource to send a request to your desktop.",
	})

	win := gfx.UseWindow()
	current := state()
	pending := current.pending
	launch := kitex.UseAsync(func(ctx context.Context) {
		pending := state().pending
		if pending == nil {
			return
		}
		_, err := promise.New(ctx, pending.execute).Await(ctx)
		if ctx.Err() != nil {
			return
		}
		status := pending.label + ": request sent."
		failed := false
		if err != nil {
			status = pending.label + ": " + err.Error()
			failed = true
		}
		setState(openLaunchState{status: status, failed: failed})
		if p.Store == nil {
			return
		}
		logRequest := func() { p.Store.log("Launcher: " + status) }
		if win == nil {
			logRequest()
			return
		}
		_, _ = win.Update(ctx, logRequest).Await(ctx)
	})

	submit := func(r openRequest) {
		if state().pending != nil {
			return
		}
		if r.target == "" {
			setState(openLaunchState{status: r.emptyMsg, failed: true})
			return
		}
		setState(openLaunchState{
			pending: &r,
			status:  r.label + ": sending request…",
		})
		launch()
	}

	return Card.Props(CardProps{
		ID:    "card-open",
		Title: "Launcher",
		Tag:   Pill.Props(PillProps{Text: "platform/open", Muted: true}),
	},
		URLLauncher.Props(URLLauncherProps{
			Busy:     pending != nil,
			Run:      openURLFn,
			OnSubmit: submit,
		}),
		PathLauncher.Props(PathLauncherProps{
			Busy:     pending != nil,
			Open:     openPathFn,
			Reveal:   revealFn,
			OnSubmit: submit,
		}),
		Banner.Props(BannerProps{ID: "open-status", Text: current.status, Failed: current.failed}),
	)
})

// URLLauncherProps configures a URLLauncher.
type URLLauncherProps struct {
	Busy     bool
	Run      openAction
	OnSubmit func(openRequest)
}

// URLLauncher edits a URL and opens it in the default handler.
var URLLauncher = kitex.FC("URLLauncher", func(p URLLauncherProps) kitex.Node {
	s := formStyle

	targetURL, setTargetURL := kitex.UseState(openDocsURL)

	openURL := func() {
		p.OnSubmit(openRequest{
			label:    "Open documentation",
			target:   targetURL(),
			emptyMsg: "Enter a URL.",
			run:      p.Run,
		})
	}

	presets := disabledWhen(chipsOf(urlPresetChoices, "", setTargetURL), p.Busy)

	return kitex.Fragment(
		gfx.View.Style(s.Label,
			kitex.Text("URL (http, https, or mailto)"),
		),
		gfx.TextInput(gfx.TextInputProps{
			ID:              "open-url-input",
			Value:           targetURL(),
			AccessibleLabel: "Target URL",
			Style:           s.Field,
			OnChange:        setTargetURL,
		}),
		ButtonRow(
			Action.Props(ActionProps{
				ID:       "open-url",
				Label:    "Open documentation",
				Kind:     actionPrimary,
				Disabled: p.Busy,
				OnPress:  openURL,
			}),
			kitex.Map(presets, func(c chipSpec, _ int) kitex.Node {
				return ChipButton.Props(ChipButtonProps{Key: c.ID, Spec: c})
			}),
		),
	)
})

// PathLauncherProps configures a PathLauncher.
type PathLauncherProps struct {
	Busy     bool
	Open     openAction
	Reveal   openAction
	OnSubmit func(openRequest)
}

// PathLauncher edits a local path and opens or reveals it.
var PathLauncher = kitex.FC("PathLauncher", func(p PathLauncherProps) kitex.Node {
	s := formStyle

	localPath, setLocalPath := kitex.UseState(openDefaultPath)

	openPath := func() {
		p.OnSubmit(openRequest{
			label:    "Open path",
			target:   localPath(),
			emptyMsg: "Enter a local path.",
			run:      p.Open,
		})
	}

	revealPath := func() {
		p.OnSubmit(openRequest{
			label:    "Reveal path",
			target:   localPath(),
			emptyMsg: "Enter a local path.",
			run:      p.Reveal,
		})
	}

	presets := disabledWhen(chipsOf(pathPresetChoices, localPath(), setLocalPath), p.Busy)

	return kitex.Fragment(
		gfx.View.Style(s.Label,
			kitex.Text("Local path (absolute or relative)"),
		),
		gfx.TextInput(gfx.TextInputProps{
			ID:              "open-local-path",
			Value:           localPath(),
			AccessibleLabel: "Local path",
			Style:           s.Field,
			OnChange:        setLocalPath,
		}),
		ButtonRow(
			kitex.Map(presets, func(c chipSpec, _ int) kitex.Node {
				return ChipButton.Props(ChipButtonProps{Key: c.ID, Spec: c})
			}),
		),
		ButtonRow(
			Action.Props(ActionProps{
				ID:       "open-path",
				Label:    "Open path",
				Kind:     actionPrimary,
				Disabled: p.Busy,
				OnPress:  openPath,
			}),
			Action.Props(ActionProps{
				ID:       "open-reveal-path",
				Label:    "Reveal path",
				Disabled: p.Busy,
				OnPress:  revealPath,
			}),
		),
	)
})

var urlPresetChoices = []choice[string]{
	{"open-preset-url-docs", "Kite Docs", openDocsURL},
	{"open-preset-url-repo", "GitHub Repo", openRepoURL},
}

var pathPresetChoices = []choice[string]{
	{"open-preset-readme", "README.md", "README.md"},
	{"open-preset-gomod", "go.mod", "go.mod"},
	{"open-preset-docs", "docs/gfx/services.md", "docs/gfx/services.md"},
}
