package element_test

// Unit tests for TSK-024: InputElement on UA Shadow Subtree.
//
// These tests verify:
//   - Public ChildNodes() hides the UA text node.
//   - After typing, the UA text node reflects Buffer.Value().
//   - IntrinsicStyle() forces display, overflow, and white-space.
//   - Author-set Display:Block is resisted by the intrinsic layer.
//   - CursorState() returns correct coordinates.

import (
	"image/color"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	tuicore "github.com/masterkeysrd/kite/internal/term"
	termbackend "github.com/masterkeysrd/kite/term/backend"
	"github.com/masterkeysrd/kite/term/backend/headless"
	"github.com/masterkeysrd/kite/term/element"

	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/term/termtest"
)

// ---------------------------------------------------------------------------
// Unit: public traversal invisibility
// ---------------------------------------------------------------------------

// TestInput_PublicChildren_HidesUANode verifies that ChildNodes() returns no
// children — the UA text node must be invisible to public traversal.
func TestInput_PublicChildren_HidesUANode(t *testing.T) {
	inp := element.Input("")

	count := 0
	for range inp.ChildNodes() {
		count++
	}
	if count != 0 {
		t.Errorf("ChildNodes count = %d, want 0 (UA text node must be invisible)", count)
	}
}

// TestInput_FirstLastChild_Nil verifies that FirstChild and LastChild are nil.
func TestInput_FirstLastChild_Nil(t *testing.T) {
	inp := element.Input("hello")
	if inp.FirstChild() != nil {
		t.Error("FirstChild must be nil — UA root must not be visible")
	}
	if inp.LastChild() != nil {
		t.Error("LastChild must be nil — UA root must not be visible")
	}
}

// ---------------------------------------------------------------------------
// Unit: value / UA text node synchronisation
// ---------------------------------------------------------------------------

// TestInput_InitialValue_ReflectsInValue verifies that Value() matches the
// string passed to Input().
func TestInput_InitialValue_ReflectsInValue(t *testing.T) {
	const initial = "hello"
	inp := element.Input(initial)
	if got := inp.Value(); got != initial {
		t.Errorf("Value() = %q, want %q", got, initial)
	}
}

// TestInput_SetValue_UpdatesValue verifies SetValue.
func TestInput_SetValue_UpdatesValue(t *testing.T) {
	inp := element.Input("old")
	inp.SetValue("new")
	if got := inp.Value(); got != "new" {
		t.Errorf("Value() = %q after SetValue, want %q", got, "new")
	}
}

// TestInput_Buffer_Insert_UpdatesValue verifies that direct buffer manipulation
// followed by SyncBuffer propagates to Value().
func TestInput_Buffer_Insert_UpdatesValue(t *testing.T) {
	inp := element.Input("hello")
	inp.Buffer().Insert(" world")
	inp.SyncBuffer()
	if got := inp.Value(); got != "hello world" {
		t.Errorf("Value() = %q, want %q", got, "hello world")
	}
}

// ---------------------------------------------------------------------------
// Unit: IntrinsicStyle
// ---------------------------------------------------------------------------

// TestInput_IntrinsicStyle_Properties verifies that IntrinsicStyle() returns
// the required UA-forced properties.
func TestInput_IntrinsicStyle_Properties(t *testing.T) {
	inp := element.Input("")
	is := inp.IntrinsicStyle()

	if !is.OverflowXOpt().IsSet() || is.OverflowXOpt().Value() != style.OverflowClip {
		t.Errorf("IntrinsicStyle.OverflowX = %v, want OverflowClip", is.OverflowXOpt())
	}
	if !is.OverflowYOpt().IsSet() || is.OverflowYOpt().Value() != style.OverflowClip {
		t.Errorf("IntrinsicStyle.OverflowY = %v, want OverflowClip", is.OverflowYOpt())
	}
	if !is.WhiteSpaceOpt().IsSet() || is.WhiteSpaceOpt().Value() != style.WhiteSpacePre {
		t.Errorf("IntrinsicStyle.WhiteSpace = %v, want WhiteSpacePre", is.WhiteSpaceOpt())
	}
}

