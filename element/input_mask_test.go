package element_test

import (
	"image/color"
	"testing"

	"github.com/masterkeysrd/kite/dom"
	"github.com/masterkeysrd/kite/element"
	"github.com/masterkeysrd/kite/event"
	"github.com/masterkeysrd/kite/key"
	"github.com/masterkeysrd/kite/style"
	"github.com/masterkeysrd/kite/testenv"
)

func getInputUATextNode(t *testing.T, inp *element.InputElement) dom.TextNode {
	t.Helper()
	uaRoot := dom.UARoot(inp)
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
	env := testenv.New(t, 40, 5)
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

	testenv.Expect(t, inp).ToHaveValue("s3cr3t")
	if lastChange != "s3cr3t" {
		t.Errorf("OnChange = %q, want %q", lastChange, "s3cr3t")
	}
	testenv.ExpectScreen(t, env).
		ToContainText("••••••").
		ToNotContainText("s3cr3t")
	testenv.Expect(t, inp).ToHaveCursorAt(6, 0)

	env.KeyPress("enter")
	env.Flush()

	if submitted == nil {
		t.Fatal("expected form submit event")
	}
	if submitted["password"] != "s3cr3t" {
		t.Errorf("submitted[password] = %v, want %q", submitted["password"], "s3cr3t")
	}
}

func TestInput_MaskedPlaceholderRemainsUnmasked(t *testing.T) {
	env := testenv.New(t, 40, 5)
	defer env.Close()

	inp := element.Input("").
		WithID("pwd").
		WithPassword(true).
		WithPlaceholder("Enter password")

	env.Mount(inp)
	env.Flush()

	testenv.ExpectScreen(t, env).
		ToContainText("Enter password").
		ToNotContainText("•")

	env.Play("a", "b")
	env.Flush()

	testenv.ExpectScreen(t, env).
		ToContainText("••").
		ToNotContainText("Enter password")
	testenv.Expect(t, inp).ToHaveValue("ab")

	env.Play("<Backspace>", "<Backspace>")
	env.Flush()

	testenv.ExpectScreen(t, env).
		ToContainText("Enter password").
		ToNotContainText("•")
	testenv.Expect(t, inp).ToHaveValue("")
}

func TestInput_MaskedCursorAndEditing_UTF8AndGraphemes(t *testing.T) {
	env := testenv.New(t, 40, 5)
	defer env.Close()

	// Bytes: 'a' (1) + 'é' (2) + '🚀' (4) + 'b' (1) = 8 bytes, 4 grapheme clusters.
	inp := element.Input("aé🚀b").WithID("pwd").WithPassword(true)
	env.Mount(inp)
	env.Flush()

	testenv.ExpectScreen(t, env).
		ToContainText("••••").
		ToNotContainText("aé🚀b")

	// Cursor starts at end: column 4, buffer offset 8.
	testenv.Expect(t, inp).ToHaveCursorAt(4, 0)
	if off := inp.Buffer().ByteOffset(); off != 8 {
		t.Fatalf("initial ByteOffset = %d, want 8", off)
	}

	// Move left across 'b' -> offset 7, column 3.
	env.KeyPress("left")
	env.Flush()
	testenv.Expect(t, inp).ToHaveCursorAt(3, 0)
	if off := inp.Buffer().ByteOffset(); off != 7 {
		t.Errorf("after 1st left ByteOffset = %d, want 7", off)
	}

	// Move left across '🚀' -> offset 3, column 2.
	env.KeyPress("left")
	env.Flush()
	testenv.Expect(t, inp).ToHaveCursorAt(2, 0)
	if off := inp.Buffer().ByteOffset(); off != 3 {
		t.Errorf("after 2nd left ByteOffset = %d, want 3", off)
	}

	// Move left across 'é' -> offset 1, column 1.
	env.KeyPress("left")
	env.Flush()
	testenv.Expect(t, inp).ToHaveCursorAt(1, 0)
	if off := inp.Buffer().ByteOffset(); off != 1 {
		t.Errorf("after 3rd left ByteOffset = %d, want 1", off)
	}

	// Move left across 'a' -> offset 0, column 0.
	env.KeyPress("left")
	env.Flush()
	testenv.Expect(t, inp).ToHaveCursorAt(0, 0)
	if off := inp.Buffer().ByteOffset(); off != 0 {
		t.Errorf("after 4th left ByteOffset = %d, want 0", off)
	}

	// Move right twice -> after 'é' (offset 3, column 2), then insert 'X'.
	env.KeyPress("right")
	env.KeyPress("right")
	env.SendKey(key.Key{Code: 'X', Text: "X"})
	env.Flush()

	if got := inp.Value(); got != "aéX🚀b" {
		t.Errorf("Value() = %q, want %q", got, "aéX🚀b")
	}
	testenv.ExpectScreen(t, env).ToContainText("•••••")
	testenv.Expect(t, inp).ToHaveCursorAt(3, 0)
}

