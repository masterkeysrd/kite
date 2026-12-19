package main

import (
	"context"
	"encoding/hex"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/masterkeysrd/kite/core/clipboard"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/ui"
	"github.com/masterkeysrd/kite/kitex"
)

const (
	initialClipboardDraft = "Hello from the Clipboard workbench."
	clipboardReady        = "Ready. The workbench has not accessed the clipboard."
	clipboardNoText       = "Pasted text will appear here."
	clipboardNoFormats    = "Select List formats to inspect the clipboard."
	clipboardNoMIMEData   = "Read MIME payload will appear here."
	clipboardNoPasteEvent = "Paste into any input (Ctrl+V / Cmd+V) to inspect MIME formats."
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

// ClipboardTabProps configures ClipboardTab.
type ClipboardTabProps struct {
	Store     *capabilitiesStore
	Clipboard gfx.Clipboard
}

// ClipboardTab is the clipboard workbench: text actions and MIME payloads.
var ClipboardTab = kitex.FC("ClipboardTab", func(p ClipboardTabProps) kitex.Node {
	pasteInfo, setPasteInfo := kitex.UseState(clipboardNoPasteEvent)
	ops := useClipboardOps(p)

	getDoc := ui.UseDocument()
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
			for _, mime := range ce.Formats() {
				if !strings.HasPrefix(mime, "image/") {
					continue
				}
				ce.PreventDefault()
				ce.Read(mime).Then(func(data []byte) {
					setPasteInfo(summary + "\n" + formatMIMEPayload(mime, data))
				}, func(err error) {
					setPasteInfo(summary + "\n" + err.Error())
				})

				break
			}
			if p.Store != nil {
				p.Store.log("Clipboard: paste event -> " + summary)
			}
		})

		return sub.Cancel
	})

	return kitex.Fragment(
		ClipboardCard.Props(ClipboardCardProps{Ops: ops}),
		MIMECard.Props(MIMECardProps{Ops: ops, PasteInfo: pasteInfo()}),
	)
})

// useClipboardOps is the hook that tracks the status of clipboard calls.
func useClipboardOps(p ClipboardTabProps) clipboardOps {
	hostClipboard := ui.UseClipboard()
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
	Ops clipboardOps
}

// ClipboardCard copies a draft, pastes text and lists the clipboard formats.
var ClipboardCard = kitex.FC("ClipboardCard", func(p ClipboardCardProps) kitex.Node {
	s := formStyle
	ops := p.Ops

	draft, setDraft := kitex.UseState(initialClipboardDraft)
	pasted, setPasted := kitex.UseState(clipboardNoText)
	formats, setFormats := kitex.UseState(clipboardNoFormats)

	copyText := kitex.UseAsync(func(ctx context.Context) {
		if !ops.Begin("Copying text") {
			return
		}
		text := draft()
		_, err := ops.Service.WriteText(ctx, text).Await(ctx)
		if err != nil {
			ops.Fail("Copy")(err)
			return
		}
		if ctx.Err() != nil {
			return
		}
		ops.Done(
			"Copied text to the clipboard.",
			fmt.Sprintf("copied text (%d runes)", utf8.RuneCountInString(text)),
		)
	})

	pasteText := kitex.UseAsync(func(ctx context.Context) {
		if !ops.Begin("Reading text") {
			return
		}
		text, err := ops.Service.ReadText(ctx).Await(ctx)
		if err != nil {
			ops.Fail("Paste")(err)
			return
		}
		if ctx.Err() != nil {
			return
		}
		if text == "" {
			text = "Clipboard text is empty."
		}
		setPasted(text)
		ops.Done(
			"Read text from the clipboard.",
			fmt.Sprintf("read text (%d bytes)", len(text)),
		)
	})

	listFormats := kitex.UseAsync(func(ctx context.Context) {
		if !ops.Begin("Listing formats") {
			return
		}
		formats, err := ops.Service.ListFormats(ctx).Await(ctx)
		if err != nil {
			ops.Fail("List formats")(err)
			return
		}
		if ctx.Err() != nil {
			return
		}
		result := strings.Join(formats, "\n")
		if len(formats) == 0 {
			result = "No formats available."
		}
		setFormats(result)
		ops.Done(
			"Updated the clipboard format list.",
			fmt.Sprintf("listed %d format(s)", len(formats)),
		)
	})

	provider := Pill.Props(PillProps{ID: "clip-provider-pill", Text: "OS Clipboard"})
	if ops.Service == nil {
		provider = Pill.Props(PillProps{
			ID:    "clip-provider-pill",
			Text:  "Unavailable",
			Muted: true,
		})
	}

	return Card.Props(CardProps{ID: "card-clipboard", Title: "Text", Tag: provider},
		ui.Box.Style(s.Label,
			kitex.Text("Text to copy"),
		),
		ui.TextInput(ui.TextInputProps{
			ID:              "clip-draft",
			Value:           draft(),
			AccessibleLabel: "Text to copy",
			Style:           s.Field,
			OnChange:        setDraft,
		}),
		ButtonRow(
			Action.Props(ActionProps{
				ID:       "clip-copy",
				Label:    "Copy text",
				Kind:     actionPrimary,
				Disabled: ops.Status.Busy,
				OnPress:  copyText,
			}),
			Action.Props(ActionProps{
				ID:       "clip-paste",
				Label:    "Paste text",
				Disabled: ops.Status.Busy,
				OnPress:  pasteText,
			}),
			Action.Props(ActionProps{
				ID:       "clip-list",
				Label:    "List formats",
				Disabled: ops.Status.Busy,
				OnPress:  listFormats,
			}),
		),
		Banner.Props(BannerProps{
			ID:     "clip-status",
			Text:   ops.Status.Message,
			Failed: ops.Status.Failed,
		}),
		OutputWell.Props(OutputWellProps{
			Label: "Last pasted text",
			ID:    "clip-pasted",
			Text:  pasted(),
		}),
		OutputWell.Props(OutputWellProps{
			Label: "Detected formats",
			ID:    "clip-formats",
			Text:  formats(),
		}),
	)
})