// TestInput_AuthorStyle_OverridesDefault verifies that after an engine
// frame, the resolved computed style reflects the author's DisplayBlock override.
func TestInput_AuthorStyle_OverridesDefault(t *testing.T) {
	b := headless.New(80, 5)
	app := term.New(b)
	defer app.Stop()

	inp := element.Input("")
	// Author attempts to set Display:Block — should win over default InlineBlock.
	inp.Style(style.S().Display(style.DisplayBlock))

	root := element.Box(inp)
	app.Mount(root)
	app.Frame()

	ro := app.RenderObject(inp)
	if ro == nil {
		t.Fatal("InputElement has no render object after Frame")
	}
	cs := tuicore.ComputedStyle(ro)
	if cs == nil {
		t.Fatal("computed style is nil")
	}
	if cs.Display != style.DisplayBlock {
		t.Errorf("Display = %v, want DisplayBlock", cs.Display)
	}
	if cs.OverflowX != style.OverflowClip {
		t.Errorf("OverflowX = %v, want OverflowClip (intrinsic must win)", cs.OverflowX)
	}
	if cs.WhiteSpace != style.WhiteSpacePre {
		t.Errorf("WhiteSpace = %v, want WhiteSpacePre (intrinsic must win)", cs.WhiteSpace)
	}
}

// newFocusedInput mounts an input holding value on a focused terminal.
func newFocusedInput(t *testing.T, value string) (*termtest.Environment, *element.InputElement) {
	t.Helper()

	env := termtest.New(t, termtest.Config{Width: 40, Height: 5})
	inp := element.Input(value)
	env.Mount(inp)
	inp.Focus()
	env.Flush()

	return env, inp
}

