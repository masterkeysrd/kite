package main

import (
	"encoding/hex"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/kitex"
)

const (
	initialClipboardDraft = "Hello from the Clipboard workbench."
	clipboardReady        = "Ready. The workbench has not accessed the clipboard."
	clipboardNoText       = "Pasted text will appear here."
	clipboardNoFormats    = "Select List formats to inspect the clipboard."
	clipboardNoMIMEData   = "Read MIME payload will appear here."
	clipboardNoPasteEvent = "Paste into any input (Ctrl+V / Cmd+V) to inspect MIME items."
	initialMIMEType       = "text/html"
	initialMIMEData       = "<b>Hello</b> from <i>Kite</i>!"
)

type clipboardOperationStatus struct {
	Message string
	Busy    bool
	Failed  bool
}

// clipboardOps bundles the shared status and bookkeeping of clipboard calls.
type clipboardOps struct {
	Service gfx.Clipboard
	Status  clipboardOperationStatus
	Begin   func(action string) bool
	Done    func(message, logDetail string)
	Fail    func(action string) func(error)
	Reject  func(message string)
}

type ClipboardSectionProps struct {
	Store     *capabilitiesStore
	Styles    Styles
	Clipboard gfx.Clipboard
	Compact   bool
}

// ClipboardSection is the clipboard workbench; Compact shows only the text card.
var ClipboardSection = kitex.FC("ClipboardSection", func(p ClipboardSectionProps) kitex.Node {
	s := p.Styles

	pasteInfo, setPasteInfo := kitex.UseState(clipboardNoPasteEvent)
	ops := useClipboardOps(p)

	getDoc := gfx.UseDocument()
	kitex.UseEffectCleanup(func() func() {
		doc := getDoc()
		if doc == nil {
			return nil
		}
		sub := doc.AddEventListener(event.EventPaste, func(ev event.Event) {
			ce, ok := ev.(*gfx.ClipboardEvent)
			if !ok {
				return
			}
			summary := formatPasteEvent(ce)
			setPasteInfo(summary)
			if p.Store != nil {
				p.Store.log("Clipboard: paste event -> " + summary)
			}
		})

		return sub.Cancel
	})

	return kitex.IfElseFn(p.Compact,
		func() kitex.Node {
			return ClipboardCard.Props(ClipboardCardProps{Styles: s, Ops: ops})
		},
		func() kitex.Node {
			return gfx.View.Style(s.Grid,
				ClipboardCard.Props(ClipboardCardProps{Styles: s, Ops: ops}),
				MIMECard.Props(MIMECardProps{Styles: s, Ops: ops, PasteInfo: pasteInfo()}),
			)
		},
	)
})

// useClipboardOps is the hook that tracks the status of clipboard calls.
func useClipboardOps(p ClipboardSectionProps) clipboardOps {
	hostClipboard := gfx.UseClipboard()
	service := p.Clipboard
	if service == nil {
		service = hostClipboard
	}

	status, setStatus := kitex.UseState(clipboardOperationStatus{Message: clipboardReady})

	logLine := func(line string) {
		if p.Store != nil {
			p.Store.log("Clipboard: " + line)
		}
	}

	begin := func(action string) bool {
		if status().Busy {
			return false
		}
		if service == nil {
			msg := "Clipboard provider unavailable on this host."
			setStatus(clipboardOperationStatus{Message: msg, Failed: true})
			logLine(msg)

			return false
		}
		setStatus(clipboardOperationStatus{Message: action + "…", Busy: true})

		return true
	}

	done := func(message, logDetail string) {
		setStatus(clipboardOperationStatus{Message: message})
		logLine(logDetail)
	}

	fail := func(action string) func(error) {
		return func(err error) {
			message := fmt.Sprintf("%s failed: %v", action, err)
			setStatus(clipboardOperationStatus{Message: message, Failed: true})
			logLine(message)
		}
	}

	reject := func(message string) {
		setStatus(clipboardOperationStatus{Message: message, Failed: true})
	}

	return clipboardOps{
		Service: service,
		Status:  status(),
		Begin:   begin,
		Done:    done,
		Fail:    fail,
		Reject:  reject,
	}
}

// ClipboardCardProps configures a ClipboardCard.
type ClipboardCardProps struct {
	Styles Styles
	Ops    clipboardOps
}

