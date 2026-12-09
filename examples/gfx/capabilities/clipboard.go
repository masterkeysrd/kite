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

type ClipboardSectionProps struct {
	Store     *capabilitiesStore
	Styles    Styles
	Clipboard gfx.Clipboard
	Compact   bool
}

var ClipboardSection = kitex.FC("ClipboardSection", func(p ClipboardSectionProps) kitex.Node {
	s := p.Styles
	hostClipboard := gfx.UseClipboard()
	service := p.Clipboard
	if service == nil {
		service = hostClipboard
	}

	draft, setDraft := kitex.UseState(initialClipboardDraft)
	pasted, setPasted := kitex.UseState(clipboardNoText)
	formats, setFormats := kitex.UseState(clipboardNoFormats)
	mimeType, setMIMEType := kitex.UseState(initialMIMEType)
	mimeData, setMIMEData := kitex.UseState(initialMIMEData)
	mimeOutput, setMIMEOutput := kitex.UseState(clipboardNoMIMEData)
	pasteTarget, setPasteTarget := kitex.UseState("")
	pasteEventInfo, setPasteEventInfo := kitex.UseState(clipboardNoPasteEvent)
	status, setStatus := kitex.UseState(clipboardOperationStatus{Message: clipboardReady})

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
			setPasteEventInfo(summary)
			if p.Store != nil {
				p.Store.log("Clipboard: paste event -> " + summary)
			}
		})
		return sub.Cancel
	})

	begin := func(action string) bool {
		if status().Busy {
			return false
		}
		if service == nil {
			msg := "Clipboard provider unavailable on this host."
			setStatus(clipboardOperationStatus{Message: msg, Failed: true})
			if p.Store != nil {
				p.Store.log("Clipboard: " + msg)
			}
			return false
		}
		setStatus(clipboardOperationStatus{Message: action + "…", Busy: true})
		return true
	}
	done := func(message, logDetail string) {
		setStatus(clipboardOperationStatus{Message: message})
		if p.Store != nil {
			p.Store.log("Clipboard: " + logDetail)
		}
	}
	fail := func(action string) func(error) {
		return func(err error) {
			message := fmt.Sprintf("%s failed: %v", action, err)
			setStatus(clipboardOperationStatus{Message: message, Failed: true})
			if p.Store != nil {
				p.Store.log("Clipboard: " + message)
			}
		}
	}

	copyText := func() {
		if !begin("Copying text") {
			return
		}
		text := draft()
		service.WriteText(text).Then(func(struct{}) {
			done("Copied text to the clipboard.", fmt.Sprintf("copied text (%d runes)", utf8.RuneCountInString(text)))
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
			done("Read text from the clipboard.", fmt.Sprintf("read text (%d bytes)", len(text)))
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
			done("Updated the clipboard format list.", fmt.Sprintf("listed %d format(s)", len(items)))
		}, fail("List formats"))
	}
	writeMIME := func() {
		mime := strings.TrimSpace(mimeType())
		if mime == "" {
			setStatus(clipboardOperationStatus{Message: "Enter a MIME type.", Failed: true})
			return
		}
		if !begin("Writing " + mime) {
			return
		}
		payload := []byte(mimeData())
		service.Write(mime, payload).Then(func(struct{}) {
			done(fmt.Sprintf("Wrote %s to the clipboard.", mime), fmt.Sprintf("wrote %s (%d bytes)", mime, len(payload)))
		}, fail("Write MIME"))
	}
	readMIME := func() {
		mime := strings.TrimSpace(mimeType())
		if mime == "" {
			setStatus(clipboardOperationStatus{Message: "Enter a MIME type.", Failed: true})
			return
		}
		if !begin("Reading " + mime) {
			return
		}
		service.Read(mime).Then(func(data []byte) {
			setMIMEOutput(formatMIMEPayload(mime, data))
			done(fmt.Sprintf("Read %s from the clipboard.", mime), fmt.Sprintf("read %s (%d bytes)", mime, len(data)))
		}, fail("Read MIME"))
	}

	curStatus := status()
	feedbackStyle := s.StatusBanner
	if curStatus.Failed {
		feedbackStyle = s.ErrorBanner
	}

	providerPill := "OS Clipboard"
	providerStyle := s.Pill
	if service == nil {
		providerPill = "Unavailable"
		providerStyle = s.PillMuted
	}

	mimePresets := []struct {
		id     string
		mime   string
		sample string
	}{
		{"clip-preset-html", "text/html", "<b>Hello</b> from <i>Kite</i>!"},
		{"clip-preset-json", "application/json", `{"framework":"kite","port":"gfx"}`},
		{"clip-preset-plain", "text/plain", "Plain text MIME payload"},
		{"clip-preset-png", "image/png", ""},
	}
	presetBtns := make([]kitex.Node, 0, len(mimePresets))
	for _, pr := range mimePresets {
		preset := pr
		chipStyle := s.Chip
		if strings.TrimSpace(mimeType()) == preset.mime {
			chipStyle = s.ChipActive
		}
		presetBtns = append(presetBtns, gfx.Button(gfx.ButtonProps{
			ID:    preset.id,
			Style: chipStyle,
			OnPress: func() {
				setMIMEType(preset.mime)
				if preset.sample != "" {
					setMIMEData(preset.sample)
				}
			},
		}, kitex.Text(preset.mime)))
	}

	primaryCard := gfx.View(gfx.ViewProps{ID: "card-clipboard", Style: s.Card},
		gfx.View(gfx.ViewProps{Style: s.CardHeader},
			gfx.View(gfx.ViewProps{Style: s.CardTitle}, kitex.Text("Clipboard")),
			gfx.View(gfx.ViewProps{ID: "clip-provider-pill", Style: providerStyle}, kitex.Text(providerPill)),
		),
		gfx.View(gfx.ViewProps{Style: s.Body},
			kitex.Text("Copy a draft, paste text, or inspect MIME formats currently on the OS clipboard."),
		),
		gfx.View(gfx.ViewProps{Style: s.Label}, kitex.Text("Text to copy")),
		gfx.TextInput(gfx.TextInputProps{
			ID:              "clip-draft",
			Value:           draft(),
			AccessibleLabel: "Text to copy",
			Style:           s.Field,
			OnChange:        setDraft,
		}),
		gfx.View(gfx.ViewProps{Style: s.WrapRow},
			gfx.Button(gfx.ButtonProps{
				ID:       "clip-copy",
				Style:    s.Primary,
				Disabled: curStatus.Busy,
				OnPress:  copyText,
			}, kitex.Text("Copy text")),
			gfx.Button(gfx.ButtonProps{
				ID:       "clip-paste",
				Style:    s.Quiet,
				Disabled: curStatus.Busy,
				OnPress:  pasteText,
			}, kitex.Text("Paste text")),
			gfx.Button(gfx.ButtonProps{
				ID:       "clip-list",
				Style:    s.Quiet,
				Disabled: curStatus.Busy,
				OnPress:  listFormats,
			}, kitex.Text("List formats")),
		),
		gfx.View(gfx.ViewProps{ID: "clip-status", Style: feedbackStyle},
			kitex.Text(curStatus.Message),
		),
		gfx.View(gfx.ViewProps{Style: s.Results},
			gfx.View(gfx.ViewProps{Style: style.S().MinWidth(style.Px(0))},
				gfx.View(gfx.ViewProps{Style: s.Label}, kitex.Text("Last pasted text")),
				gfx.View(gfx.ViewProps{ID: "clip-pasted", Style: s.Well},
					gfx.View(gfx.ViewProps{Style: s.Output}, kitex.Text(pasted())),
				),
			),
			gfx.View(gfx.ViewProps{Style: style.S().MinWidth(style.Px(0))},
				gfx.View(gfx.ViewProps{Style: s.Label}, kitex.Text("Detected formats")),
				gfx.View(gfx.ViewProps{ID: "clip-formats", Style: s.Well},
					gfx.View(gfx.ViewProps{Style: s.Output}, kitex.Text(formats())),
				),
			),
		),
	)

	if p.Compact {
		return primaryCard
	}

	mimeCard := gfx.View(gfx.ViewProps{ID: "card-clipboard-mime", Style: s.Card},
		gfx.View(gfx.ViewProps{Style: s.CardHeader},
			gfx.View(gfx.ViewProps{Style: s.CardTitle}, kitex.Text("MIME & Paste Inspector")),
			gfx.View(gfx.ViewProps{Style: s.PillMuted}, kitex.Text("Rich Payloads")),
		),
		gfx.View(gfx.ViewProps{Style: s.Body},
			kitex.Text("Write and read arbitrary MIME payloads, or paste into the input below to inspect ClipboardEvent items."),
		),
		gfx.View(gfx.ViewProps{Style: s.WrapRow},
			gfx.View(gfx.ViewProps{Style: s.ContextHint}, kitex.Text("Preset:")),
			gfx.View(gfx.ViewProps{Style: s.WrapRow}, presetBtns...),
		),
		gfx.View(gfx.ViewProps{Style: s.Results},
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
		),
		gfx.View(gfx.ViewProps{Style: s.WrapRow},
			gfx.Button(gfx.ButtonProps{
				ID:       "clip-write-mime",
				Style:    s.Quiet,
				Disabled: curStatus.Busy,
				OnPress:  writeMIME,
			}, kitex.Text("Write MIME")),
			gfx.Button(gfx.ButtonProps{
				ID:       "clip-read-mime",
				Style:    s.Quiet,
				Disabled: curStatus.Busy,
				OnPress:  readMIME,
			}, kitex.Text("Read MIME")),
		),
		gfx.View(gfx.ViewProps{Style: s.Label}, kitex.Text("MIME read output")),
		gfx.View(gfx.ViewProps{ID: "clip-mime-output", Style: s.Well},
			gfx.View(gfx.ViewProps{Style: s.Output}, kitex.Text(mimeOutput())),
		),
		gfx.View(gfx.ViewProps{Style: s.Divider}),
		gfx.View(gfx.ViewProps{Style: s.Label}, kitex.Text("Paste event inspector")),
		gfx.TextInput(gfx.TextInputProps{
			ID:              "clip-paste-target",
			Value:           pasteTarget(),
			Placeholder:     "Paste here (Ctrl+V / Cmd+V)",
			AccessibleLabel: "Paste event test input",
			Style:           s.Field,
			OnChange:        setPasteTarget,
		}),
		gfx.View(gfx.ViewProps{ID: "clip-paste-event", Style: s.Well},
			gfx.View(gfx.ViewProps{Style: s.Output}, kitex.Text(pasteEventInfo())),
		),
	)

	return gfx.View(gfx.ViewProps{Style: s.Grid}, primaryCard, mimeCard)
})

func formatMIMEPayload(mime string, data []byte) string {
	if len(data) == 0 {
		return "Empty payload (0 bytes)."
	}
	if !strings.HasPrefix(strings.ToLower(mime), "image/") && utf8.Valid(data) {
		return fmt.Sprintf("%s (%d bytes):\n%s", mime, len(data), string(data))
	}
	previewLen := min(len(data), 24)
	return fmt.Sprintf("%s (%d binary bytes): %s", mime, len(data), hex.EncodeToString(data[:previewLen]))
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