func TestInput_MaskedMouseClickAndDragSelection_UTF8(t *testing.T) {
	env := testenv.New(t, 40, 5)
	defer env.Close()

	selBg := color.RGBA{R: 10, G: 20, B: 30, A: 255}
	inp := element.Input("aé🚀b").
		WithID("pwd").
		WithPassword(true).
		Style(style.S().SelectionBackground(selBg))

	env.Mount(inp)
	env.Flush()

	// Click at column 2 (start of 3rd glyph '🚀', real byte offset 3).
	env.Click(2, 0)
	env.Flush()
	if off := inp.Buffer().ByteOffset(); off != 3 {
		t.Errorf("click at x=2 gave ByteOffset = %d, want 3", off)
	}
	testenv.Expect(t, inp).ToHaveCursorAt(2, 0)

	// Click at column 3 (start of 4th glyph 'b', real byte offset 7).
	env.Click(3, 0)
	env.Flush()
	if off := inp.Buffer().ByteOffset(); off != 7 {
		t.Errorf("click at x=3 gave ByteOffset = %d, want 7", off)
	}
	testenv.Expect(t, inp).ToHaveCursorAt(3, 0)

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
	env.KeyPress("backspace")
	env.Flush()

	if got := inp.Value(); got != "ab" {
		t.Errorf("Value() after deleting selection = %q, want %q", got, "ab")
	}
	testenv.ExpectScreen(t, env).ToContainText("••")
	testenv.Expect(t, inp).ToHaveCursorAt(1, 0)
}

func TestInput_MaskedDynamicToggle(t *testing.T) {
	env := testenv.New(t, 40, 5)
	defer env.Close()

	// "🚀a": unmasked width is 3 cells (🚀=2, a=1); masked width is 2 cells (••).
	inp := element.Input("🚀a").WithID("pwd")
	env.Mount(inp)
	env.Flush()

	testenv.ExpectScreen(t, env).ToContainText("🚀 a")
	testenv.Expect(t, inp).ToHaveCursorAt(3, 0)

	// Toggle password on without changing buffer version.
	inp.WithPassword(true)
	env.Flush()

	testenv.ExpectScreen(t, env).
		ToContainText("••").
		ToNotContainText("🚀")
	testenv.Expect(t, inp).ToHaveCursorAt(2, 0)

	// Switch to custom mask rune '*'.
	inp.WithMask('*')
	env.Flush()
	testenv.ExpectScreen(t, env).ToContainText("**")
	testenv.Expect(t, inp).ToHaveCursorAt(2, 0)

	// Toggle masking completely off.
	inp.WithMask(0).WithPassword(false)
	env.Flush()
	testenv.ExpectScreen(t, env).ToContainText("🚀 a")
	testenv.Expect(t, inp).ToHaveCursorAt(3, 0)
}

func TestInput_MaskedHorizontalScroll(t *testing.T) {
	env := testenv.New(t, 20, 5)
	defer env.Close()

	inp := element.Input("").
		WithID("pwd").
		WithPassword(true).
		Style(style.S().Width(style.Cells(5)))

	env.Mount(inp)
	env.Flush()

	env.Play("1", "2", "3", "4", "5", "6", "7", "8")
	env.Flush()

	testenv.Expect(t, inp).ToHaveValue("12345678")
	sx, sy := inp.Scroll()
	if sx <= 0 || sy != 0 {
		t.Errorf("Scroll() = (%v, %v), want sx > 0 and sy == 0", sx, sy)
	}
	testenv.ExpectScreen(t, env).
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
	env := testenv.New(t, 30, 5)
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
	testenv.Expect(t, inp).ToHaveCursorAt(6, 1)

	// Click on the 3rd bullet (content x=2 -> screen x=4, y=1) -> byte offset 3 ('b').
	env.Click(4, 1)
	env.Flush()
	if got := inp.Buffer().ByteOffset(); got != 3 {
		t.Errorf("click on bordered+padded masked input offset = %d, want 3", got)
	}
	testenv.Expect(t, inp).ToHaveCursorAt(4, 1)
}

func TestInput_MaskedClipboardBlocksCopyCutAllowsPaste(t *testing.T) {
	env := testenv.New(t, 40, 5)
	defer env.Close()

	inp := element.Input("secret").WithID("pwd").WithPassword(true)
	env.Mount(inp)
	env.Flush()

	inp.SetSelectionRange(0, 6)
	env.Flush()

	d := event.NewDispatcher()
	path := []event.EventTarget{env.Document(), inp}

	copyEv := event.NewClipboardEvent(event.EventCopy, event.ClipboardCopy)
	d.Dispatch(copyEv, path)
	if copyEv.Text() != "" {
		t.Errorf("expected Copy on masked input to yield empty text, got %q", copyEv.Text())
	}
	if !copyEv.DefaultPrevented() || !copyEv.PropagationStopped() {
		t.Errorf("expected Copy on masked input to stop propagation and prevent default")
	}

	cutEv := event.NewClipboardEvent(event.EventCut, event.ClipboardCut)
	d.Dispatch(cutEv, path)
	if cutEv.Text() != "" {
		t.Errorf("expected Cut on masked input to yield empty text, got %q", cutEv.Text())
	}
	if inp.Value() != "secret" {
		t.Errorf("expected Cut on masked input not to delete value, got %v", inp.Value())
	}

	pasteEv := event.NewClipboardEvent(event.EventPaste, event.ClipboardPaste)
	pasteEv.SetText("123")
	d.Dispatch(pasteEv, path)
	inp.HandleDefaultAction(pasteEv)
	env.Flush()

	if inp.Value() != "123" {
		t.Errorf("expected Paste to replace selection with %q, got %v", "123", inp.Value())
	}
	testenv.ExpectScreen(t, env).
		ToContainText("•••").
		ToNotContainText("123")
}