// ClipboardCard copies a draft, pastes text and lists the clipboard formats.
var ClipboardCard = kitex.FC("ClipboardCard", func(p ClipboardCardProps) kitex.Node {
	s := p.Styles
	ops := p.Ops

	draft, setDraft := kitex.UseState(initialClipboardDraft)
	pasted, setPasted := kitex.UseState(clipboardNoText)
	formats, setFormats := kitex.UseState(clipboardNoFormats)

	copyText := func() {
		if !ops.Begin("Copying text") {
			return
		}
		text := draft()
		ops.Service.WriteText(text).Then(func(struct{}) {
			ops.Done(
				"Copied text to the clipboard.",
				fmt.Sprintf("copied text (%d runes)", utf8.RuneCountInString(text)),
			)
		}, ops.Fail("Copy"))
	}

	pasteText := func() {
		if !ops.Begin("Reading text") {
			return
		}
		ops.Service.ReadText().Then(func(text string) {
			if text == "" {
				text = "Clipboard text is empty."
			}
			setPasted(text)
			ops.Done(
				"Read text from the clipboard.",
				fmt.Sprintf("read text (%d bytes)", len(text)),
			)
		}, ops.Fail("Paste"))
	}

	listFormats := func() {
		if !ops.Begin("Listing formats") {
			return
		}
		ops.Service.ListFormats().Then(func(items []string) {
			result := strings.Join(items, "\n")
			if len(items) == 0 {
				result = "No formats available."
			}
			setFormats(result)
			ops.Done(
				"Updated the clipboard format list.",
				fmt.Sprintf("listed %d format(s)", len(items)),
			)
		}, ops.Fail("List formats"))
	}

	feedbackStyle := s.StatusBanner
	if ops.Status.Failed {
		feedbackStyle = s.ErrorBanner
	}

	providerPill := "OS Clipboard"
	providerStyle := s.Pill
	if ops.Service == nil {
		providerPill = "Unavailable"
		providerStyle = s.PillMuted
	}

	return gfx.View(gfx.ViewProps{ID: "card-clipboard", Style: s.Card},
		CardHeader.Props(CardHeaderProps{
			Styles: s,
			Title:  "Clipboard",
			Pill: gfx.View(gfx.ViewProps{ID: "clip-provider-pill", Style: providerStyle},
				kitex.Text(providerPill),
			),
		}),
		gfx.View.Style(s.Body,
			kitex.Text("Copy a draft, paste text, or inspect MIME formats currently on "+
				"the OS clipboard."),
		),
		gfx.View.Style(s.Label,
			kitex.Text("Text to copy"),
		),
		gfx.TextInput(gfx.TextInputProps{
			ID:              "clip-draft",
			Value:           draft(),
			AccessibleLabel: "Text to copy",
			Style:           s.Field,
			OnChange:        setDraft,
		}),
		ClipboardActions.Props(ClipboardActionsProps{
			Styles:  s,
			Busy:    ops.Status.Busy,
			OnCopy:  copyText,
			OnPaste: pasteText,
			OnList:  listFormats,
		}),
		gfx.View(gfx.ViewProps{ID: "clip-status", Style: feedbackStyle},
			kitex.Text(ops.Status.Message),
		),
		gfx.View.Style(s.Results,
			OutputWell.Props(OutputWellProps{
				Styles: s,
				Label:  "Last pasted text",
				ID:     "clip-pasted",
				Text:   pasted(),
			}),
			OutputWell.Props(OutputWellProps{
				Styles: s,
				Label:  "Detected formats",
				ID:     "clip-formats",
				Text:   formats(),
			}),
		),
	)
})

// ClipboardActionsProps configures ClipboardActions.
type ClipboardActionsProps struct {
	Styles  Styles
	Busy    bool
	OnCopy  func()
	OnPaste func()
	OnList  func()
}

// ClipboardActions is the row of copy, paste and list-formats buttons.
var ClipboardActions = kitex.FC("ClipboardActions", func(p ClipboardActionsProps) kitex.Node {
	s := p.Styles

	return gfx.View.Style(s.WrapRow,
		gfx.Button(gfx.ButtonProps{
			ID:       "clip-copy",
			Style:    s.Primary,
			Disabled: p.Busy,
			OnPress:  p.OnCopy,
		},
			kitex.Text("Copy text"),
		),
		gfx.Button(gfx.ButtonProps{
			ID:       "clip-paste",
			Style:    s.Quiet,
			Disabled: p.Busy,
			OnPress:  p.OnPaste,
		},
			kitex.Text("Paste text"),
		),
		gfx.Button(gfx.ButtonProps{
			ID:       "clip-list",
			Style:    s.Quiet,
			Disabled: p.Busy,
			OnPress:  p.OnList,
		},
			kitex.Text("List formats"),
		),
	)
})

