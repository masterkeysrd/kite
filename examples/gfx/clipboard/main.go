package main

import (
	"fmt"
	"strings"

	"github.com/masterkeysrd/kite/core/promise"
	"github.com/masterkeysrd/kite/examples/gfx/demoutil"
	"github.com/masterkeysrd/kite/examples/gfx/internal/preview"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/platform/clipboard"
)

const (
	windowWidth  = 620
	windowHeight = 430
	initialDraft = "Hello from the Clipboard workbench."
	ready        = "Ready. The workbench has not accessed the clipboard."
	noText       = "Pasted text will appear here."
	noFormats    = "Select List formats to inspect the clipboard."
)

type Styles struct {
	Page    style.Style
	Card    style.Style
	Eyebrow style.Style
	Title   style.Style
	Muted   style.Style
	Label   style.Style
	Field   style.Style
	Actions style.Style
	Action  style.Style
	Status  style.Style
	Error   style.Style
	Results style.Style
	Well    style.Style
	Output  style.Style
}

var (
	actionDisabled = style.S().Background(demoutil.Muted).Opacity(0.6)
	statusStyle    = style.S().
			Color(demoutil.AccentHover).
			Background(demoutil.AccentSoft).
			Border(style.BorderRounded(1, style.Hex("#bae6fd"), 7)).
			Padding(7, 12).
			Margin(12, 0, 16, 0).
			Media(demoutil.DarkQuery, style.S().
				Color(style.Hex("#7dd3fc")).
				Background(style.RGBA(56, 189, 248, 26)).
				Border(style.BorderRounded(1, style.RGBA(56, 189, 248, 64), 7)))
)

var styles = Styles{
	Page:    demoutil.PageStyle.Padding(26),
	Card:    demoutil.PanelCardStyle,
	Eyebrow: demoutil.EyebrowStyle,
	Title:   demoutil.TitleStyle,
	Muted:   demoutil.MutedStyle.MarginBottom(14),
	Label: style.S().
		FontSize(14).
		FontWeight(style.FontWeightBold),
	Field: style.S().
		Display(style.DisplayBlock).
		Width(style.Pct(100)).
		Margin(4, 0, 10, 0),
	Actions: style.S().
		Display(style.DisplayFlex).
		ColumnGap(8),
	Action: demoutil.PrimaryButtonStyle.
		Padding(7, 13).
		Disabled(&actionDisabled),
	Status: statusStyle,
	Error: statusStyle.
		Color(style.Hex("#b91c1c")).
		Background(style.Hex("#fef2f2")).
		Border(style.BorderRounded(1, style.Hex("#fecaca"), 7)).
		Media(demoutil.DarkQuery, style.S().
			Color(style.Hex("#fca5a5")).
			Background(style.RGBA(239, 68, 68, 32)).
			Border(style.BorderRounded(1, style.RGBA(239, 68, 68, 70), 7))),
	Results: style.S().
		Display(style.DisplayGrid).
		GridTemplateColumns(style.Fr(1), style.Fr(1)).
		GridColumnGap(12),
	Well: demoutil.StageStyle.
		Height(style.Px(84)).
		Padding(8).
		MarginTop(4).
		Border(style.BorderRounded(1, demoutil.Line, 7)).
		OverflowY(style.OverflowAuto).
		OverflowX(style.OverflowHidden).
		ScrollbarY(true).
		Media(demoutil.DarkQuery, style.S().
			Background(demoutil.DarkSubtleBg).
			Border(style.BorderRounded(1, demoutil.DarkLine, 7))),
	Output: style.S().
		FontFamily("monospace").
		FontSize(13).
		WhiteSpace(style.WhiteSpacePreWrap),
}

type clipboardService interface {
	WriteText(string) *promise.Promise[struct{}]
	ReadText() *promise.Promise[string]
	ListFormats() *promise.Promise[[]string]
}

var _ clipboardService = (*clipboard.SystemClipboard)(nil)

type AppProps struct {
	Clipboard clipboardService
}

type ActionProps struct {
	ID       string
	Label    string
	Disabled bool
	OnPress  func()
}

var Action = kitex.FC("ClipboardAction", func(p ActionProps) kitex.Node {
	return gfx.Button(gfx.ButtonProps{
		ID:       p.ID,
		Style:    styles.Action,
		Disabled: p.Disabled,
		OnPress:  p.OnPress,
	}, kitex.Text(p.Label))
})

type ReadoutProps struct {
	ID    string
	Label string
	Value string
}

var Readout = kitex.FC("ClipboardReadout", func(p ReadoutProps) kitex.Node {
	return gfx.View(gfx.ViewProps{},
		gfx.View(gfx.ViewProps{Style: styles.Label}, kitex.Text(p.Label)),
		gfx.View(gfx.ViewProps{ID: p.ID, Style: styles.Well},
			gfx.View(gfx.ViewProps{Style: styles.Output}, kitex.Text(p.Value)),
		),
	)
})