// OutputWellProps configures an OutputWell.
type OutputWellProps struct {
	Label string
	ID    string
	Text  string
}

// OutputWell is a labelled well that shows read-only clipboard output.
var OutputWell = kitex.FC("OutputWell", func(p OutputWellProps) kitex.Node {
	s := formStyle

	return ui.Box.Style(s.Column,
		ui.Box.Style(s.Label,
			kitex.Text(p.Label),
		),
		ui.Box(ui.BoxProps{ID: p.ID, Style: s.Well},
			ui.Box.Style(s.Output,
				kitex.Text(p.Text),
			),
		),
	)
})

// MIMECardProps configures a MIMECard.
type MIMECardProps struct {
	Ops       clipboardOps
	PasteInfo string
}

// MIMECard writes and reads MIME payloads and shows the last paste event.
var MIMECard = kitex.FC("MIMECard", func(p MIMECardProps) kitex.Node {
	s := formStyle
	ops := p.Ops

	mimeType, setMIMEType := kitex.UseState(initialMIMEType)
	mimeData, setMIMEData := kitex.UseState(initialMIMEData)
	plain, setPlain := kitex.UseState("Hello from Kite!")
	mimeOutput, setMIMEOutput := kitex.UseState(clipboardNoMIMEData)

	applyPreset := func(preset mimePreset) {
		setMIMEType(preset.mime)
		if preset.sample != "" {
			setMIMEData(preset.sample)
		}
	}

	writeMIME := kitex.UseAsync(func(ctx context.Context) {
		mime := strings.TrimSpace(mimeType())
		if mime == "" {
			ops.Reject("Enter a MIME type.")
			return
		}
		if !ops.Begin("Writing " + mime) {
			return
		}
		item := clipboard.Item{mime: []byte(mimeData())}
		if mime == "text/html" {
			item["text/plain"] = []byte(plain())
		}
		kept, err := ops.Service.Write(ctx, item).Await(ctx)
		if err != nil {
			ops.Fail("Write MIME")(err)
			return
		}
		if ctx.Err() != nil {
			return
		}
		ops.Done(
			fmt.Sprintf("Wrote %s to the clipboard.", strings.Join(kept, ", ")),
			"wrote "+strings.Join(kept, ", "),
		)
	})

	readMIME := kitex.UseAsync(func(ctx context.Context) {
		mime := strings.TrimSpace(mimeType())
		if mime == "" {
			ops.Reject("Enter a MIME type.")
			return
		}
		if !ops.Begin("Reading " + mime) {
			return
		}
		data, err := ops.Service.Read(ctx, mime).Await(ctx)
		if err != nil {
			ops.Fail("Read MIME")(err)
			return
		}
		if ctx.Err() != nil {
			return
		}
		setMIMEOutput(formatMIMEPayload(mime, data))
		ops.Done(
			fmt.Sprintf("Read %s from the clipboard.", mime),
			fmt.Sprintf("read %s (%d bytes)", mime, len(data)),
		)
	})

	presets := mimePresetChips(mimeType(), applyPreset)

	return Card.Props(CardProps{ID: "card-clipboard-mime", Title: "MIME & paste"},
		ControlRow.Props(ControlRowProps{Label: "Preset:"},
			ui.Box.Style(controlStyle.Wrap,
				kitex.Map(presets, func(c chipSpec, _ int) kitex.Node {
					return ChipButton.Props(ChipButtonProps{Key: c.ID, Spec: c})
				}),
			),
		),
		ui.TextInput(ui.TextInputProps{
			ID:              "clip-mime",
			Value:           mimeType(),
			Placeholder:     "text/html",
			AccessibleLabel: "MIME type",
			Style:           s.Field,
			OnChange:        setMIMEType,
		}),
		ui.TextInput(ui.TextInputProps{
			ID:              "clip-mime-data",
			Value:           mimeData(),
			Placeholder:     "MIME payload",
			AccessibleLabel: "MIME payload",
			Style:           s.Field,
			OnChange:        setMIMEData,
		}),
		kitex.If(strings.TrimSpace(mimeType()) == "text/html", func() kitex.Node {
			return ui.TextInput(ui.TextInputProps{
				ID:              "clip-plain-fallback",
				Value:           plain(),
				Placeholder:     "Plain text fallback",
				AccessibleLabel: "Plain text fallback",
				Style:           s.Field,
				OnChange:        setPlain,
			})
		}),
		ButtonRow(
			Action.Props(ActionProps{
				ID:       "clip-write-mime",
				Label:    "Write MIME",
				Disabled: ops.Status.Busy,
				OnPress:  writeMIME,
			}),
			Action.Props(ActionProps{
				ID:       "clip-read-mime",
				Label:    "Read MIME",
				Disabled: ops.Status.Busy,
				OnPress:  readMIME,
			}),
		),
		ui.Box(ui.BoxProps{ID: "clip-mime-output", Style: s.Well},
			ui.Box.Style(s.Output,
				kitex.Text(mimeOutput()),
			),
		),
		ui.Box.Style(s.Divider),
		PasteInspector.Props(PasteInspectorProps{Info: p.PasteInfo}),
	)
})

