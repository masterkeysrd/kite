package uv

import (
	"fmt"
	"log/slog"
	"strconv"
	"strings"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/key"
	kitelog "github.com/masterkeysrd/kite/core/log"
	"github.com/masterkeysrd/kite/term/backend"
	"github.com/masterkeysrd/kite/term/style"
)

func translateEvent(ev uv.Event) (out backend.RawEvent) {
	switch e := ev.(type) {
	case uv.KeyPressEvent:
		return &backend.RawKeyEvent{Key: normalizeTerminalKey(uv.Key(e))}
	case uv.KeyReleaseEvent:
		return &backend.RawKeyEvent{Key: normalizeTerminalKey(uv.Key(e)), Up: true}
	case uv.WindowSizeEvent:
		return &backend.RawResizeEvent{
			Width:  e.Width,
			Height: e.Height,
		}
	case uv.MouseClickEvent:
		me := backend.AcquireRawMouseEvent()
		me.X = e.X
		me.Y = e.Y
		me.Button = translateMouseButton(e.Button)
		me.Action = event.MouseDown
		me.Mod = translateModifiers(e.Mod)
		return me
	case uv.MouseReleaseEvent:
		me := backend.AcquireRawMouseEvent()
		me.X = e.X
		me.Y = e.Y
		me.Button = translateMouseButton(e.Button)
		me.Action = event.MouseUp
		me.Mod = translateModifiers(e.Mod)
		return me
	case uv.MouseMotionEvent:
		me := backend.AcquireRawMouseEvent()
		me.X = e.X
		me.Y = e.Y
		me.Button = translateMouseButton(e.Button)
		me.Action = event.MouseMove
		me.Mod = translateModifiers(e.Mod)
		return me
	case uv.MouseWheelEvent:
		m := e.Mouse()
		deltaX, deltaY := 0, 0
		switch m.Button {
		case uv.MouseWheelUp:
			deltaY = -1
		case uv.MouseWheelDown:
			deltaY = 1
		case uv.MouseWheelLeft:
			deltaX = -1
		case uv.MouseWheelRight:
			deltaX = 1
		}
		me := backend.AcquireRawMouseEvent()
		me.X = m.X
		me.Y = m.Y
		me.Action = event.MouseWheel
		me.DeltaX = deltaX
		me.DeltaY = deltaY
		me.Mod = translateModifiers(m.Mod)
		return me
	case uv.PasteEvent:
		return &backend.RawPasteEvent{
			Text: e.Content,
		}
	case *uv.PasteEvent:
		return &backend.RawPasteEvent{
			Text: e.Content,
		}
	case uv.ClipboardEvent:
		if ev, ok := translateClipboardEvent(e); ok {
			return ev
		}
	case *uv.ClipboardEvent:
		if ev, ok := translateClipboardEvent(*e); ok {
			return ev
		}
	case uv.FocusEvent:
		return &backend.RawFocusEvent{Focused: true}
	case *uv.FocusEvent:
		return &backend.RawFocusEvent{Focused: true}
	case uv.BlurEvent:
		return &backend.RawFocusEvent{Focused: false}
	case *uv.BlurEvent:
		return &backend.RawFocusEvent{Focused: false}
	case uv.ProgramStatusSupportEvent:
		return &backend.RawProgramStatusSupportEvent{}
	case *uv.ProgramStatusSupportEvent:
		return &backend.RawProgramStatusSupportEvent{}
	case uv.UnknownOscEvent:
		s := string(e)
		if kitelog.Enabled(slog.LevelDebug) {
			kitelog.Debug("UV: Received Unknown OSC", "raw", fmt.Sprintf("%q", s))
		}
		return parseOsc(s)
	case *uv.UnknownOscEvent:
		s := string(*e)
		if kitelog.Enabled(slog.LevelDebug) {
			kitelog.Debug("UV: Received Unknown OSC (ptr)", "raw", fmt.Sprintf("%q", s))
		}
		return parseOsc(s)
	case uv.UnknownCsiEvent:
		s := string(e)
		if kitelog.Enabled(slog.LevelDebug) {
			kitelog.Debug("UV: Received Unknown CSI", "raw", fmt.Sprintf("%q", s))
		}
		return &backend.RawUnknownEvent{Payload: prefixCSI + s}
	case uv.UnknownDcsEvent:
		s := string(e)
		if kitelog.Enabled(slog.LevelDebug) {
			kitelog.Debug("UV: Received Unknown DCS", "raw", fmt.Sprintf("%q", s))
		}
		return &backend.RawUnknownEvent{Payload: prefixDCS + s}
	case uv.UnknownApcEvent:
		s := string(e)
		return &backend.RawUnknownEvent{Payload: prefixAPC + s}
	case uv.UnknownEvent:
		s := string(e)
		return &backend.RawUnknownEvent{Payload: prefixUNK + s}
	case uv.BackgroundColorEvent:
		scheme := style.ColorSchemeUnknown
		if e.Color != nil {
			scheme = style.ColorSchemeLight
			if e.IsDark() {
				scheme = style.ColorSchemeDark
			}
		}
		return &backend.RawColorSchemeEvent{Scheme: scheme}
	case uv.PixelSizeEvent:
		return &backend.RawUnknownEvent{Payload: e}
	case uv.ModeReportEvent:
		return &backend.RawUnknownEvent{Payload: ansi.ReportMode(e.Mode, e.Value)}
	case *uv.ModeReportEvent:
		return &backend.RawUnknownEvent{Payload: ansi.ReportMode(e.Mode, e.Value)}
	}

	if kitelog.Enabled(slog.LevelDebug) {
		kitelog.Debug("UV: Unhandled event type", "type", fmt.Sprintf("%T", ev), "val", fmt.Sprintf("%#v", ev))
	}
	return &backend.RawUnknownEvent{
		Payload: ev,
	}
}

