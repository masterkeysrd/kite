package main

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/masterkeysrd/kite/core/blob"
	"github.com/masterkeysrd/kite/core/clipboard"
	"github.com/masterkeysrd/kite/core/dom"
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
	clipboardNoChange     = "Copy in any app to see a clipboardchange event."
	clipboardNoHTML       = "Read text/html to compare sanitized and unsanitized markup."
	initialMIMEType       = "text/html"
	initialMIMEData       = "<b>Hello</b> from <i>Kite</i>!"
	htmlMIME              = "text/html"

	// delayedReadWait outlasts the five second transient activation window of
	// the strict clipboard policy, so the read it delays is rejected.
	delayedReadWait = 6 * time.Second

	// changeIDPreviewBytes is how many leading bytes of a change ID the
	// workbench shows.
	changeIDPreviewBytes = 4
)

type clipboardOperationStatus struct {
	Message string
	Busy    bool
	Failed  bool
}

// clipboardHost describes how the program configured the app clipboard.
type clipboardHost struct {
	// Strict reports that the app runs the W3C permission policy
	// (-strict-clipboard).
	Strict bool
	// Pause waits for d or until ctx ends. Nil waits on the real clock.
	Pause func(ctx context.Context, d time.Duration) error
}

// clipboardOps bundles the shared status and bookkeeping of clipboard calls.
type clipboardOps struct {
	Service gfx.Clipboard
	Strict  bool
	Status  clipboardOperationStatus
	Begin   func(action string) bool
	Done    func(message, logDetail string)
	Fail    func(action string) func(error)
	Reject  func(message string)
	Log     func(line string)
	Pause   func(ctx context.Context, d time.Duration) error
}

// changeView is the latest clipboardchange the workbench has seen.
type changeView struct {
	Seen   bool
	Types  []string
	ID     [16]byte
	Events int
}

