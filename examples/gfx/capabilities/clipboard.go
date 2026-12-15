package main

import (
	"context"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/gfx"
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

// ClipboardTabProps configures ClipboardTab.
type ClipboardTabProps struct {
	Store     *capabilitiesStore
	Clipboard gfx.Clipboard
}

// ClipboardTab is the clipboard workbench: text actions and MIME payloads.
var ClipboardTab = kitex.FC("ClipboardTab", func(p ClipboardTabProps) kitex.Node {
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

	return kitex.Fragment(
		ClipboardCard.Props(ClipboardCardProps{Ops: ops}),
		MIMECard.Props(MIMECardProps{Ops: ops, PasteInfo: pasteInfo()}),
	)
})

// useClipboardOps is the hook that tracks the status of clipboard calls.
func useClipboardOps(p ClipboardTabProps) clipboardOps {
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
		items, err := ops.Service.ListFormats(ctx).Await(ctx)
		if err != nil {
			ops.Fail("List formats")(err)
			return
		}
		if ctx.Err() != nil {
			return
		}
		result := strings.Join(items, "\n")
		if len(items) == 0 {
			result = "No formats available."
		}
		setFormats(result)
		ops.Done(
			"Updated the clipboard format list.",
			fmt.Sprintf("listed %d format(s)", len(items)),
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

	return gfx.View.Style(s.Column,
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
	Ops       clipboardOps
	PasteInfo string
}

// MIMECard writes and reads MIME payloads and shows the last paste event.
var MIMECard = kitex.FC("MIMECard", func(p MIMECardProps) kitex.Node {
	s := formStyle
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

	writeMIME := kitex.UseAsync(func(ctx context.Context) {
		mime := strings.TrimSpace(mimeType())
		if mime == "" {
			ops.Reject("Enter a MIME type.")
			return
		}
		if !ops.Begin("Writing " + mime) {
			return
		}
		payload := []byte(mimeData())
		_, err := ops.Service.Write(ctx, mime, payload).Await(ctx)
		if err != nil {
			ops.Fail("Write MIME")(err)
			return
		}
		if ctx.Err() != nil {
			return
		}
		ops.Done(
			fmt.Sprintf("Wrote %s to the clipboard.", mime),
			fmt.Sprintf("wrote %s (%d bytes)", mime, len(payload)),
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
			gfx.View.Style(controlStyle.Wrap,
				kitex.Map(presets, func(c chipSpec, _ int) kitex.Node {
					return ChipButton.Props(ChipButtonProps{Key: c.ID, Spec: c})
				}),
			),
		),
		gfx.TextInput(gfx.TextInputProps{
			ID:              "clip-mime",
			Value:           mimeType(),
			Placeholder:     "text/html",
			AccessibleLabel: "MIME type",
			Style:           s.Field,
			OnChange:        setMIMEType,
		}),
		gfx.TextInput(gfx.TextInputProps{
			ID:              "clip-mime-data",
			Value:           mimeData(),
			Placeholder:     "MIME payload",
			AccessibleLabel: "MIME payload",
			Style:           s.Field,
			OnChange:        setMIMEData,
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
		gfx.View(gfx.ViewProps{ID: "clip-mime-output", Style: s.Well},
			gfx.View.Style(s.Output,
				kitex.Text(mimeOutput()),
			),
		),
		gfx.View.Style(s.Divider),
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
