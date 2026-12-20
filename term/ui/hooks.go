package ui

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	domhost "github.com/masterkeysrd/kite/internal/vdom"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/style"
)

// UseDocument resolves the component's document after mounting.
func UseDocument() func() dom.Document {
	get := kitex.UseHostResolver()
	return func() dom.Document {
		return domhost.DocumentOf(get())
	}
}

// UseElement resolves the component's host node after mounting.
func UseElement() func() dom.Node {
	get := kitex.UseHostNode()
	return func() dom.Node { n, _ := get().(dom.Node); return n }
}

// UseTerminal resolves the terminal associated with the component.
func UseTerminal() func() term.Terminal {
	getDoc := UseDocument()
	return func() term.Terminal {
		doc := getDoc()
		if doc == nil {
			return nil
		}
		return term.TerminalFrom(doc)
	}
}

// UseClipboard returns the W3C [term.Clipboard] of the terminal host, or nil
// while the component is unmounted. The same object is returned on every
// render.
func UseClipboard() term.Clipboard {
	getTerm := UseTerminal()
	cur, setCur := kitex.UseState(currentClipboard(getTerm()))
	kitex.UseEffectCleanup(func() func() {
		next := currentClipboard(getTerm())
		if (next == nil) != (cur() == nil) {
			setCur(next)
		}

		return nil
	})

	return cur()
}

// currentClipboard returns the clipboard of host, or nil without a host.
func currentClipboard(host term.Terminal) term.Clipboard {
	if host == nil {
		return nil
	}

	return host.Clipboard()
}

// UseFocus returns whether the referenced DOM element currently has focus.
func UseFocus(ref kitex.Ref[dom.Element]) bool {
	focused, setFocused := kitex.UseState(false)

	kitex.UseEffectCleanup(func() func() {
		el := ref.Current
		if el == nil {
			return nil
		}

		onFocus := func(e event.Event) {
			setFocused(true)
		}
		onBlur := func(e event.Event) {
			setFocused(false)
		}

		s1 := el.AddEventListener(event.EventFocus, onFocus)
		s2 := el.AddEventListener(event.EventBlur, onBlur)

		return func() {
			s1.Cancel()
			s2.Cancel()
		}
	}, ref.Current)

	return focused()
}

// UseKeyboard registers a scoped keyboard handler that listens for event.EventKeyDown
// on the document. The handler is invoked with the typed event.KeyEvent.
func UseKeyboard(handler func(event.KeyEvent), deps ...any) {
	getDoc := UseDocument()

	kitex.UseEffectCleanup(func() func() {
		doc := getDoc()
		if doc == nil {
			return nil
		}

		onKeyDown := func(e event.Event) {
			if ke, ok := e.(*event.KeyEvent); ok {
				handler(*ke)
			}
		}

		s := doc.AddEventListener(event.EventKeyDown, onKeyDown)

		return func() {
			s.Cancel()
		}
	}, deps...)
}

// UseKey listens for an unhandled key combination on the document.
func UseKey(combo string, handler func(), deps ...any) {
	if kitex.UseHost() == nil {
		panic("UseKey must be called inside a functional component render phase")
	}
	getDoc := UseDocument()
	kitex.UseEffectCleanup(func() func() {
		doc := getDoc()
		if doc == nil || combo == "" || handler == nil {
			return nil
		}
		sub := doc.AddEventListener(event.EventKeyDown, func(e event.Event) {
			if ke, ok := e.(*event.KeyEvent); ok && !ke.DefaultPrevented() && ke.MatchString(combo) {
				handler()
			}
		})
		return sub.Cancel
	}, append([]any{combo, handler == nil}, deps...)...)
}

