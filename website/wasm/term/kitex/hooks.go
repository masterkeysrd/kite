package kitex

import (
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/website/wasm/term/demo"
)

func init() {
	demo.Register(demo.Spec{
		Name:        "doc-kitex-usekey",
		Rows:        5,
		CursorBlink: true,
		Node:        UseKeyDemo,
	})
	demo.Register(demo.Spec{
		Name:        "doc-kitex-ref",
		Cols:        28,
		Rows:        5,
		CursorBlink: true,
		Node:        RefFocusDemo,
	})
	demo.Register(demo.Spec{
		Name: "doc-kitex-state",
		Cols: 28,
		Rows: 5,
		Node: Counter,
	})
	demo.Register(demo.Spec{
		Name: "doc-kitex-context",
		Cols: 24,
		Rows: 5,
		Node: ContextDemo,
	})
}

var hookStyles = struct {
	Column      style.Style
	Row         style.Style
	Input       style.Style
	EditorInput style.Style
	Primary     style.Style
	Muted       style.Style
}{
	Column:      demo.Default.Column(),
	Row:         demo.Default.ButtonRow,
	Input:       demo.Default.Input,
	EditorInput: demo.Default.Input.Width(style.Cells(22)),
	Primary:     demo.Default.PrimaryButton,
	Muted:       demo.Default.MutedText,
}

//snippet:start doc-kitex-usekey
type EditorProps struct {
	Save func(string)
	Quit func()
}

var Editor = kitex.FC("Editor", func(p EditorProps) kitex.Node {
	draft, setDraft := kitex.UseState("")

	handleSave := func() { p.Save(draft()) }

	term.UseKey("ctrl+s", handleSave, p.Save)
	term.UseKey("q", p.Quit, p.Quit)

	return term.Box.Style(hookStyles.Row,
		term.Input(term.InputProps{
			Value:         draft(),
			Placeholder:   "Type here...",
			OnValueChange: setDraft,
			Style:         hookStyles.EditorInput,
		}),
		term.Button(term.ButtonProps{
			Style:   hookStyles.Primary,
			OnPress: handleSave,
		}, kitex.Text("Save")),
	)
})

var UseKeyDemo = kitex.FC("UseKeyDemo", func(kitex.NoProps) kitex.Node {
	status, setStatus := kitex.UseState("Ready")

	handleSave := func(text string) { setStatus("Saved: " + text) }
	handleQuit := func() { setStatus("Quit") }

	return term.Box.Style(hookStyles.Column,
		Editor.Props(EditorProps{
			Save: handleSave,
			Quit: handleQuit,
		}),
		term.Box.Style(hookStyles.Muted, kitex.Text(status())),
	)
})

//snippet:end

//snippet:start doc-kitex-ref
var RefFocusDemo = kitex.FC("RefFocusDemo", func(kitex.NoProps) kitex.Node {
	inputRef := kitex.UseRef[*element.InputElement](nil)

	handleFocus := func() {
		if inputRef.Current != nil {
			inputRef.Current.Focus()
		}
	}

	return term.Box.Style(hookStyles.Column,
		term.Input(term.InputProps{
			Ref:         inputRef,
			Placeholder: "Search tasks",
			Style:       hookStyles.Input,
		}),
		ActionButton("Focus input", handleFocus),
	)
})

//snippet:end

//snippet:start doc-kitex-state
var Counter = kitex.FC("Counter", func(kitex.NoProps) kitex.Node {
	count, setCount := kitex.UseState(0)

	handleIncrement := func() {
		setCount.Update(func(n int) int { return n + 1 })
	}
	handleReset := func() { setCount(0) }

	return term.Box.Style(hookStyles.Column,
		kitex.Textf("Count: %d", count()),
		term.Box.Style(hookStyles.Row,
			ActionButton("Increment", handleIncrement),
			ActionButton("Reset", handleReset),
		),
	)
})

//snippet:end

//snippet:start doc-kitex-context
type themeState struct {
	Dark   bool
	Toggle func()
}

var themeContext = kitex.CreateContext(themeState{})

var ThemeChoice = kitex.FC("ThemeChoice", func(kitex.NoProps) kitex.Node {
	t := kitex.UseContext(themeContext)
	name := "Light"
	if t.Dark {
		name = "Dark"
	}

	return term.Box.Style(hookStyles.Column,
		kitex.Text("Theme: "+name),
		ActionButton("Change theme", t.Toggle),
	)
})

var ContextDemo = kitex.FC("ContextDemo", func(kitex.NoProps) kitex.Node {
	dark, setDark := kitex.UseState(false)

	toggle := kitex.UseCallback(func() {
		setDark.Update(func(old bool) bool { return !old })
	})

	return themeContext.Provider(
		themeState{Dark: dark(), Toggle: toggle},
		ThemeChoice(),
	)
})

//snippet:end