func parseOsc(s string) backend.RawEvent {
	const escBEL = "\x07"

	// Strip ESC ] if present
	s = strings.TrimPrefix(s, escOSC)
	s = strings.TrimSuffix(s, escBEL)
	s = strings.TrimSuffix(s, escST)

	parts := strings.SplitN(s, ";", 2)
	code := 0
	data := ""
	if len(parts) == 2 {
		var err error
		code, err = strconv.Atoi(parts[0])
		if err != nil {
			kitelog.Warn("UV: Failed to parse OSC code", "raw", parts[0], "error", err)
		}
		data = parts[1]
	} else {
		data = s
	}

	return &backend.RawOscEvent{
		Code: code,
		Data: data,
	}
}

func normalizeTerminalKey(input uv.Key) key.Key {
	switch input.Code {
	case ansi.ETX, ansi.EOT, ansi.SYN, ansi.CAN:
		input.Code = 'a' + (input.Code - ansi.SOH)
		input.Mod |= uv.ModCtrl
		input.Text = ""
	}
	return key.Key{
		Code: input.Code, Text: input.Text, BaseCode: input.BaseCode,
		Mod: translateModifiers(input.Mod), IsRepeat: input.IsRepeat,
	}
}

func translateModifiers(mod uv.KeyMod) key.Mod {
	var m key.Mod
	if mod&uv.ModShift != 0 {
		m |= key.ModShift
	}
	if mod&uv.ModCtrl != 0 {
		m |= key.ModCtrl
	}
	if mod&uv.ModAlt != 0 {
		m |= key.ModAlt
	}
	if mod&uv.ModMeta != 0 {
		m |= key.ModMeta
	}
	if mod&uv.ModSuper != 0 {
		m |= key.ModSuper
	}
	if mod&uv.ModHyper != 0 {
		m |= key.ModHyper
	}
	if mod&uv.ModCapsLock != 0 {
		m |= key.ModCapsLock
	}
	if mod&uv.ModNumLock != 0 {
		m |= key.ModNumLock
	}
	if mod&uv.ModScrollLock != 0 {
		m |= key.ModScrollLock
	}
	return m
}

func translateMouseButton(button uv.MouseButton) event.MouseButton {
	switch button {
	case uv.MouseLeft:
		return event.ButtonLeft
	case uv.MouseMiddle:
		return event.ButtonMiddle
	case uv.MouseRight:
		return event.ButtonRight
	default:
		return event.ButtonNone
	}
}

func translateClipboardEvent(e uv.ClipboardEvent) (backend.RawEvent, bool) {
	var selection rune
	switch e.Selection {
	case uv.PrimaryClipboard:
		selection = backend.PrimaryClipboard
	case uv.SystemClipboard:
		selection = backend.SystemClipboard
	case 0:
		selection = backend.UnknownClipboard
	default:
		if kitelog.Enabled(slog.LevelDebug) {
			kitelog.Debug("UV: Unknown clipboard selection", "selection", e.Selection)
		}
		return nil, false
	}
	return &backend.RawClipboardEvent{
		Selection: selection,
		Content:   e.Content,
	}, true
}