type operationStatus struct {
	Message string
	Busy    bool
	Failed  bool
}

type workbenchState struct {
	Draft       string
	Pasted      string
	Formats     string
	Status      operationStatus
	SetDraft    func(string)
	CopyText    func()
	PasteText   func()
	ListFormats func()
}

func useClipboard(service clipboardService) workbenchState {
	draft, setDraft := kitex.UseState(initialDraft)
	pasted, setPasted := kitex.UseState(noText)
	formats, setFormats := kitex.UseState(noFormats)
	status, setStatus := kitex.UseState(operationStatus{Message: ready})

	begin := func(action string) bool {
		if status().Busy {
			return false
		}
		setStatus(operationStatus{Message: action + "…", Busy: true})
		return true
	}
	done := func(message string) {
		setStatus(operationStatus{Message: message})
	}
	fail := func(action string) func(error) {
		return func(err error) {
			message := fmt.Sprintf("%s failed: %v", action, err)
			setStatus(operationStatus{Message: message, Failed: true})
		}
	}

	copyText := func() {
		if !begin("Copying text") {
			return
		}
		service.WriteText(draft()).Then(func(struct{}) {
			done("Copied text to the clipboard.")
		}, fail("Copy"))
	}
	pasteText := func() {
		if !begin("Reading text") {
			return
		}
		service.ReadText().Then(func(text string) {
			if text == "" {
				text = "Clipboard text is empty."
			}
			setPasted(text)
			done("Read text from the clipboard.")
		}, fail("Paste"))
	}
	listFormats := func() {
		if !begin("Listing formats") {
			return
		}
		service.ListFormats().Then(func(items []string) {
			result := strings.Join(items, "\n")
			if len(items) == 0 {
				result = "No formats available."
			}
			setFormats(result)
			done("Updated the clipboard format list.")
		}, fail("List formats"))
	}

	return workbenchState{
		Draft:       draft(),
		Pasted:      pasted(),
		Formats:     formats(),
		Status:      status(),
		SetDraft:    setDraft,
		CopyText:    copyText,
		PasteText:   pasteText,
		ListFormats: listFormats,
	}
}

var App = kitex.FC("ClipboardWorkbench", func(p AppProps) kitex.Node {
	workbench := useClipboard(p.Clipboard)
	feedback := styles.Status
	if workbench.Status.Failed {
		feedback = styles.Error
	}

	card := gfx.View(gfx.ViewProps{Style: styles.Card},
		gfx.View(gfx.ViewProps{Style: styles.Eyebrow},
			kitex.Text("SYSTEM TOOLS   /   CLIPBOARD"),
		),
		gfx.View(gfx.ViewProps{Style: styles.Title},
			kitex.Text("Clipboard workbench"),
		),
		gfx.View(gfx.ViewProps{Style: styles.Muted},
			kitex.Text("Copy a draft, preview pasted text, or inspect MIME formats."),
		),
		gfx.View(gfx.ViewProps{Style: styles.Label},
			kitex.Text("Text to copy"),
		),
		gfx.TextInput(gfx.TextInputProps{
			ID:              "draft",
			Value:           workbench.Draft,
			AccessibleLabel: "Text to copy",
			Style:           styles.Field,
			OnChange:        workbench.SetDraft,
		}),
		gfx.View(gfx.ViewProps{Style: styles.Actions},
			Action.Props(ActionProps{
				ID:       "copy",
				Label:    "Copy text",
				Disabled: workbench.Status.Busy,
				OnPress:  workbench.CopyText,
			}),
			Action.Props(ActionProps{
				ID:       "paste",
				Label:    "Paste text",
				Disabled: workbench.Status.Busy,
				OnPress:  workbench.PasteText,
			}),
			Action.Props(ActionProps{
				ID:       "list",
				Label:    "List formats",
				Disabled: workbench.Status.Busy,
				OnPress:  workbench.ListFormats,
			}),
		),
		gfx.View(gfx.ViewProps{ID: "status", Style: feedback},
			kitex.Text(workbench.Status.Message),
		),
		gfx.View(gfx.ViewProps{Style: styles.Results},
			Readout.Props(ReadoutProps{
				ID:    "pasted",
				Label: "Last pasted text",
				Value: workbench.Pasted,
			}),
			Readout.Props(ReadoutProps{
				ID:    "formats",
				Label: "Last detected formats",
				Value: workbench.Formats,
			}),
		),
	)
	return gfx.View(gfx.ViewProps{Style: styles.Page}, card)
})

func main() {
	app := App.Props(AppProps{Clipboard: clipboard.New()})
	preview.Run("Clipboard workbench", windowWidth, windowHeight, app)
}
