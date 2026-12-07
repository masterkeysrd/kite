package kitex

import (
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/website/wasm/gfx/demo"
)

func init() {
	demo.Register(demo.Spec{
		Name:   "doc-kitex-ref",
		Width:  260,
		Height: 104,
		Node:   RefFocusDemo,
	})
	demo.Register(demo.Spec{
		Name:   "doc-kitex-state",
		Width:  260,
		Height: 90,
		Node:   Counter,
	})
	demo.Register(demo.Spec{
		Name:   "doc-kitex-context",
		Width:  240,
		Height: 90,
		Node:   ContextDemo,
	})
}

var hookStyles = struct {
	Column style.Style
	Row    style.Style
	Input  style.Style
}{
	Column: demo.Default.Column(),
	Row:    demo.Default.ButtonRow,
	Input:  demo.Default.Input,
}

//snippet:start doc-kitex-ref
var RefFocusDemo = kitex.FC("RefFocusDemo", func(kitex.NoProps) kitex.Node {
	inputRef := kitex.UseRef[*element.TextInputElement](nil)

	handleFocus := func() {
		if inputRef.Current != nil {
			inputRef.Current.Focus()
		}
	}

	return gfx.View.Style(hookStyles.Column,
		gfx.TextInput(gfx.TextInputProps{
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

	return gfx.View.Style(hookStyles.Column,
		kitex.Textf("Count: %d", count()),
		gfx.View.Style(hookStyles.Row,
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

	return gfx.View.Style(hookStyles.Column,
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