// TestInput_HandlePaste verifies that a host paste inserts the pasted text,
// without line breaks, into the buffer.
func TestInput_HandlePaste(t *testing.T) {
	for _, tc := range []struct {
		name  string
		paste string
		want  string
	}{
		{name: "text", paste: "world", want: "hello world"},
		{name: "line breaks are dropped", paste: "a\r\nb\nc", want: "hello abc"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env, inp := newFocusedInput(t, "hello ")

			env.ProcessRawEvent(&termbackend.RawPasteEvent{Text: tc.paste})

			if got := inp.Value(); got != tc.want {
				t.Errorf("Value() after paste = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestInput_HandlePaste_PreventDefault verifies that calling PreventDefault()
// in a paste listener registered on the input cancels the default text insertion.
func TestInput_HandlePaste_PreventDefault(t *testing.T) {
	env, inp := newFocusedInput(t, "hello ")
	inp.AddEventListener(event.EventPaste, func(e event.Event) {
		e.PreventDefault()
	})

	env.ProcessRawEvent(&termbackend.RawPasteEvent{Text: "world"})

	if got := inp.Value(); got != "hello " {
		t.Errorf("Value() after prevented paste = %q, want %q", got, "hello ")
	}
}

// ---------------------------------------------------------------------------
// Unit: Focusable
// ---------------------------------------------------------------------------

// TestInput_IsFocusable verifies the element participates in focus navigation.
func TestInput_IsFocusable(t *testing.T) {
	inp := element.Input("")
	type focusable interface{ IsFocusable() bool }
	f, ok := any(inp).(focusable)
	if !ok {
		t.Fatal("InputElement does not implement IsFocusable()")
	}
	if !f.IsFocusable() {
		t.Error("IsFocusable() = false, want true")
	}
}

// TestInput_Focus_SkipsUANodes verifies that focus.Manager does not land on
// any UA node when navigating to an input.
func TestInput_Focus_SkipsUANodes(t *testing.T) {
	b := headless.New(80, 5)
	eng := term.New(b)
	defer eng.Stop()

	inp := element.NewInput(eng.Document(), "")
	root := element.Box(inp)
	eng.Mount(root)
	eng.Frame() // run a frame so the render object is created

	doc := eng.Document()
	if !doc.FocusNext() {
		t.Fatal("FocusNext() must return true when a focusable input exists")
	}
	focused := doc.ActiveElement()
	if focused == nil {
		t.Fatal("Current() is nil after Next()")
	}
	// The focused node must be the input itself, not any UA child.
	if focused != inp {
		t.Errorf("Current() = %T %v, want *InputElement", focused, focused)
	}
}

// ---------------------------------------------------------------------------
// Unit: keyboard handling
// ---------------------------------------------------------------------------

// dispatchKeyDown dispatches a synthetic keydown event to inp.
func dispatchKeyDown(inp *element.InputElement, k key.Key) {
	ev := event.NewKeyEvent(event.EventKeyDown, k)
	// Build a single-element path and dispatch to the input element.
	path := []event.EventTarget{inp}
	internaldom.Dispatch(nil, ev, path)
}

func dispatchMouseDownInput(target event.EventTarget, x, y int) {
	ev := event.NewMouseEvent(event.EventMouseDown, geom.Point{X: float32(x), Y: float32(y)}, event.ButtonLeft, 0)
	ev.Local = geom.Point{X: float32(x), Y: float32(y)}
	path := []event.EventTarget{target}
	internaldom.Dispatch(nil, ev, path)
}

// TestInput_MouseDown_SetsCursor verifies that clicking on the input updates
// the buffer's byte offset.
func TestInput_MouseDown_SetsCursor(t *testing.T) {
	b := headless.New(80, 5)
	eng := term.New(b)
	defer eng.Stop()

	inp := element.NewInput(eng.Document(), "hello world")
	root := element.Box(inp)
	eng.Mount(root)
	eng.Frame()

	// Click at the start (offset 0)
	dispatchMouseDownInput(inp, 0, 0)
	if off := inp.Buffer().ByteOffset(); off != 0 {
		t.Errorf("Click at (0,0) expected offset 0, got %d", off)
	}

	// Click on 'e' (offset 1)
	dispatchMouseDownInput(inp, 1, 0)
	if off := inp.Buffer().ByteOffset(); off != 1 {
		t.Errorf("Click at (1,0) expected offset 1, got %d", off)
	}

	// Click on ' ' (offset 5)
	dispatchMouseDownInput(inp, 5, 0)
	if off := inp.Buffer().ByteOffset(); off != 5 {
		t.Errorf("Click at (5,0) expected offset 5, got %d", off)
	}
}

// TestInput_KeyDown_TypesCharacter verifies that a printable character is
// inserted into the buffer.
func TestInput_KeyDown_TypesCharacter(t *testing.T) {
	inp := element.Input("")
	dispatchKeyDown(inp, key.Key{Code: 'a', Text: "a"})
	if got := inp.Value(); got != "a" {
		t.Errorf("Value() = %q after typing 'a', want %q", got, "a")
	}
}

// TestInput_KeyDown_Backspace_DeletesPrevious verifies backspace.
func TestInput_KeyDown_Backspace_DeletesPrevious(t *testing.T) {
	inp := element.Input("hello")
	dispatchKeyDown(inp, key.Key{Code: key.KeyBackspace})
	if got := inp.Value(); got != "hell" {
		t.Errorf("Value() = %q after backspace, want %q", got, "hell")
	}
}

// TestInput_KeyDown_Delete_DeletesNext verifies delete.
func TestInput_KeyDown_Delete_DeletesNext(t *testing.T) {
	inp := element.Input("hello")
	// Move cursor to start, then delete the first character.
	inp.Buffer().MoveToStart()
	inp.SyncBuffer()
	dispatchKeyDown(inp, key.Key{Code: key.KeyDelete})
	if got := inp.Value(); got != "ello" {
		t.Errorf("Value() = %q after delete, want %q", got, "ello")
	}
}

// TestInput_KeyDown_ArrowKeys verifies cursor movement.
func TestInput_KeyDown_ArrowKeys(t *testing.T) {
	inp := element.Input("abc")
	// Buffer starts at end (offset=3).
	dispatchKeyDown(inp, key.Key{Code: key.KeyLeft})
	if got := inp.Buffer().ByteOffset(); got != 2 {
		t.Errorf("ByteOffset after Left = %d, want 2", got)
	}
	dispatchKeyDown(inp, key.Key{Code: key.KeyRight})
	if got := inp.Buffer().ByteOffset(); got != 3 {
		t.Errorf("ByteOffset after Right = %d, want 3", got)
	}
}

// TestInput_KeyDown_Home_MovesToStart verifies Home key.
func TestInput_KeyDown_Home_MovesToStart(t *testing.T) {
	inp := element.Input("hello")
	dispatchKeyDown(inp, key.Key{Code: key.KeyHome})
	if got := inp.Buffer().ByteOffset(); got != 0 {
		t.Errorf("ByteOffset after Home = %d, want 0", got)
	}
}

// TestInput_KeyDown_End_MovesToEnd verifies End key.
func TestInput_KeyDown_End_MovesToEnd(t *testing.T) {
	inp := element.Input("hello")
	inp.Buffer().MoveToStart()
	inp.SyncBuffer()
	dispatchKeyDown(inp, key.Key{Code: key.KeyEnd})
	if got := inp.Buffer().ByteOffset(); got != 5 {
		t.Errorf("ByteOffset after End = %d, want 5", got)
	}
}

// TestInput_KeyDown_CtrlModifier_NotInserted verifies that ctrl+X combos
// don't insert text.
func TestInput_KeyDown_CtrlModifier_NotInserted(t *testing.T) {
	inp := element.Input("")
	dispatchKeyDown(inp, key.Key{Code: 'c', Text: "c", Mod: key.ModCtrl})
	if got := inp.Value(); got != "" {
		t.Errorf("Value() = %q after Ctrl+C, want empty string", got)
	}
}

// ---------------------------------------------------------------------------
// Integration: engine frame renders without panic
// ---------------------------------------------------------------------------

// TestInput_EngineFrame_ProducesFrame verifies that mounting an InputElement
// and running a frame produces a valid surface without panicking.
func TestInput_EngineFrame_ProducesFrame(t *testing.T) {
	b := headless.New(80, 5)
	eng := term.New(b)
	defer eng.Stop()

	inp := element.Input("hello")
	root := element.Box(inp)
	eng.Mount(root)
	eng.Frame()

	frame := b.LastFrame()
	if frame.Surface == nil {
		t.Fatal("no surface in frame")
	}
}

func TestInput_ProgrammaticFocusBlur(t *testing.T) {
	b := headless.New(80, 5)
	eng := term.New(b)
	defer eng.Stop()

	inp := element.NewInput(eng.Document(), "")
	root := element.Box(inp)
	eng.Mount(root)
	eng.Frame()

	// Initial state: automatically focused by SetInitialFocus during Frame()
	if !eng.Document().IsElementFocused(inp) {
		t.Error("expected input to be focused initially due to SetInitialFocus")
	}

	// Programmatic Blur
	inp.Blur()
	if eng.Document().IsElementFocused(inp) {
		t.Error("expected input to be unfocused after inp.Blur()")
	}

	// Programmatic Focus
	inp.Focus()
	if !eng.Document().IsElementFocused(inp) {
		t.Error("expected input to be focused after inp.Focus()")
	}
}

func getInputUATextNode(t *testing.T, inp *element.InputElement) dom.TextNode {
	t.Helper()
	uaRoot := internaldom.UARoot(inp)
	if uaRoot == nil {
		t.Fatal("expected UA root")
	}
	uaDiv := uaRoot.FirstChild()
	if uaDiv == nil {
		t.Fatal("expected UA div")
	}
	for child := uaDiv.FirstChild(); child != nil; child = child.NextSibling() {
		if tn, ok := child.(dom.TextNode); ok {
			return tn
		}
	}
	t.Fatal("expected UA text node")
	return nil
}

func TestInput_MaskAndPasswordAPI(t *testing.T) {
	inp := element.Input("secret")
	if inp.Password() {
		t.Errorf("expected default Password() == false")
	}
	if inp.Mask() != 0 {
		t.Errorf("expected default Mask() == 0, got %q", inp.Mask())
	}
	if got := getInputUATextNode(t, inp).Data(); got != "secret" {
		t.Errorf("expected unmasked UA text %q, got %q", "secret", got)
	}

	inp.WithPassword(true)
	if !inp.Password() {
		t.Errorf("expected Password() == true")
	}
	if inp.Mask() != element.DefaultPasswordMask {
		t.Errorf("expected Mask() == %q, got %q", element.DefaultPasswordMask, inp.Mask())
	}
	if got := getInputUATextNode(t, inp).Data(); got != "••••••" {
		t.Errorf("expected masked UA text %q, got %q", "••••••", got)
	}
	if inp.Value() != "secret" || inp.Text() != "secret" || inp.TextContent() != "secret" {
		t.Errorf("expected real value %q, got Value=%v Text=%q TextContent=%q",
			"secret", inp.Value(), inp.Text(), inp.TextContent())
	}

	// Custom mask overrides DefaultPasswordMask while Password() remains true.
	inp.WithMask('*')
	if inp.Mask() != '*' {
		t.Errorf("expected Mask() == '*', got %q", inp.Mask())
	}
	if !inp.Password() {
		t.Errorf("expected Password() to remain true")
	}
	if got := getInputUATextNode(t, inp).Data(); got != "******" {
		t.Errorf("expected custom masked UA text %q, got %q", "******", got)
	}

	// Clearing custom mask falls back to DefaultPasswordMask when Password is true.
	inp.WithMask(0)
	if inp.Mask() != element.DefaultPasswordMask {
		t.Errorf("expected fallback Mask() == %q, got %q", element.DefaultPasswordMask, inp.Mask())
	}
	if got := getInputUATextNode(t, inp).Data(); got != "••••••" {
		t.Errorf("expected fallback masked UA text %q, got %q", "••••••", got)
	}

	// Disabling password unmasks.
	inp.WithPassword(false)
	if inp.Password() || inp.Mask() != 0 {
		t.Errorf("expected unmasked state, got Password=%v Mask=%q", inp.Password(), inp.Mask())
	}
	if got := getInputUATextNode(t, inp).Data(); got != "secret" {
		t.Errorf("expected unmasked UA text %q, got %q", "secret", got)
	}
}

func TestInput_MaskOnlyWithoutPassword(t *testing.T) {
	inp := element.Input("pin1").WithMask('#')
	if inp.Password() {
		t.Errorf("expected Password() == false when only WithMask is used")
	}
	if inp.Mask() != '#' {
		t.Errorf("expected Mask() == '#', got %q", inp.Mask())
	}
	if got := getInputUATextNode(t, inp).Data(); got != "####" {
		t.Errorf("expected UA text %q, got %q", "####", got)
	}

	inp.WithMask(0)
	if inp.Mask() != 0 {
		t.Errorf("expected Mask() == 0 after clearing, got %q", inp.Mask())
	}
	if got := getInputUATextNode(t, inp).Data(); got != "pin1" {
		t.Errorf("expected UA text %q, got %q", "pin1", got)
	}
}

func TestInput_PasswordRenderingAndFormSubmit(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 40, Height: 5})
	defer env.Close()

	var submitted map[string]any
	var lastChange string

	inp := element.Input("").
		WithID("pwd").
		WithName("password").
		WithPassword(true).
		OnChange(func(v string) {
			lastChange = v
		})
	form := element.Form(inp).WithID("login-form")
	form.OnEvent(event.EventSubmit, func(e event.Event) {
		if se, ok := e.(*event.SubmitEvent); ok {
			submitted = se.FormData
		}
	})

	env.Mount(form)
	env.Flush()

	env.Play("s", "3", "c", "r", "3", "t")
	env.Flush()

	domtest.Expect(t, inp).ToHaveValue("s3cr3t")
	if lastChange != "s3cr3t" {
		t.Errorf("OnChange = %q, want %q", lastChange, "s3cr3t")
	}
	termtest.ExpectScreen(t, env).
		ToContainText("••••••").
		ToNotContainText("s3cr3t")
	termtest.ExpectCursor(t, inp, 6, 0)

	env.Press("enter")
	env.Flush()

	if submitted == nil {
		t.Fatal("expected form submit event")
	}
	if submitted["password"] != "s3cr3t" {
		t.Errorf("submitted[password] = %v, want %q", submitted["password"], "s3cr3t")
	}
}

func TestInput_PlaceholderVisibility(t *testing.T) {
	inp := element.Input("").WithPlaceholder("Search...")
	root := internaldom.UARoot(inp)
	if root == nil || root.FirstChild() == nil {
		t.Fatal("expected UA root with a child")
	}
	container := root.FirstChild()
	placeholder, ok := container.FirstChild().(element.Element)
	if !ok || placeholder.NodeName() != "ua-placeholder" {
		t.Fatal("expected placeholder in empty input")
	}
	if got := placeholder.TextContent(); got != "Search..." {
		t.Errorf("placeholder text = %q, want Search...", got)
	}

	inp.SetValue("hello")
	if first := container.FirstChild(); first != nil && first.NodeName() == "ua-placeholder" {
		t.Error("placeholder should be removed when input is not empty")
	}

	inp.SetValue("")
	placeholder, ok = container.FirstChild().(element.Element)
	if !ok || placeholder.NodeName() != "ua-placeholder" {
		t.Fatal("placeholder should reappear when input is cleared")
	}
	if got, _ := placeholder.DefaultStyle().DisplayOpt().Get(); got != style.DisplayInline {
		t.Errorf("placeholder display = %v, want inline", got)
	}
}

func TestInput_PlaceholderUpdateDoesNotDuplicate(t *testing.T) {
	inp := element.Input("").WithPlaceholder("First")
	root := internaldom.UARoot(inp)
	if root == nil || root.FirstChild() == nil {
		t.Fatal("expected UA root with a child")
	}
	container := root.FirstChild()
	countPlaceholders := func() int {
		count := 0
		for child := container.FirstChild(); child != nil; child = child.NextSibling() {
			if child.NodeName() == "ua-placeholder" {
				count++
			}
		}
		return count
	}
	if got := countPlaceholders(); got != 1 {
		t.Fatalf("initial placeholder count = %d, want 1", got)
	}

	inp.WithPlaceholder("Second")
	if got := countPlaceholders(); got != 1 {
		t.Fatalf("updated placeholder count = %d, want 1", got)
	}
	placeholder, ok := container.FirstChild().(dom.Element)
	if !ok || placeholder.NodeName() != "ua-placeholder" {
		t.Fatal("expected a placeholder node after update")
	}
	if got := placeholder.TextContent(); got != "Second" {
		t.Errorf("updated placeholder text = %q, want Second", got)
	}
}

func TestInput_MaskedPlaceholderRemainsUnmasked(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 40, Height: 5})
	defer env.Close()

	inp := element.Input("").
		WithID("pwd").
		WithPassword(true).
		WithPlaceholder("Enter password")

	env.Mount(inp)
	env.Flush()

	termtest.ExpectScreen(t, env).
		ToContainText("Enter password").
		ToNotContainText("•")

	env.Play("a", "b")
	env.Flush()

	termtest.ExpectScreen(t, env).
		ToContainText("••").
		ToNotContainText("Enter password")
	domtest.Expect(t, inp).ToHaveValue("ab")

	env.Play("<Backspace>", "<Backspace>")
	env.Flush()

	termtest.ExpectScreen(t, env).
		ToContainText("Enter password").
		ToNotContainText("•")
	domtest.Expect(t, inp).ToHaveValue("")
}

func TestInput_MaskedCursorAndEditing_UTF8AndGraphemes(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 40, Height: 5})
	defer env.Close()

	// Bytes: 'a' (1) + 'é' (2) + '🚀' (4) + 'b' (1) = 8 bytes, 4 grapheme clusters.
	inp := element.Input("aé🚀b").WithID("pwd").WithPassword(true)
	env.Mount(inp)
	env.Flush()

	termtest.ExpectScreen(t, env).
		ToContainText("••••").
		ToNotContainText("aé🚀b")

	// Cursor starts at end: column 4, buffer offset 8.
	termtest.ExpectCursor(t, inp, 4, 0)
	if off := inp.Buffer().ByteOffset(); off != 8 {
		t.Fatalf("initial ByteOffset = %d, want 8", off)
	}

	// Move left across 'b' -> offset 7, column 3.
	env.Press("left")
	env.Flush()
	termtest.ExpectCursor(t, inp, 3, 0)
	if off := inp.Buffer().ByteOffset(); off != 7 {
		t.Errorf("after 1st left ByteOffset = %d, want 7", off)
	}

	// Move left across '🚀' -> offset 3, column 2.
	env.Press("left")
	env.Flush()
	termtest.ExpectCursor(t, inp, 2, 0)
	if off := inp.Buffer().ByteOffset(); off != 3 {
		t.Errorf("after 2nd left ByteOffset = %d, want 3", off)
	}

	// Move left across 'é' -> offset 1, column 1.
	env.Press("left")
	env.Flush()
	termtest.ExpectCursor(t, inp, 1, 0)
	if off := inp.Buffer().ByteOffset(); off != 1 {
		t.Errorf("after 3rd left ByteOffset = %d, want 1", off)
	}

	// Move left across 'a' -> offset 0, column 0.
	env.Press("left")
	env.Flush()
	termtest.ExpectCursor(t, inp, 0, 0)
	if off := inp.Buffer().ByteOffset(); off != 0 {
		t.Errorf("after 4th left ByteOffset = %d, want 0", off)
	}

	// Move right twice -> after 'é' (offset 3, column 2), then insert 'X'.
	env.Press("right")
	env.Press("right")
	env.SendKey(key.Key{Code: 'X', Text: "X"})
	env.Flush()

	if got := inp.Value(); got != "aéX🚀b" {
		t.Errorf("Value() = %q, want %q", got, "aéX🚀b")
	}
	termtest.ExpectScreen(t, env).ToContainText("•••••")
	termtest.ExpectCursor(t, inp, 3, 0)
}