// OutputWellStyle holds the styles for OutputWell.
type OutputWellStyle struct {
	Column style.Style
}

var outputWellStyle = OutputWellStyle{
	Column: style.S().MinWidth(style.Px(0)),
}

// OutputWellProps configures an OutputWell.
type OutputWellProps struct {
	Styles Styles
	Label  string
	ID     string
	Text   string
}

// OutputWell is a labelled well that shows read-only clipboard output.
var OutputWell = kitex.FC("OutputWell", func(p OutputWellProps) kitex.Node {
	s := p.Styles
	l := outputWellStyle

	return gfx.View.Style(l.Column,
		gfx.View.Style(s.Label,
			kitex.Text(p.Label),
		),
		gfx.View(gfx.ViewProps{ID: p.ID, Style: s.Well},
			gfx.View.Style(s.Output,
				kitex.Text(p.Text),
			),
		),
	)
})

// MIMECardProps configures a MIMECard.
type MIMECardProps struct {
	Styles    Styles
	Ops       clipboardOps
	PasteInfo string
}

// MIMECard writes and reads MIME payloads and shows the last paste event.
var MIMECard = kitex.FC("MIMECard", func(p MIMECardProps) kitex.Node {
	s := p.Styles
	ops := p.Ops

	mimeType, setMIMEType := kitex.UseState(initialMIMEType)
	mimeData, setMIMEData := kitex.UseState(initialMIMEData)
	mimeOutput, setMIMEOutput := kitex.UseState(clipboardNoMIMEData)

	applyPreset := func(preset mimePreset) {
		setMIMEType(preset.mime)
		if preset.sample != "" {
			setMIMEData(preset.sample)
		}
	}

	writeMIME := func() {
		mime := strings.TrimSpace(mimeType())
		if mime == "" {
			ops.Reject("Enter a MIME type.")
			return
		}
		if !ops.Begin("Writing " + mime) {
			return
		}
		payload := []byte(mimeData())
		ops.Service.Write(mime, payload).Then(func(struct{}) {
			ops.Done(
				fmt.Sprintf("Wrote %s to the clipboard.", mime),
				fmt.Sprintf("wrote %s (%d bytes)", mime, len(payload)),
			)
		}, ops.Fail("Write MIME"))
	}

	readMIME := func() {
		mime := strings.TrimSpace(mimeType())
		if mime == "" {
			ops.Reject("Enter a MIME type.")
			return
		}
		if !ops.Begin("Reading " + mime) {
			return
		}
		ops.Service.Read(mime).Then(func(data []byte) {
			setMIMEOutput(formatMIMEPayload(mime, data))
			ops.Done(
				fmt.Sprintf("Read %s from the clipboard.", mime),
				fmt.Sprintf("read %s (%d bytes)", mime, len(data)),
			)
		}, ops.Fail("Read MIME"))
	}

	presets := mimePresetChips(mimeType(), applyPreset)

	return gfx.View(gfx.ViewProps{ID: "card-clipboard-mime", Style: s.Card},
		CardHeader.Props(CardHeaderProps{
			Styles: s,
			Title:  "MIME & Paste Inspector",
			Pill: gfx.View.Style(s.PillMuted,
				kitex.Text("Rich Payloads"),
			),
		}),
		gfx.View.Style(s.Body,
			kitex.Text("Write and read arbitrary MIME payloads, or paste into the input "+
				"below to inspect ClipboardEvent items."),
		),
		MIMEFields.Props(MIMEFieldsProps{
			Styles:  s,
			Type:    mimeType(),
			Data:    mimeData(),
			Presets: presets,
			OnType:  setMIMEType,
			OnData:  setMIMEData,
		}),
		gfx.View.Style(s.WrapRow,
			gfx.Button(gfx.ButtonProps{
				ID:       "clip-write-mime",
				Style:    s.Quiet,
				Disabled: ops.Status.Busy,
				OnPress:  writeMIME,
			},
				kitex.Text("Write MIME"),
			),
			gfx.Button(gfx.ButtonProps{
				ID:       "clip-read-mime",
				Style:    s.Quiet,
				Disabled: ops.Status.Busy,
				OnPress:  readMIME,
			},
				kitex.Text("Read MIME"),
			),
		),
		gfx.View.Style(s.Label,
			kitex.Text("MIME read output"),
		),
		gfx.View(gfx.ViewProps{ID: "clip-mime-output", Style: s.Well},
			gfx.View.Style(s.Output,
				kitex.Text(mimeOutput()),
			),
		),
		gfx.View.Style(s.Divider),
		PasteInspector.Props(PasteInspectorProps{Styles: s, Info: p.PasteInfo}),
	)
})