// PasteInspectorProps configures PasteInspector.
type PasteInspectorProps struct {
	Info string
}

// PasteInspector provides an input to paste into and shows the paste event.
var PasteInspector = kitex.FC("PasteInspector", func(p PasteInspectorProps) kitex.Node {
	s := formStyle

	target, setTarget := kitex.UseState("")

	return kitex.Fragment(
		ui.Box.Style(s.Label,
			kitex.Text("Paste event inspector"),
		),
		ui.TextInput(ui.TextInputProps{
			ID:              "clip-paste-target",
			Value:           target(),
			Placeholder:     "Paste here (Ctrl+V / Cmd+V)",
			AccessibleLabel: "Paste event test input",
			Style:           s.Field,
			OnChange:        setTarget,
		}),
		ui.Box(ui.BoxProps{ID: "clip-paste-event", Style: s.Well},
			ui.Box.Style(s.Output,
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
	keys := ce.Formats()
	if len(keys) == 0 {
		return "Paste event received with 0 formats."
	}

	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		if data, loaded := ce.Item[k]; loaded {
			parts = append(parts, fmt.Sprintf("%s (%d B)", k, len(data)))
		} else {
			parts = append(parts, k)
		}
	}
	summary := "Formats: " + strings.Join(parts, ", ")
	if txt := ce.Text(); txt != "" {
		summary += "\nText: " + txt
	}

	return summary
}