// UseColorScheme returns the host's preferred color scheme and re-renders the
// component whenever the terminal or browser switches between dark and light mode.
func UseColorScheme() style.ColorScheme {
	getDoc := UseDocument()
	doc := getDoc()
	current := func(d dom.Document) style.ColorScheme {
		if d != nil {
			if host := term.TerminalFrom(d); host != nil {
				return host.ColorScheme()
			}
		}
		return style.ColorSchemeUnknown
	}
	scheme, setScheme := kitex.UseState(current(doc))
	kitex.UseEffectCleanup(func() func() {
		target := getDoc()
		if target == nil {
			return nil
		}
		host := term.TerminalFrom(target)
		sub := host.AddEventListener(event.EventColorSchemeChange, func(ev event.Event) {
			if change, ok := ev.(*event.ColorSchemeEvent); ok {
				setScheme(change.Scheme)
			}
		})
		if s := current(target); s != scheme() {
			setScheme(s)
		}
		return sub.Cancel
	}, doc)
	return scheme()
}

// UseViewportSize returns the current viewport size (terminal dimensions)
// and registers a listener to trigger a re-render when the terminal is resized.
func UseViewportSize() geom.Size {
	getDoc := UseDocument()

	doc := getDoc()

	var initialSize geom.Size
	if doc != nil {
		if layout := dom.LayoutOf(doc); layout != nil {
			initialSize = layout.ViewportSize()
		}
	}

	size, setSize := kitex.UseState(initialSize)

	kitex.UseEffectCleanup(func() func() {
		targetDoc := doc
		if targetDoc == nil {
			targetDoc = getDoc()
		}
		if targetDoc == nil {
			return nil
		}

		// Initial sync
		if layout := dom.LayoutOf(targetDoc); layout != nil {
			currSize := layout.ViewportSize()
			if currSize != size() {
				setSize(currSize)
			}
		}

		host := term.TerminalFrom(targetDoc)
		sub := host.AddEventListener(event.EventResize, func(ev event.Event) {
			if layout := dom.LayoutOf(targetDoc); layout != nil {
				setSize(layout.ViewportSize())
			}
		})

		// Return the cleanup function
		return func() {
			sub.Cancel()
		}
	}, doc)

	return size()
}

// UseTitle initializes and manages the terminal window title.
// It returns a getter and a setter. Setting a new title automatically
// updates the terminal window title.
func UseTitle(initialTitle string) (func() string, func(string)) {
	title, setTitle := kitex.UseState(initialTitle)
	getTerm := UseTerminal()
	kitex.UseEffect(func() {
		if term := getTerm(); term != nil {
			term.SetTitle(title())
		}
	}, title())
	return title, setTitle
}

// UseBell returns a memoized callback function to trigger the terminal hardware bell.
func UseBell() func() {
	getTerm := UseTerminal()
	return kitex.UseCallback(func() {
		if term := getTerm(); term != nil {
			term.Bell()
		}
	})
}

// UseWindowFocus returns a reactive boolean indicating whether the terminal window currently has focus.
func UseWindowFocus() bool {
	getDoc := UseDocument()

	doc := getDoc()

	isFocused, setFocused := kitex.UseState(true)

	kitex.UseEffectCleanup(func() func() {
		targetDoc := doc
		if targetDoc == nil {
			targetDoc = getDoc()
		}
		if targetDoc == nil {
			return nil
		}

		host := term.TerminalFrom(targetDoc)
		subFocus := host.AddEventListener(event.EventActivate, func(ev event.Event) {
			setFocused(true)
		})

		subBlur := host.AddEventListener(event.EventDeactivate, func(ev event.Event) {
			setFocused(false)
		})

		return func() {
			subFocus.Cancel()
			subBlur.Cancel()
		}
	}, doc)

	return isFocused()
}

// UseProgressBar returns a memoized callback function to update the terminal window's native progress bar.
func UseProgressBar() func(state term.ProgressBarState, percentage int) {
	getTerm := UseTerminal()
	return kitex.UseCallback(func(state term.ProgressBarState, percentage int) {
		if term := getTerm(); term != nil {
			term.SetProgressBar(state, percentage)
		}
	})
}

// UseProgramResume returns a memoized callback function to register or clear
// the command used by a supporting terminal to resume the process (OSC 7577).
func UseProgramResume() func(resume *term.ProgramResume) {
	getTerm := UseTerminal()
	return kitex.UseCallback(func(resume *term.ProgramResume) {
		if term := getTerm(); term != nil {
			term.SetProgramResume(resume)
		}
	})
}
