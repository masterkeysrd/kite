package main

import (
	"fmt"
	"strings"

	"github.com/masterkeysrd/kite/core/promise"
	"github.com/masterkeysrd/kite/desktop"
	"github.com/masterkeysrd/kite/desktop/style"
	"github.com/masterkeysrd/kite/examples/desktop/internal/preview"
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
	accent         = style.Hex("#116f73")
	actionHover    = style.S().Background(style.Hex("#0a5559"))
	actionFocus    = style.S().Border(style.BorderRounded(2, style.Hex("#f1ae58"), 7))
	actionDisabled = style.S().Background(style.Hex("#526d72"))
	statusStyle    = style.S().
			Color(style.Hex("#305560")).
			Background(style.Hex("#e9f4f4")).
			Border(style.BorderRounded(1, style.Hex("#c9e1e1"), 7)).
			Padding(style.EdgesXY(12, 7)).
			Margin(style.EdgesTRBL(12, 0, 16, 0))
)

var styles = Styles{
	Page: style.S().
		Width(style.Percent(100)).
		Height(style.Percent(100)).
		Padding(style.EdgesAll(26)).
		Background(style.Hex("#edf3f5")).
		Color(style.Hex("#172f3a")),
	Card: style.S().
		Padding(style.EdgesAll(20)).
		Background(style.White).
		Border(style.BorderRounded(1, style.Hex("#c9d9df"), 14)).
		BoxShadow(style.BoxShadow{
			OffsetY: 5,
			Blur:    14,
			Color:   style.RGBA(23, 52, 64, 36),
		}),
	Eyebrow: style.S().
		FontSize(12).
		Color(accent).
		FontWeight(style.FontWeightBold),
	Title: style.S().
		FontSize(28).
		FontWeight(style.FontWeightBold),
	Muted: style.S().
		Color(style.Hex("#486670")).
		Margin(style.EdgesTRBL(0, 0, 14, 0)),
	Label: style.S().
		FontSize(14).
		FontWeight(style.FontWeightBold),
	Field: style.S().
		Display(style.DisplayBlock).
		Width(style.Percent(100)).
		Margin(style.EdgesTRBL(4, 0, 10, 0)),
	Actions: style.S().
		Display(style.DisplayFlex).
		Gap(style.Gap{Column: 8}),
	Action: style.S().
		Color(style.White).
		Background(accent).
		Border(style.BorderRounded(1, accent, 7)).
		Padding(style.EdgesXY(13, 7)).
		Hover(&actionHover).
		Focus(&actionFocus).
		Disabled(&actionDisabled),
	Status: statusStyle,
	Error: statusStyle.
		Color(style.Hex("#8a2923")).
		Background(style.Hex("#fcf0ed")).
		Border(style.BorderRounded(1, style.Hex("#eccbc5"), 7)),
	Results: style.S().
		Display(style.DisplayGrid).
		GridTemplateColumns([]style.GridTrackSize{style.Fr(1), style.Fr(1)}).
		GridGap(style.Gap{Column: 12}),
	Well: style.S().
		Height(style.Px(84)).
		Padding(style.EdgesAll(8)).
		Margin(style.EdgesTRBL(4, 0, 0, 0)).
		Background(style.Hex("#f5f8fa")).
		Border(style.BorderRounded(1, style.Hex("#dbe6e9"), 7)).
		ScrollbarY(true),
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
	return desktop.Button(desktop.ButtonProps{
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
	return desktop.View(desktop.ViewProps{},
		desktop.View(desktop.ViewProps{Style: styles.Label}, kitex.Text(p.Label)),
		desktop.ScrollView(desktop.ScrollViewProps{ID: p.ID, Style: styles.Well},
			desktop.View(desktop.ViewProps{Style: styles.Output}, kitex.Text(p.Value)),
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

	card := desktop.View(desktop.ViewProps{Style: styles.Card},
		desktop.View(desktop.ViewProps{Style: styles.Eyebrow},
			kitex.Text("SYSTEM TOOLS   /   CLIPBOARD"),
		),
		desktop.View(desktop.ViewProps{Style: styles.Title},
			kitex.Text("Clipboard workbench"),
		),
		desktop.View(desktop.ViewProps{Style: styles.Muted},
			kitex.Text("Copy a draft, preview pasted text, or inspect MIME formats."),
		),
		desktop.View(desktop.ViewProps{Style: styles.Label},
			kitex.Text("Text to copy"),
		),
		desktop.TextInput(desktop.TextInputProps{
			ID:              "draft",
			Value:           workbench.Draft,
			AccessibleLabel: "Text to copy",
			Style:           styles.Field,
			OnChange:        workbench.SetDraft,
		}),
		desktop.View(desktop.ViewProps{Style: styles.Actions},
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
		desktop.View(desktop.ViewProps{ID: "status", Style: feedback},
			kitex.Text(workbench.Status.Message),
		),
		desktop.View(desktop.ViewProps{Style: styles.Results},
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
	return desktop.View(desktop.ViewProps{Style: styles.Page}, card)
})

func main() {
	app := App.Props(AppProps{Clipboard: clipboard.New()})
	preview.Run("Clipboard workbench", windowWidth, windowHeight, app)
}