// MIMEFieldsProps configures MIMEFields.
type MIMEFieldsProps struct {
	Styles  Styles
	Type    string
	Data    string
	Presets []chipSpec
	OnType  func(string)
	OnData  func(string)
}

// MIMEFields edits the MIME type and payload and offers preset types.
var MIMEFields = kitex.FC("MIMEFields", func(p MIMEFieldsProps) kitex.Node {
	s := p.Styles

	return kitex.Fragment(
		ControlRow.Props(ControlRowProps{Styles: s, Label: "Preset:"},
			gfx.View.Style(s.WrapRow,
				kitex.Map(p.Presets, func(c chipSpec, _ int) kitex.Node {
					return ChipButton.Props(ChipButtonProps{Key: c.ID, Styles: s, Spec: c})
				}),
			),
		),
		gfx.View.Style(s.Results,
			gfx.TextInput(gfx.TextInputProps{
				ID:              "clip-mime",
				Value:           p.Type,
				Placeholder:     "text/html",
				AccessibleLabel: "MIME type",
				Style:           s.Field,
				OnChange:        p.OnType,
			}),
			gfx.TextInput(gfx.TextInputProps{
				ID:              "clip-mime-data",
				Value:           p.Data,
				Placeholder:     "MIME payload",
				AccessibleLabel: "MIME payload",
				Style:           s.Field,
				OnChange:        p.OnData,
			}),
		),
	)
})

// PasteInspectorProps configures PasteInspector.
type PasteInspectorProps struct {
	Styles Styles
	Info   string
}

// PasteInspector provides an input to paste into and shows the paste event.
var PasteInspector = kitex.FC("PasteInspector", func(p PasteInspectorProps) kitex.Node {
	s := p.Styles

	target, setTarget := kitex.UseState("")

	return kitex.Fragment(
		gfx.View.Style(s.Label,
			kitex.Text("Paste event inspector"),
		),
		gfx.TextInput(gfx.TextInputProps{
			ID:              "clip-paste-target",
			Value:           target(),
			Placeholder:     "Paste here (Ctrl+V / Cmd+V)",
			AccessibleLabel: "Paste event test input",
			Style:           s.Field,
			OnChange:        setTarget,
		}),
		gfx.View(gfx.ViewProps{ID: "clip-paste-event", Style: s.Well},
			gfx.View.Style(s.Output,
				kitex.Text(p.Info),
			),
		),
	)
})

type mimePreset struct {
	id     string
	mime   string
	sample string
}

var mimePresets = []mimePreset{
	{"clip-preset-html", "text/html", "<b>Hello</b> from <i>Kite</i>!"},
	{"clip-preset-json", "application/json", `{"framework":"kite","port":"gfx"}`},
	{"clip-preset-plain", "text/plain", "Plain text MIME payload"},
	{"clip-preset-png", "image/png", ""},
}

func mimePresetChips(current string, apply func(mimePreset)) []chipSpec {
	chips := make([]chipSpec, len(mimePresets))
	for i, preset := range mimePresets {
		chips[i] = chipSpec{
			ID:     preset.id,
			Label:  preset.mime,
			Active: strings.TrimSpace(current) == preset.mime,
			OnPress: func() {
				apply(preset)
			},
		}
	}

	return chips
}

func formatMIMEPayload(mime string, data []byte) string {
	if len(data) == 0 {
		return "Empty payload (0 bytes)."
	}
	if !strings.HasPrefix(strings.ToLower(mime), "image/") && utf8.Valid(data) {
		return fmt.Sprintf("%s (%d bytes):\n%s", mime, len(data), string(data))
	}
	previewLen := min(len(data), 24)

	return fmt.Sprintf(
		"%s (%d binary bytes): %s",
		mime, len(data), hex.EncodeToString(data[:previewLen]),
	)
}

func formatPasteEvent(ce *gfx.ClipboardEvent) string {
	if ce == nil || len(ce.Items) == 0 {
		return "Paste event received with 0 items."
	}
	keys := make([]string, 0, len(ce.Items))
	for k := range ce.Items {
		keys = append(keys, k)
	}
	slices.Sort(keys)

	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s (%d B)", k, len(ce.Items[k])))
	}
	summary := "Items: " + strings.Join(parts, ", ")
	if txt := ce.Text(); txt != "" {
		summary += "\nText: " + txt
	}

	return summary
}