func TestInput_MaskedMouseClickAndDragSelection_UTF8(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 40, Height: 5})
	defer env.Close()

	selBg := color.RGBA{R: 10, G: 20, B: 30, A: 255}
	inp := element.Input("aé🚀b").
		WithID("pwd").
		WithPassword(true).
		Style(style.S().Selection(style.S().Background(selBg)))

	env.Mount(inp)
	env.Flush()

	// Click at column 2 (start of 3rd glyph '🚀', real byte offset 3).
	env.Click(2, 0)
	env.Flush()
	if off := inp.Buffer().ByteOffset(); off != 3 {
		t.Errorf("click at x=2 gave ByteOffset = %d, want 3", off)
	}
	termtest.ExpectCursor(t, inp, 2, 0)

	// Click at column 3 (start of 4th glyph 'b', real byte offset 7).
	env.Click(3, 0)
	env.Flush()
	if off := inp.Buffer().ByteOffset(); off != 7 {
		t.Errorf("click at x=3 gave ByteOffset = %d, want 7", off)
	}
	termtest.ExpectCursor(t, inp, 3, 0)

	// Drag from column 1 ('é', offset 1) to column 3 (end of '🚀', offset 7).
	env.MouseDown(1, 0, event.ButtonLeft)
	env.Flush()
	env.MouseMove(3, 0)
	env.Flush()
	env.MouseUp(3, 0, event.ButtonLeft)
	env.Flush()

	s, e := inp.SelectionRange()
	if s != 1 || e != 7 {
		t.Fatalf("SelectionRange() = (%d, %d), want (1, 7)", s, e)
	}

	// Verify framebuffer selection highlight matches columns 1 and 2 only.
	fb := env.Backend.LastFrame().Surface
	if fb == nil {
		t.Fatal("expected rendered surface")
	}
	if fb.CellAt(0, 0).Bg == selBg {
		t.Errorf("cell (0,0) should not have selection background")
	}
	if fb.CellAt(1, 0).Bg != selBg || fb.CellAt(2, 0).Bg != selBg {
		t.Errorf("cells (1,0) and (2,0) expected selection background %v, got %v and %v",
			selBg, fb.CellAt(1, 0).Bg, fb.CellAt(2, 0).Bg)
	}
	if fb.CellAt(3, 0).Bg == selBg {
		t.Errorf("cell (3,0) should not have selection background")
	}

	// Backspace deletes the selected 'é🚀' range.
	env.Press("backspace")
	env.Flush()

	if got := inp.Value(); got != "ab" {
		t.Errorf("Value() after deleting selection = %q, want %q", got, "ab")
	}
	termtest.ExpectScreen(t, env).ToContainText("••")
	termtest.ExpectCursor(t, inp, 1, 0)
}