// ClipboardTabProps configures ClipboardTab.
type ClipboardTabProps struct {
	Store     *capabilitiesStore
	Clipboard gfx.Clipboard
	Host      clipboardHost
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
			if image := pastedImage(ce); image != nil {
				ce.PreventDefault()
				data, err := image.Bytes()
				if err != nil {
					setPasteInfo(summary + "\n" + err.Error())
				} else {
					setPasteInfo(summary + "\n" + formatMIMEPayload(image.Type(), data))
				}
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
		ChangeCard.Props(ChangeCardProps{Ops: ops}),
		SanitizeCard.Props(SanitizeCardProps{Ops: ops}),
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

	pause := p.Host.Pause
	if pause == nil {
		pause = waitFor
	}

	return clipboardOps{
		Service: service,
		Strict:  p.Host.Strict,
		Status:  status(),
		Begin:   begin,
		Done:    done,
		Fail:    fail,
		Reject:  reject,
		Log:     logLine,
		Pause:   pause,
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
		if err := ops.Service.WriteText(text).Wait(ctx); err != nil {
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
		text, err := ops.Service.ReadText().Await(ctx)
		if err != nil && !errors.Is(err, dom.NotFoundError) {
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
		items, err := ops.Service.Read().Await(ctx)
		if err != nil {
			ops.Fail("List formats")(err)
			return
		}
		formats := clipboardFormats(items)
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
		kept := []string{mime}
		data := map[string]clipboard.ItemData{
			clipboardType(mime): clipboard.StringData(mimeData()),
		}
		if mime == "text/html" {
			data["text/plain"] = clipboard.StringData(plain())
			kept = append(kept, "text/plain")
		}
		item, err := clipboard.NewItem(data)
		if err != nil {
			ops.Fail("Write MIME")(err)

			return
		}
		if err := ops.Service.Write(item).Wait(ctx); err != nil {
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
		data, err := readClipboardType(ctx, ops.Service, mime, clipboard.ReadOptions{})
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

// ChangeCardProps configures a ChangeCard.
type ChangeCardProps struct {
	Ops clipboardOps
}

// ChangeCard shows the latest clipboardchange event of the window clipboard.
var ChangeCard = kitex.FC("ChangeCard", func(p ChangeCardProps) kitex.Node {
	ops := p.Ops

	change, setChange := kitex.UseState(changeView{})

	kitex.UseEffectCleanup(func() func() {
		if ops.Service == nil {
			return nil
		}

		sub := ops.Service.AddEventListener(event.EventClipboardChange, func(ev event.Event) {
			ce, ok := ev.(*event.ClipboardChangeEvent)
			if !ok {
				return
			}

			next, fresh := nextChange(change(), ce)
			if !fresh {
				return
			}

			setChange(next)
			ops.Log(formatChangeLog(next))
		})

		return sub.Cancel
	}, ops.Service)

	watch := Pill.Props(PillProps{ID: "clip-change-pill", Text: "Watching"})
	if ops.Service == nil {
		watch = Pill.Props(PillProps{ID: "clip-change-pill", Text: "Unavailable", Muted: true})
	}

	return Card.Props(CardProps{ID: "card-clipboard-change", Title: "clipboardchange", Tag: watch},
		OutputWell.Props(OutputWellProps{
			Label: "Latest change",
			ID:    "clip-change",
			Text:  formatChange(change()),
		}),
	)
})

// SanitizeCardProps configures a SanitizeCard.
type SanitizeCardProps struct {
	Ops clipboardOps
}

// htmlModeChoices picks whether HTML reads skip the clipboard sanitizer.
var htmlModeChoices = []choice[bool]{
	{"clip-html-sanitized", "Sanitized", false},
	{"clip-html-unsanitized", "Unsanitized", true},
}

// SanitizeCard compares sanitized and unsanitized HTML reads and shows the
// permission policy rejecting a read that outlives its user activation.
var SanitizeCard = kitex.FC("SanitizeCard", func(p SanitizeCardProps) kitex.Node {
	s := formStyle
	ops := p.Ops

	unsanitized, setUnsanitized := kitex.UseState(false)
	htmlOutput, setHTMLOutput := kitex.UseState(clipboardNoHTML)

	readHTML := kitex.UseAsync(func(ctx context.Context) {
		mode := htmlModeName(unsanitized())
		if !ops.Begin("Reading " + mode + " " + htmlMIME) {
			return
		}

		data, err := readClipboardType(ctx, ops.Service, htmlMIME, htmlReadOptions(unsanitized()))
		if err != nil {
			ops.Fail("Read HTML")(err)

			return
		}

		if ctx.Err() != nil {
			return
		}

		setHTMLOutput(formatMIMEPayload(htmlMIME, data))
		ops.Done(
			fmt.Sprintf("Read %s %s from the clipboard.", mode, htmlMIME),
			fmt.Sprintf("read %s %s (%d bytes)", mode, htmlMIME, len(data)),
		)
	})

	compareHTML := kitex.UseAsync(func(ctx context.Context) {
		if !ops.Begin("Comparing " + htmlMIME) {
			return
		}

		safe, err := readClipboardType(ctx, ops.Service, htmlMIME, htmlReadOptions(false))
		if err != nil {
			ops.Fail("Compare HTML")(err)

			return
		}

		raw, err := readClipboardType(ctx, ops.Service, htmlMIME, htmlReadOptions(true))
		if err != nil {
			ops.Fail("Compare HTML")(err)

			return
		}

		if ctx.Err() != nil {
			return
		}

		setHTMLOutput(formatHTMLComparison(safe, raw))
		ops.Done(
			"Compared sanitized and unsanitized "+htmlMIME+".",
			fmt.Sprintf("compared %s (%d B vs %d B)", htmlMIME, len(safe), len(raw)),
		)
	})

	delayedRead := kitex.UseAsync(func(ctx context.Context) {
		if !ops.Begin("Waiting " + delayedReadWait.String() + " before reading") {
			return
		}

		if err := ops.Pause(ctx, delayedReadWait); err != nil {
			ops.Fail("Delayed read")(err)

			return
		}

		_, err := ops.Service.ReadText().Await(ctx)
		if err != nil && !errors.Is(err, dom.NotFoundError) {
			ops.Fail("Delayed read")(err)

			return
		}

		if ctx.Err() != nil {
			return
		}

		ops.Done(
			"Delayed read succeeded after "+delayedReadWait.String()+".",
			"delayed read succeeded after "+delayedReadWait.String(),
		)
	})

	modes := chipsOf(htmlModeChoices, unsanitized(), setUnsanitized)

	policy := Pill.Props(PillProps{ID: "clip-policy-pill", Text: "Trusted app", Muted: true})
	if ops.Strict {
		policy = Pill.Props(PillProps{ID: "clip-policy-pill", Text: "Strict W3C"})
	}

	return Card.Props(CardProps{ID: "card-clipboard-policy", Title: "Sanitizing", Tag: policy},
		ControlRow.Props(ControlRowProps{Label: "HTML read:"},
			ui.Box.Style(controlStyle.Wrap,
				kitex.Map(modes, func(c chipSpec, _ int) kitex.Node {
					return ChipButton.Props(ChipButtonProps{Key: c.ID, Spec: c})
				}),
			),
		),
		ButtonRow(
			Action.Props(ActionProps{
				ID:       "clip-read-html",
				Label:    "Read HTML",
				Kind:     actionPrimary,
				Disabled: ops.Status.Busy,
				OnPress:  readHTML,
			}),
			Action.Props(ActionProps{
				ID:       "clip-compare-html",
				Label:    "Compare HTML",
				Disabled: ops.Status.Busy,
				OnPress:  compareHTML,
			}),
		),
		OutputWell.Props(OutputWellProps{
			Label: "HTML read result",
			ID:    "clip-html-output",
			Text:  htmlOutput(),
		}),
		ui.Box.Style(s.Divider),
		ui.Box.Style(s.Label,
			kitex.Text("Strict mode: a read that waits past the 5s user activation window fails."),
		),
		ButtonRow(
			Action.Props(ActionProps{
				ID:       "clip-delayed-read",
				Label:    "Delayed read (6s)",
				Disabled: ops.Status.Busy,
				OnPress:  delayedRead,
			}),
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

// clipboardType names mime as a clipboard item type. The clipboard only
// carries a few well-known types, so any other MIME type travels as a
// "web " custom format.
func clipboardType(mime string) string {
	if clipboard.Supports(mime) {
		return mime
	}

	return clipboard.CustomType(mime)
}

// clipboardFormats lists the distinct types of items in clipboard order,
// without the "web " prefix.
func clipboardFormats(items []clipboard.Item) []string {
	var formats []string
	for _, item := range items {
		for _, typ := range item.Types() {
			typ, _ = clipboard.ParseCustomType(typ)
			if !slices.Contains(formats, typ) {
				formats = append(formats, typ)
			}
		}
	}

	return formats
}

// htmlReadOptions selects whether a read skips the HTML sanitizer.
func htmlReadOptions(unsanitized bool) clipboard.ReadOptions {
	if unsanitized {
		return clipboard.ReadOptions{Unsanitized: []string{htmlMIME}}
	}

	return clipboard.ReadOptions{}
}

// htmlModeName names the read mode for status messages.
func htmlModeName(unsanitized bool) string {
	if unsanitized {
		return "unsanitized"
	}

	return "sanitized"
}

// formatHTMLComparison lays the two HTML reads out one after the other.
func formatHTMLComparison(sanitized, unsanitized []byte) string {
	verdict := "The sanitizer left the markup unchanged."
	if string(sanitized) != string(unsanitized) {
		verdict = "The sanitizer changed the markup."
	}

	return fmt.Sprintf(
		"%s\n\nSanitized:\n%s\n\nUnsanitized:\n%s",
		verdict, sanitized, unsanitized,
	)
}

// waitFor blocks for d or until ctx ends.
func waitFor(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()

	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// nextChange folds ce into cur. It reports false for a change ID the
// workbench has already shown, such as a repeat delivery of the same change.
func nextChange(cur changeView, ce *event.ClipboardChangeEvent) (changeView, bool) {
	id := ce.ChangeIDBytes()
	if cur.Seen && cur.ID == id {
		return cur, false
	}

	return changeView{
		Seen:   true,
		Types:  ce.Types(),
		ID:     id,
		Events: cur.Events + 1,
	}, true
}

// shortChangeID shows the leading bytes of a change ID in hex.
func shortChangeID(id [16]byte) string {
	return hex.EncodeToString(id[:changeIDPreviewBytes])
}

// formatChange describes the latest clipboardchange for the status well.
func formatChange(view changeView) string {
	if !view.Seen {
		return clipboardNoChange
	}

	types := "none"
	if len(view.Types) > 0 {
		types = strings.Join(view.Types, ", ")
	}

	return fmt.Sprintf(
		"Types: %s\nChange ID: %s…\nEvents: %d",
		types, shortChangeID(view.ID), view.Events,
	)
}

// formatChangeLog is the event log line of a clipboardchange.
func formatChangeLog(view changeView) string {
	return fmt.Sprintf(
		"clipboardchange %s… (%s)",
		shortChangeID(view.ID), strings.Join(view.Types, ", "),
	)
}

// readClipboardType reads the payload of mime from the first item holding it.
func readClipboardType(
	ctx context.Context,
	board gfx.Clipboard,
	mime string,
	opts clipboard.ReadOptions,
) ([]byte, error) {
	items, err := board.ReadWith(opts).Await(ctx)
	if err != nil {
		return nil, err
	}

	name := clipboardType(mime)
	for _, item := range items {
		if !item.HasType(name) {
			continue
		}

		blob, err := item.GetType(name).Await(ctx)
		if err != nil {
			return nil, err
		}

		return blob.Bytes()
	}

	return nil, fmt.Errorf("%w: the clipboard has no %s", dom.NotFoundError, mime)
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
	data := ce.ClipboardData()
	types := data.Types()
	if len(types) == 0 {
		return "Paste event received with 0 formats."
	}

	parts := make([]string, 0, len(types))
	for _, typ := range types {
		if typ == "Files" {
			parts = append(parts, fmt.Sprintf("Files (%d)", len(data.Files())))

			continue
		}

		parts = append(parts, fmt.Sprintf("%s (%d B)", typ, len(data.GetData(typ))))
	}

	summary := "Formats: " + strings.Join(parts, ", ")
	if txt := data.GetData("text/plain"); txt != "" {
		summary += "\nText: " + txt
	}

	return summary
}

// pastedImage returns the first image file of a paste, or nil.
func pastedImage(ce *gfx.ClipboardEvent) *blob.File {
	for _, file := range ce.ClipboardData().Files() {
		if strings.HasPrefix(file.Type(), "image/") {
			return file
		}
	}

	return nil
}