func TestInput_MaskedDynamicToggle(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 40, Height: 5})
	defer env.Close()

	// "🚀a": unmasked width is 3 cells (🚀=2, a=1); masked width is 2 cells (••).
	inp := element.Input("🚀a").WithID("pwd")
	env.Mount(inp)
	env.Flush()

	termtest.ExpectScreen(t, env).ToContainText("🚀 a")
	termtest.ExpectCursor(t, inp, 3, 0)

	// Toggle password on without changing buffer version.
	inp.WithPassword(true)
	env.Flush()

	termtest.ExpectScreen(t, env).
		ToContainText("••").
		ToNotContainText("🚀")
	termtest.ExpectCursor(t, inp, 2, 0)

	// Switch to custom mask rune '*'.
	inp.WithMask('*')
	env.Flush()
	termtest.ExpectScreen(t, env).ToContainText("**")
	termtest.ExpectCursor(t, inp, 2, 0)

	// Toggle masking completely off.
	inp.WithMask(0).WithPassword(false)
	env.Flush()
	termtest.ExpectScreen(t, env).ToContainText("🚀 a")
	termtest.ExpectCursor(t, inp, 3, 0)
}

func TestInput_MaskedHorizontalScroll(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 20, Height: 5})
	defer env.Close()

	inp := element.Input("").
		WithID("pwd").
		WithPassword(true).
		Style(style.S().Width(style.Cells(5)))

	env.Mount(inp)
	env.Flush()

	env.Play("1", "2", "3", "4", "5", "6", "7", "8")
	env.Flush()

	domtest.Expect(t, inp).ToHaveValue("12345678")
	sx, sy := inp.Scroll()
	if sx <= 0 || sy != 0 {
		t.Errorf("Scroll() = (%v, %v), want sx > 0 and sy == 0", sx, sy)
	}
	termtest.ExpectScreen(t, env).
		ToContainText("••••").
		ToNotContainText("12345678")

	// Click at x=1 -> scrolled index sx + 1.
	env.Click(1, 0)
	env.Flush()
	if got, want := inp.Buffer().ByteOffset(), int(sx)+1; got != want {
		t.Errorf("clicked scrolled masked input offset = %d, want %d", got, want)
	}
}

func TestInput_MaskedBorderAndPadding(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 30, Height: 5})
	defer env.Close()

	inp := element.Input("aébc").
		WithID("pwd").
		WithPassword(true).
		Style(style.S().
			Width(style.Cells(10)).
			Border(style.SingleBorder()).
			PaddingHorizontal(1))

	env.Mount(inp)
	env.Flush()

	// Border left (1) + Padding left (1) = 2; 4 bullets end at x = 6.
	termtest.ExpectCursor(t, inp, 6, 1)

	// Click on the 3rd bullet (content x=2 -> screen x=4, y=1) -> byte offset 3 ('b').
	env.Click(4, 1)
	env.Flush()
	if got := inp.Buffer().ByteOffset(); got != 3 {
		t.Errorf("click on bordered+padded masked input offset = %d, want 3", got)
	}
	termtest.ExpectCursor(t, inp, 4, 1)
}

func TestInput_MaskedClipboardBlocksCopyCutAllowsPaste(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 40, Height: 5})
	defer env.Close()

	inp := element.Input("secret").WithID("pwd").WithPassword(true)
	env.Mount(inp)
	inp.Focus()
	inp.SetSelectionRange(0, 6)
	env.Flush()

	fired := map[event.EventType]int{}
	for _, typ := range []event.EventType{event.EventCopy, event.EventCut} {
		env.Document().AddEventListener(typ, func(e event.Event) {
			fired[e.Type()]++
			if e.DefaultPrevented() {
				t.Errorf("%s was prevented by the control", e.Type())
			}
		})
	}

	env.Press("c", key.ModCtrl)
	env.Press("x", key.ModCtrl)

	if fired[event.EventCopy] != 1 || fired[event.EventCut] != 1 {
		t.Errorf("fired = %v, want one copy and one cut", fired)
	}
	if inp.Value() != "secret" {
		t.Errorf("expected cut on masked input not to delete value, got %v", inp.Value())
	}
	if calls := env.MemoryClipboard().Calls(); len(calls) != 0 {
		t.Errorf("masked copy and cut touched the clipboard: %v", calls)
	}

	env.ProcessRawEvent(&termbackend.RawPasteEvent{Text: "123"})
	env.Flush()

	if inp.Value() != "123" {
		t.Errorf("expected paste to replace selection with %q, got %v", "123", inp.Value())
	}
	termtest.ExpectScreen(t, env).
		ToContainText("•••").
		ToNotContainText("123")
}

func TestInput_BeforeInputPrecedesAndCanCancelTheEdit(t *testing.T) {
	for _, tc := range []struct {
		name   string
		cancel bool
		want   string
	}{
		{name: "allowed", want: "abx"},
		{name: "canceled", cancel: true, want: "ab"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			inp := element.NewInput(term.NewDocument(), "ab")
			var seen []*event.InputEvent
			var valueAtBefore string
			inp.AddEventListener(event.EventBeforeInput, func(e event.Event) {
				valueAtBefore = inp.Value().(string)
				seen = append(seen, e.(*event.InputEvent))
				if tc.cancel {
					e.PreventDefault()
				}
			})
			inp.AddEventListener(event.EventInput, func(e event.Event) {
				seen = append(seen, e.(*event.InputEvent))
			})

			dispatchKeyDown(inp, key.Key{Code: 'x', Text: "x"})

			if got := inp.Value(); got != tc.want {
				t.Errorf("value = %v, want %q", got, tc.want)
			}
			if valueAtBefore != "ab" {
				t.Errorf("value at beforeinput = %q, want ab", valueAtBefore)
			}
			wantEvents := 2
			if tc.cancel {
				wantEvents = 1
			}
			if len(seen) != wantEvents {
				t.Fatalf("got %d input events, want %d", len(seen), wantEvents)
			}
			before := seen[0]
			if before.Type() != event.EventBeforeInput || before.InputType != event.InputInsertText ||
				before.Data != "x" || !before.Cancelable() || !before.Bubbles() ||
				!before.Composed() || !before.IsTrusted() || len(before.GetTargetRanges()) != 0 {
				t.Errorf("beforeinput = %+v", before)
			}
			if tc.cancel {
				return
			}
			after := seen[1]
			if after.Type() != event.EventInput || after.InputType != event.InputInsertText ||
				after.Data != "x" || after.Value != "abx" || after.Cancelable() ||
				after.IsComposing || len(after.GetTargetRanges()) != 0 {
				t.Errorf("input = %+v", after)
			}
		})
	}
}
