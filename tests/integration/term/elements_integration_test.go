package term_test

import (
	"context"
	"reflect"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/form"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/focus"
	"github.com/masterkeysrd/kite/kitex"

	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/term/termtest"
)

func mountElement(t *testing.T, n kitex.Node, doc dom.Document) dom.Node {
	node, _ := mountRoot(t, n, doc)
	return node
}
func mountRoot(t *testing.T, n kitex.Node, doc dom.Document) (dom.Node, *kitex.Root) {
	container := doc.CreateElement("box", nil)
	root := term.CreateRootIn(container)
	t.Cleanup(root.Unmount)
	root.Render(n)
	return container.FirstChild(), root
}

func mountedChildren(t *testing.T, n kitex.Node, doc dom.Document) []dom.Node {
	container := doc.CreateElement("box", nil)
	root := term.CreateRootIn(container)
	t.Cleanup(root.Unmount)
	root.Render(n)
	return slices.Collect(container.ChildNodes())
}

func TestElementFactories(t *testing.T) {
	// Test Element node factory (Button)
	btnProps := term.ButtonProps{
		ID:       "btn1",
		Class:    "primary",
		Disabled: true,
	}
	childText := kitex.Text("click me")
	btnNode := term.Button(btnProps, childText)

	if btnNode.TagName() != "button" {
		t.Errorf("expected tag name button, got %s", btnNode.TagName())
	}
	if btnNode.Props().(term.ButtonProps).ID != "btn1" {
		t.Errorf("expected ID btn1, got %s", btnNode.Props().(term.ButtonProps).ID)
	}
	if len(btnNode.Children()) != 1 {
		t.Errorf("expected 1 child for button, got %d", len(btnNode.Children()))
	}
	if btnNode.Children()[0] != childText {
		t.Errorf("unexpected child node in button")
	}

	// Test Box node factory
	boxProps := term.BoxProps{
		ID: "box1",
	}
	boxNode := term.Box(boxProps)
	if boxNode.TagName() != "box" {
		t.Errorf("expected tag name box, got %s", boxNode.TagName())
	}

	// Test list node factories
	ulNode := term.UL(term.ULProps{ID: "list1"}, term.LI(term.LIProps{}, kitex.Text("item")))
	if ulNode.TagName() != "ul" {
		t.Errorf("expected tag name ul, got %s", ulNode.TagName())
	}
	if ulNode.Props().(term.ULProps).ID != "list1" {
		t.Errorf("expected ID list1, got %s", ulNode.Props().(term.ULProps).ID)
	}
	if len(ulNode.Children()) != 1 {
		t.Errorf("expected 1 child for ul, got %d", len(ulNode.Children()))
	}
	if ulNode.Children()[0].TagName() != "li" {
		t.Errorf("expected child tag li, got %s", ulNode.Children()[0].TagName())
	}
}

func TestInstantiateAndUpdate(t *testing.T) {
	doc := dom.NewDocument()

	t.Run("Button instantiation and update", func(t *testing.T) {
		btnProps := term.ButtonProps{
			ID:       "btn1",
			Class:    "btn-class",
			Style:    style.S().Bold(true),
			Disabled: true,
			Active:   true,
		}
		btnNode := term.Button(btnProps)
		realNode, realNodeRoot := mountRoot(t, btnNode, doc)

		btnEl, ok := realNode.(*element.ButtonElement)
		if !ok {
			t.Fatalf("expected real node to be *element.ButtonElement, got %T", realNode)
		}

		if btnEl.ID() != "btn1" {
			t.Errorf("expected ID btn1, got %s", btnEl.ID())
		}
		if btnEl.Class() != "btn-class" {
			t.Errorf("expected class btn-class, got %s", btnEl.Class())
		}
		if !btnEl.IsDisabled() {
			t.Errorf("expected button to be disabled")
		}
		if !btnEl.RawStyle().BoldOpt().UnwrapOr(false) {
			t.Errorf("expected bold style to be true")
		}

		// Perform update
		newBtnProps := term.ButtonProps{
			ID:       "btn2",
			Class:    "btn-class-new",
			Style:    style.S().Bold(false),
			Disabled: false,
			Active:   false,
		}
		newBtnNode := term.Button(newBtnProps)
		realNodeRoot.Render(newBtnNode)

		if btnEl.ID() != "btn2" {
			t.Errorf("expected updated ID btn2, got %s", btnEl.ID())
		}
		if btnEl.Class() != "btn-class-new" {
			t.Errorf("expected updated class btn-class-new, got %s", btnEl.Class())
		}
		if btnEl.IsDisabled() {
			t.Errorf("expected button to be enabled after update")
		}
		if btnEl.RawStyle().BoldOpt().UnwrapOr(true) {
			t.Errorf("expected bold style to be false after update")
		}
	})

	t.Run("Checkbox instantiation and update", func(t *testing.T) {
		cbProps := term.CheckboxProps{
			ID:             "cb1",
			Checked:        false,
			UncheckedGlyph: "[off]",
			CheckedGlyph:   "[on]",
		}
		cbNode := term.Checkbox(cbProps)
		realNode, realNodeRoot := mountRoot(t, cbNode, doc)

		cbEl, ok := realNode.(*element.CheckboxElement)
		if !ok {
			t.Fatalf("expected *element.CheckboxElement, got %T", realNode)
		}

		if cbEl.Checked() {
			t.Errorf("expected checkbox to be unchecked")
		}

		// Update checked state and glyphs
		newCbProps := term.CheckboxProps{
			ID:             "cb1",
			Checked:        true,
			UncheckedGlyph: "[off]",
			CheckedGlyph:   "[on]",
		}
		newCbNode := term.Checkbox(newCbProps)
		realNodeRoot.Render(newCbNode)

		if !cbEl.Checked() {
			t.Errorf("expected checkbox to be checked after update")
		}
	})

	t.Run("List instantiation and update", func(t *testing.T) {
		ulProps := term.ULProps{
			ID:    "list1",
			Class: "items",
			Style: style.S().ListStyleType(style.ListStyleSquare),
		}
		ulNode := term.UL(ulProps, term.LI(term.LIProps{}, kitex.Text("one")))
		realNode, realNodeRoot := mountRoot(t, ulNode, doc)

		ulEl, ok := realNode.(*element.UnorderedListElement)
		if !ok {
			t.Fatalf("expected *element.UnorderedListElement, got %T", realNode)
		}

		if ulEl.ID() != "list1" {
			t.Errorf("expected ID list1, got %s", ulEl.ID())
		}
		if ulEl.Class() != "items" {
			t.Errorf("expected class items, got %s", ulEl.Class())
		}
		if ulEl.RawStyle().ListStyleTypeOpt().Value() != style.ListStyleSquare {
			t.Errorf("expected list style square, got %v", ulEl.RawStyle().ListStyleTypeOpt().Value())
		}

		newULProps := term.ULProps{
			ID:    "list2",
			Class: "items-updated",
			Style: style.S().ListStyleType(style.ListStyleCircle),
		}
		newULNode := term.UL(newULProps, term.LI(term.LIProps{}, kitex.Text("one")))
		realNodeRoot.Render(newULNode)

		if ulEl.ID() != "list2" {
			t.Errorf("expected updated ID list2, got %s", ulEl.ID())
		}
		if ulEl.Class() != "items-updated" {
			t.Errorf("expected updated class items-updated, got %s", ulEl.Class())
		}
		if ulEl.RawStyle().ListStyleTypeOpt().Value() != style.ListStyleCircle {
			t.Errorf("expected updated list style circle, got %v", ulEl.RawStyle().ListStyleTypeOpt().Value())
		}
	})

	t.Run("Input and TextArea instantiation and update", func(t *testing.T) {
		inpProps := term.InputProps{
			ID:    "inp1",
			Value: "initial input",
		}
		inpNode := term.Input(inpProps)
		realInpHost, realInpRoot := mountRoot(t, inpNode, doc)
		realInp := realInpHost.(*element.InputElement)

		if realInp.Value() != "initial input" {
			t.Errorf("expected value 'initial input', got %s", realInp.Value())
		}

		newInpProps := term.InputProps{
			ID:    "inp1",
			Value: "updated input",
		}
		newInpNode := term.Input(newInpProps)
		realInpRoot.Render(newInpNode)

		if realInp.Value() != "updated input" {
			t.Errorf("expected updated value 'updated input', got %s", realInp.Value())
		}

		// TextArea
		txaProps := term.TextAreaProps{
			ID:    "txa1",
			Value: "initial text",
		}
		txaNode := term.TextArea(txaProps)
		realTxaHost, realTxaRoot := mountRoot(t, txaNode, doc)
		realTxa := realTxaHost.(*element.TextAreaElement)

		if realTxa.Value() != "initial text" {
			t.Errorf("expected value 'initial text', got %s", realTxa.Value())
		}

		newTxaProps := term.TextAreaProps{
			ID:    "txa1",
			Value: "updated text",
		}
		newTxaNode := term.TextArea(newTxaProps)
		realTxaRoot.Render(newTxaNode)

		if realTxa.Value() != "updated text" {
			t.Errorf("expected updated value 'updated text', got %s", realTxa.Value())
		}
	})

	t.Run("Radio and RadioGroup instantiation and update", func(t *testing.T) {
		rProps := term.RadioProps{
			ID:    "r1",
			Value: "val1",
		}
		rNode := term.Radio(rProps)
		realRadioHost, realRadioRoot := mountRoot(t, rNode, doc)
		realRadio := realRadioHost.(*element.RadioElement)

		if realRadio.Value() != "val1" {
			t.Errorf("expected value val1, got %s", realRadio.Value())
		}

		// Update value via reflection
		newRProps := term.RadioProps{
			ID:    "r1",
			Value: "val2",
		}
		newRNode := term.Radio(newRProps)
		realRadioRoot.Render(newRNode)

		if realRadio.Value() != "val2" {
			t.Errorf("expected updated value val2, got %s", realRadio.Value())
		}
	})

	t.Run("Select and Option instantiation and update", func(t *testing.T) {
		optProps := term.OptionProps{
			ID:    "opt1",
			Text:  "Option 1",
			Value: "val1",
		}
		optNode := term.Option(optProps)
		realOptHost, realOptRoot := mountRoot(t, optNode, doc)
		realOpt := realOptHost.(*element.OptionElement)

		// Reflection updates text/value
		newOptProps := term.OptionProps{
			ID:    "opt1",
			Text:  "Option 1 New",
			Value: "val1_new",
		}
		newOptNode := term.Option(newOptProps)
		realOptRoot.Render(newOptNode)

		// Check unexported fields using reflection in test
		optVal := reflect.ValueOf(realOpt).Elem()
		if optVal.FieldByName("text").String() != "Option 1 New" {
			t.Errorf("expected text option field to update")
		}
		if optVal.FieldByName("value").String() != "val1_new" {
			t.Errorf("expected value option field to update")
		}

		// SelectElement
		selProps := term.SelectProps{
			ID:    "sel1",
			Value: "val1",
		}
		selNode := term.Select(selProps)
		realSelHost, realSelRoot := mountRoot(t, selNode, doc)
		realSel := realSelHost.(*element.SelectElement)

		if realSel.Value() != "val1" {
			t.Errorf("expected select value val1, got %s", realSel.Value())
		}

		// Update select value
		newSelProps := term.SelectProps{
			ID:    "sel1",
			Value: "val2",
		}
		newSelNode := term.Select(newSelProps)
		realSelRoot.Render(newSelNode)

		if realSel.Value() != "val2" {
			t.Errorf("expected updated select value val2, got %s", realSel.Value())
		}
	})

	t.Run("Select VDOM children option synchronization", func(t *testing.T) {
		container := element.NewBox(doc)

		selNode := term.Select(term.SelectProps{
			Name:  "role",
			Value: "admin",
		},
			term.Option(term.OptionProps{Text: "Administrator", Value: "admin"}),
			term.Option(term.OptionProps{Text: "User", Value: "user"}),
		)

		mounted := term.CreateRootIn(container)
		defer mounted.Unmount()
		mounted.Render(selNode)

		realSel := container.FirstChild().(*element.SelectElement)

		uaRoot := internaldom.UARoot(realSel).(dom.Element)
		triggerBtn := uaRoot.FirstChild().(*element.ButtonElement)

		btnText := triggerBtn.TextContent()
		if btnText != "Administrator▼" {
			t.Errorf("expected button text to be 'Administrator▼', got %q (this means select options were not synchronized)", btnText)
		}
	})

	t.Run("Table, TD, TR, THead, TBody, TFoot instantiation and update", func(t *testing.T) {
		tdProps := term.TDProps{
			ID:      "td1",
			ColSpan: 2,
			RowSpan: 3,
		}
		tdNode := term.TD(tdProps)
		realTdHost, realTdRoot := mountRoot(t, tdNode, doc)
		realTd := realTdHost.(*element.TableCellElement)

		if realTd.ColSpan() != 2 {
			t.Errorf("expected colSpan 2, got %d", realTd.ColSpan())
		}
		if realTd.RowSpan() != 3 {
			t.Errorf("expected rowSpan 3, got %d", realTd.RowSpan())
		}

		newTdProps := term.TDProps{
			ID:      "td1",
			ColSpan: 1,
			RowSpan: 1,
		}
		newTdNode := term.TD(newTdProps)
		realTdRoot.Render(newTdNode)

		if realTd.ColSpan() != 1 {
			t.Errorf("expected updated colSpan 1, got %d", realTd.ColSpan())
		}
		if realTd.RowSpan() != 1 {
			t.Errorf("expected updated rowSpan 1, got %d", realTd.RowSpan())
		}
	})

	t.Run("Overlay and Dialog instantiation and update", func(t *testing.T) {
		overlayProps := term.OverlayProps{
			ID:        "over1",
			ZIndex:    10,
			Placement: geom.PlacementTop,
			Flip:      true,
		}
		overlayNode := term.Overlay(overlayProps, nil)
		realOverlayHost, realOverlayRoot := mountRoot(t, overlayNode, doc)
		realOverlay := realOverlayHost.(*element.OverlayElement)

		if realOverlay.Placement() != geom.PlacementTop {
			t.Errorf("expected overlay placement top")
		}

		newOverlayProps := term.OverlayProps{
			ID:        "over1",
			ZIndex:    20,
			Placement: geom.PlacementBottom,
			Flip:      false,
		}
		newOverlayNode := term.Overlay(newOverlayProps, nil)
		realOverlayRoot.Render(newOverlayNode)

		if realOverlay.Placement() != geom.PlacementBottom {
			t.Errorf("expected updated overlay placement bottom")
		}

		// Dialog
		dialogProps := term.DialogProps{
			ID:     "dial1",
			ZIndex: 50,
		}
		dialogNode := term.Dialog(dialogProps, nil)
		realDialogHost, realDialogRoot := mountRoot(t, dialogNode, doc)
		realDialog := realDialogHost.(*element.DialogElement)

		newDialogProps := term.DialogProps{
			ID:     "dial1",
			ZIndex: 100,
		}
		newDialogNode := term.Dialog(newDialogProps, nil)
		realDialogRoot.Render(newDialogNode)

		dialVal := reflect.ValueOf(realDialog).Elem()
		if dialVal.FieldByName("zIndex").Int() != 100 {
			t.Errorf("expected dialog zIndex field to be updated to 100")
		}
	})
}

func TestEventListenersUpdate(t *testing.T) {
	doc := dom.NewDocument()

	var clickCount1, clickCount2 int
	fn1 := func(e *event.MouseEvent) { clickCount1++ }
	fn2 := func(e *event.MouseEvent) { clickCount2++ }

	btnNode1 := term.Button(term.ButtonProps{
		OnClick: fn1,
	})
	realBtnHost, realBtnRoot := mountRoot(t, btnNode1, doc)
	realBtn := realBtnHost.(*element.ButtonElement)

	// Trigger click on realBtn
	realBtn.DispatchEvent(event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonLeft, 0))
	if clickCount1 != 1 {
		t.Errorf("expected clickCount1 to be 1, got %d", clickCount1)
	}

	// Update to fn2
	btnNode2 := term.Button(term.ButtonProps{
		OnClick: fn2,
	})
	realBtnRoot.Render(btnNode2)

	// Trigger click on realBtn again
	realBtn.DispatchEvent(event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonLeft, 0))
	if clickCount1 != 1 {
		t.Errorf("expected clickCount1 to stay 1, got %d", clickCount1)
	}
	if clickCount2 != 1 {
		t.Errorf("expected clickCount2 to be 1, got %d", clickCount2)
	}

	// Update to nil (remove listener)
	btnNode3 := term.Button(term.ButtonProps{
		OnClick: nil,
	})
	realBtnRoot.Render(btnNode3)

	// Trigger click on realBtn again
	realBtn.DispatchEvent(event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonLeft, 0))
	if clickCount2 != 1 {
		t.Errorf("expected clickCount2 to stay 1, got %d", clickCount2)
	}

	// Clear all subscriptions
	term.ClearAllSubscriptions(realBtn)
}

func TestEventListenersClosureUpdate(t *testing.T) {
	doc := dom.NewDocument()

	var calledWithVal int
	makeBtn := func(val int) kitex.Node {
		return term.Button(term.ButtonProps{
			OnClick: func(e *event.MouseEvent) {
				calledWithVal = val
			},
		})
	}

	btnNode1 := makeBtn(10)
	realBtnHost, realBtnRoot := mountRoot(t, btnNode1, doc)
	realBtn := realBtnHost.(*element.ButtonElement)

	// Trigger click on realBtn
	realBtn.DispatchEvent(event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonLeft, 0))
	if calledWithVal != 10 {
		t.Errorf("expected calledWithVal to be 10, got %d", calledWithVal)
	}

	// Update to a new button rendering with a new closure capturing 20
	btnNode2 := makeBtn(20)
	realBtnRoot.Render(btnNode2)

	// Trigger click on realBtn again
	realBtn.DispatchEvent(event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonLeft, 0))
	if calledWithVal != 20 {
		t.Errorf("expected calledWithVal to be updated to 20, got %d (closure was not updated)", calledWithVal)
	}

	// Clear all subscriptions
	term.ClearAllSubscriptions(realBtn)
}

func TestElementRefWiring(t *testing.T) {
	doc := dom.NewDocument()

	// 1. Test Ref with Box (uses BoxProps = ElementProps)
	boxRef := kitex.CreateRef[dom.Element]()
	boxNode := term.Box(term.BoxProps{
		Ref: boxRef,
		ID:  "my-box",
	})
	realBox := mountElement(t, boxNode, doc)
	if boxRef.Current == nil {
		t.Fatalf("expected boxRef.Current to be populated")
	}
	if boxRef.Current != realBox {
		t.Errorf("expected boxRef.Current to be realBox, got %v", boxRef.Current)
	}

	// 2. Test Ref with Button (uses custom ButtonProps struct)
	btnRef := kitex.CreateRef[*element.ButtonElement]()
	btnNode := term.Button(term.ButtonProps{
		Ref: btnRef,
		ID:  "my-btn",
	})
	realBtn := mountElement(t, btnNode, doc)
	if btnRef.Current == nil {
		t.Fatalf("expected btnRef.Current to be populated")
	}
	if btnRef.Current != realBtn {
		t.Errorf("expected btnRef.Current to be realBtn, got %v", btnRef.Current)
	}

	// 3. Test Ref with reconciler Render()
	container := element.NewBox(doc)
	reconcileRef := kitex.CreateRef[dom.Element]()

	mounted := term.CreateRootIn(container)
	defer mounted.Unmount()
	mounted.Render(term.Box(term.BoxProps{
		Ref: reconcileRef,
		ID:  "reconciled-box",
	}))

	if reconcileRef.Current == nil {
		t.Fatalf("expected reconcileRef.Current to be populated after Render")
	}
	realReconciledBox := container.FirstChild().(dom.Element)
	if reconcileRef.Current != realReconciledBox {
		t.Errorf("expected reconcileRef.Current to match container first child, got %v", reconcileRef.Current)
	}
}

func BenchmarkVDOMConstruction(b *testing.B) {
	kitex.EnableDevMode = false

	for b.Loop() {
		_ = term.Box(term.BoxProps{
			ID:    "container",
			Class: "wrapper",
		},
			term.Button(term.ButtonProps{
				ID:       "btn-ok",
				Disabled: true,
			}, kitex.Text("OK")),
			term.Button(term.ButtonProps{
				ID: "btn-cancel",
			}, kitex.Text("Cancel")),
		)
	}
}

func TestInput_ProgrammaticClearFocusReconciliation(t *testing.T) {

	doc := dom.NewDocument()
	fm := focus.NewManager(doc, event.NewDispatcher())
	internaldom.SetFocusHandle(doc, fm)

	type State struct {
		value string
	}
	state := &State{value: "hello"}

	App := kitex.FC("App", func(_ kitex.NoProps) kitex.Node {
		return term.Input(term.InputProps{
			ID:    "inp1",
			Value: state.value,
		})
	})

	container := doc.CreateElement("container", nil)
	doc.AppendChild(container)
	mounted := term.CreateRootIn(container)
	defer mounted.Unmount()
	mounted.Render(App())

	realInp := container.FirstChild().(*element.InputElement)

	// Focus the input
	fm.Focus(realInp)
	if fm.Current() != realInp {
		t.Fatalf("expected input to be focused, got %v", fm.Current())
	}

	// Change state value to empty (clear programmatically) and re-render
	state.value = ""
	mounted.Render(App())

	// Verify it remains focused
	if fm.Current() != realInp {
		t.Errorf("after programmatic VDOM clear: focused element = %v, want input", fm.Current())
	}
}

func TestVDOMAttributes(t *testing.T) {
	doc := dom.NewDocument()

	// Initial render with attributes
	boxNode := term.Box(term.BoxProps{
		Attributes: map[string]string{
			"type": "button",
			"name": "submit-btn",
		},
	})
	realNode, realNodeRoot := mountRoot(t, boxNode, doc)
	if realNode == nil {
		t.Fatal("expected real DOM node")
	}
	el, ok := realNode.(dom.Element)
	if !ok {
		t.Fatal("expected real DOM element")
	}

	val, ok := el.Attribute("type")
	if !ok || val != "button" {
		t.Errorf("expected attribute 'type' to be 'button', got %q, ok=%t", val, ok)
	}

	val, ok = el.Attribute("name")
	if !ok || val != "submit-btn" {
		t.Errorf("expected attribute 'name' to be 'submit-btn', got %q, ok=%t", val, ok)
	}

	// Update attributes (modify one, delete one, add one)
	newBoxNode := term.Box(term.BoxProps{
		Attributes: map[string]string{
			"type":  "submit",
			"value": "go",
		},
	})
	realNodeRoot.Render(newBoxNode)

	// 'type' should be updated to 'submit'
	val, ok = el.Attribute("type")
	if !ok || val != "submit" {
		t.Errorf("expected attribute 'type' to be updated to 'submit', got %q, ok=%t", val, ok)
	}

	// 'name' should be removed
	if el.HasAttribute("name") {
		t.Error("expected attribute 'name' to be removed")
	}

	// 'value' should be added
	val, ok = el.Attribute("value")
	if !ok || val != "go" {
		t.Errorf("expected attribute 'value' to be 'go', got %q, ok=%t", val, ok)
	}
}

func TestInputAndTextAreaCursorPreservation(t *testing.T) {
	doc := dom.NewDocument()

	// 1. Input Cursor Preservation Test
	inpProps := term.InputProps{
		ID:    "inp1",
		Value: "hello",
	}
	inpNode := term.Input(inpProps)
	realInpHost, realInpRoot := mountRoot(t, inpNode, doc)
	realInp := realInpHost.(*element.InputElement)

	// Set selection/cursor position in the middle
	realInp.SetSelectionRange(2, 2)
	start, end := realInp.SelectionRange()
	if start != 2 || end != 2 {
		t.Fatalf("expected selection range (2, 2), got (%d, %d)", start, end)
	}

	// Update with the same value
	newInpProps := term.InputProps{
		ID:    "inp1",
		Value: "hello",
	}
	newInpNode := term.Input(newInpProps)
	realInpRoot.Render(newInpNode)

	// Cursor position should be preserved (not reset to 5)
	start, end = realInp.SelectionRange()
	if start != 2 || end != 2 {
		t.Errorf("expected input selection range (2, 2) to be preserved, but got (%d, %d)", start, end)
	}

	// 2. TextArea Cursor Preservation Test
	txaProps := term.TextAreaProps{
		ID:    "txa1",
		Value: "hello",
	}
	txaNode := term.TextArea(txaProps)
	realTxaHost, realTxaRoot := mountRoot(t, txaNode, doc)
	realTxa := realTxaHost.(*element.TextAreaElement)

	// Set selection/cursor position in the middle
	realTxa.SetSelectionRange(2, 2)
	start, end = realTxa.SelectionRange()
	if start != 2 || end != 2 {
		t.Fatalf("expected selection range (2, 2), got (%d, %d)", start, end)
	}

	// Update with the same value
	newTxaProps := term.TextAreaProps{
		ID:    "txa1",
		Value: "hello",
	}
	newTxaNode := term.TextArea(newTxaProps)
	realTxaRoot.Render(newTxaNode)

	// Cursor position should be preserved (not reset to 5)
	start, end = realTxa.SelectionRange()
	if start != 2 || end != 2 {
		t.Errorf("expected textarea selection range (2, 2) to be preserved, but got (%d, %d)", start, end)
	}
}

func TestAttributesForwardingOnAllProps(t *testing.T) {
	doc := dom.NewDocument()
	attrs := map[string]string{"data-test": "ok", "aria-label": "lbl"}

	nodes := []kitex.Node{
		term.Button(term.ButtonProps{Attributes: attrs}),
		term.Checkbox(term.CheckboxProps{Attributes: attrs}),
		term.RadioGroup(term.RadioGroupProps{Attributes: attrs}),
		term.Radio(term.RadioProps{Attributes: attrs}),
		term.Select(term.SelectProps{Attributes: attrs}),
		term.Option(term.OptionProps{Attributes: attrs}),
		term.Input(term.InputProps{Attributes: attrs}),
		term.TextArea(term.TextAreaProps{Attributes: attrs}),
		term.TD(term.TDProps{Attributes: attrs}),
		term.Overlay(term.OverlayProps{Attributes: attrs}, nil),
		term.Dialog(term.DialogProps{Attributes: attrs}, nil),
		term.Form(term.FormProps{Attributes: attrs}),
	}

	for _, n := range nodes {
		el := mountElement(t, n, doc).(dom.Element)
		if got, ok := el.Attribute("data-test"); !ok || got != "ok" {
			t.Errorf("%s dropped data-test attribute: got (%q, %v)", n.TagName(), got, ok)
		}
		if got, ok := el.Attribute("aria-label"); !ok || got != "lbl" {
			t.Errorf("%s dropped aria-label attribute: got (%q, %v)", n.TagName(), got, ok)
		}
	}
}

func TestControlledPropParity_AndTypedEvents(t *testing.T) {
	doc := dom.NewDocument()

	t.Run("Button OnPress and OnClick coexist", func(t *testing.T) {
		clicks := 0
		presses := 0
		btnNode := term.Button(term.ButtonProps{
			OnClick: func(e *event.MouseEvent) { clicks++ },
			OnPress: func() { presses++ },
		})
		btnHost, btnRoot := mountRoot(t, btnNode, doc)
		btn := btnHost.(*element.ButtonElement)
		btn.DispatchEvent(event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonLeft, 0))
		btn.DispatchEvent(event.NewKeyEvent(event.EventKeyDown, key.Key{Code: key.KeyEnter}))
		if clicks != 2 || presses != 2 {
			t.Fatalf("expected clicks=2 presses=2, got clicks=%d presses=%d", clicks, presses)
		}

		// Updating OnClick must not drop OnPress.
		btnNode2 := term.Button(term.ButtonProps{
			OnClick: nil,
			OnPress: btnNode.Props().(term.ButtonProps).OnPress,
		})
		btnRoot.Render(btnNode2)
		btn.DispatchEvent(event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonLeft, 0))
		if clicks != 2 || presses != 3 {
			t.Fatalf("expected clicks=2 presses=3 after removing OnClick, got clicks=%d presses=%d", clicks, presses)
		}
	})

	t.Run("Input OnValueChange and OnInput", func(t *testing.T) {
		var vals []string
		var inputs []string
		inpNode := term.Input(term.InputProps{
			Value:         "a",
			OnValueChange: func(v string) { vals = append(vals, v) },
			OnInput:       func(e *event.InputEvent) { inputs = append(inputs, e.Value) },
		})
		inp := mountElement(t, inpNode, doc).(*element.InputElement)
		inp.DispatchEvent(event.NewKeyEvent(event.EventKeyDown, key.Key{Code: 'b', Text: "b"}))
		if len(vals) != 1 || vals[0] != "ab" {
			t.Fatalf("expected OnValueChange [\"ab\"], got %v", vals)
		}
		if len(inputs) != 1 || inputs[0] != "ab" {
			t.Fatalf("expected OnInput [\"ab\"], got %v", inputs)
		}
	})

	t.Run("TextArea OnValueChange and OnInput", func(t *testing.T) {
		var vals []string
		var inputs []string
		txaNode := term.TextArea(term.TextAreaProps{
			Value:         "x",
			OnValueChange: func(v string) { vals = append(vals, v) },
			OnInput:       func(e *event.InputEvent) { inputs = append(inputs, e.Value) },
		})
		txa := mountElement(t, txaNode, doc).(*element.TextAreaElement)
		txa.DispatchEvent(event.NewKeyEvent(event.EventKeyDown, key.Key{Code: 'y', Text: "y"}))
		if len(vals) != 1 || vals[0] != "xy" {
			t.Fatalf("expected OnValueChange [\"xy\"], got %v", vals)
		}
		if len(inputs) != 1 || inputs[0] != "xy" {
			t.Fatalf("expected OnInput [\"xy\"], got %v", inputs)
		}
	})

	t.Run("Checkbox OnCheckedChange", func(t *testing.T) {
		var states []bool
		cbNode := term.Checkbox(term.CheckboxProps{
			Checked:         false,
			OnCheckedChange: func(checked bool) { states = append(states, checked) },
		})
		cb := mountElement(t, cbNode, doc).(*element.CheckboxElement)
		cb.DispatchEvent(event.NewKeyEvent(event.EventKeyDown, key.Key{Code: ' '}))
		if len(states) != 1 || states[0] != true {
			t.Fatalf("expected OnCheckedChange [true], got %v", states)
		}
	})
}

func BenchmarkBox_Props(b *testing.B) {
	kitex.EnableDevMode = false
	s := style.S().Padding(1, 2).Bold(true)
	c1 := kitex.Text("one")
	c2 := kitex.Text("two")
	b.ReportAllocs()
	for b.Loop() {
		_ = term.Box(term.BoxProps{Style: s}, c1, c2)
	}
}

func BenchmarkBox_Style(b *testing.B) {
	kitex.EnableDevMode = false
	s := style.S().Padding(1, 2).Bold(true)
	c1 := kitex.Text("one")
	c2 := kitex.Text("two")
	b.ReportAllocs()
	for b.Loop() {
		_ = term.Box.Style(s, c1, c2)
	}
}

func TestInputProps_MaskAndPassword(t *testing.T) {
	doc := dom.NewDocument()
	container := element.NewBox(doc)

	getUAText := func(inp *element.InputElement) string {
		uaRoot := internaldom.UARoot(inp)
		uaDiv := uaRoot.FirstChild()
		for c := uaDiv.FirstChild(); c != nil; c = c.NextSibling() {
			if tn, ok := c.(dom.TextNode); ok {
				return tn.Data()
			}
		}
		return ""
	}

	// 1. Mount with Password: true
	mounted := term.CreateRootIn(container)
	defer mounted.Unmount()
	mounted.Render(term.Input(term.InputProps{
		ID:       "pwd",
		Name:     "password",
		Value:    "secret",
		Password: true,
	}))

	realInp := container.FirstChild().(*element.InputElement)
	if !realInp.Password() {
		t.Error("expected Password() == true on mount")
	}
	if realInp.Mask() != element.DefaultPasswordMask {
		t.Errorf("expected Mask() == %q, got %q", element.DefaultPasswordMask, realInp.Mask())
	}
	if realInp.Value() != "secret" {
		t.Errorf("expected Value() == %q, got %v", "secret", realInp.Value())
	}
	if got := getUAText(realInp); got != "••••••" {
		t.Errorf("expected UA text %q, got %q", "••••••", got)
	}

	// 2. Update to custom Mask: '*' while keeping Password: true
	mounted.Render(term.Input(term.InputProps{
		ID:       "pwd",
		Name:     "password",
		Value:    "secret",
		Password: true,
		Mask:     '*',
	}))

	if realInp.Mask() != '*' {
		t.Errorf("expected Mask() == '*', got %q", realInp.Mask())
	}
	if got := getUAText(realInp); got != "******" {
		t.Errorf("expected UA text %q, got %q", "******", got)
	}

	// 3. Clear custom Mask back to 0 while keeping Password: true -> reverts to '•'
	mounted.Render(term.Input(term.InputProps{
		ID:       "pwd",
		Name:     "password",
		Value:    "secret",
		Password: true,
		Mask:     0,
	}))

	if realInp.Mask() != element.DefaultPasswordMask {
		t.Errorf("expected Mask() == %q, got %q", element.DefaultPasswordMask, realInp.Mask())
	}
	if got := getUAText(realInp); got != "••••••" {
		t.Errorf("expected UA text %q, got %q", "••••••", got)
	}

	// 4. Toggle Password off -> unmasked
	mounted.Render(term.Input(term.InputProps{
		ID:       "pwd",
		Name:     "password",
		Value:    "secret",
		Password: false,
	}))

	if realInp.Password() || realInp.Mask() != 0 {
		t.Errorf("expected unmasked state, got Password=%v Mask=%q", realInp.Password(), realInp.Mask())
	}
	if got := getUAText(realInp); got != "secret" {
		t.Errorf("expected UA text %q, got %q", "secret", got)
	}
}

func TestStyleSourceLines(t *testing.T) {
	kitex.EnableDevMode = true
	defer func() { kitex.EnableDevMode = false }()
	_, _, expectedBoxStyleLine, _ := runtime.Caller(0)
	n5 := term.Box.Style(style.S().Bold(true), kitex.Text("styled"))
	_, _, expectedInputStyleLine, _ := runtime.Caller(0)
	n6 := term.Input.Style(style.S().Padding(0, 1))

	cases := []struct {
		name          string
		node          kitex.Node
		checkDeclLine bool
		declLine      int
		instLine      int
	}{

		{"Box.Style()", n5, false, 0, expectedBoxStyleLine + 1},
		{"Input.Style()", n6, false, 0, expectedInputStyleLine + 1},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st := tc.node
			declFile, declLine, instFile, instLine := kitex.SourceOf(st)
			if declFile == "" || instFile == "" {
				t.Fatalf("expected non-empty files, got decl=%q inst=%q", declFile, instFile)
			}
			if tc.checkDeclLine && declLine != tc.declLine {
				t.Errorf("declLine = %d, want %d", declLine, tc.declLine)
			}
			if instLine != tc.instLine {
				t.Errorf("instLine = %d, want %d", instLine, tc.instLine)
			}
		})
	}
}

type TestData struct {
	Name     string `json:"name"`
	Age      int    `json:"age"`
	IsActive bool   `json:"is_active"`
}

func TestFormModesAndReset(t *testing.T) {
	modes := []form.ValidationMode{
		form.ValidateOnSubmit,
		form.ValidateOnChange,
		form.ValidateOnBlur,
	}
	for _, mode := range modes {
		var api form.API[TestData]
		comp := kitex.FC("form", func(kitex.NoProps) kitex.Node {
			api = form.Use(form.Options[TestData]{
				Mode:          mode,
				InitialValues: TestData{Name: "initial"},
				Validate: func(TestData) map[string]string {
					return map[string]string{"name": "invalid"}
				},
			})
			return term.Form(
				term.FormProps{Ref: api.Ref},
				term.Input(term.InputProps{Name: "name", Value: "initial"}),
			)
		})
		h := termtest.Render(t, comp())
		f := api.Ref.Current
		inp := f.FirstChild().EventTarget().(*element.InputElement)
		inp.SetValue("edited")
		inp.DispatchEvent(event.NewChange("edited"))
		s := api.State()
		wantValid := mode != form.ValidateOnChange
		if !s.IsDirty || s.Values.Name != "edited" || s.IsValid != wantValid {
			t.Fatalf("mode %d after edit: %+v", mode, s)
		}
		inp.DispatchEvent(event.NewBaseEvent(event.EventFocusOut, inp, true))
		s = api.State()
		if !s.Touched["name"] || s.IsValid != (mode == form.ValidateOnSubmit) {
			t.Fatalf("mode %d after blur: %+v", mode, s)
		}
		api.HandleSubmit(nil)(f.Values())
		if api.State().SubmitCount != 1 {
			t.Fatal("invalid attempt not counted")
		}
		api.SetError("root", "failed")
		api.ClearErrors("name")
		if api.State().IsValid || len(api.State().Errors) != 1 {
			t.Fatal(api.State())
		}
		api.ClearErrors()
		if !api.State().IsValid {
			t.Fatal(api.State())
		}
		api.Reset(TestData{Name: "override"})
		h.Flush()
		if inp.Value() != "override" || api.State().Values.Name != "override" {
			t.Fatal(api.State())
		}
		f.Reset()
		s = api.State()
		if s.IsDirty || s.SubmitCount != 0 || s.IsSubmitting || len(s.Touched) != 0 {
			t.Fatalf("after reset: %+v", s)
		}
		if s.Values.Name != "initial" || inp.Value() != "initial" {
			t.Fatal(s)
		}
		h.Unmount()
	}
}

func TestAsyncSubmitReset_MainThreadSafe(t *testing.T) {
	var api form.API[TestData]
	done := make(chan struct{})

	comp := kitex.FC("asyncReset", func(kitex.NoProps) kitex.Node {
		f := form.Use(form.Options[TestData]{InitialValues: TestData{Name: ""}})
		api = f
		return term.Form(
			term.FormProps{
				Ref: f.Ref,
				OnSubmit: f.HandleSubmitAsync(func(_ context.Context, _ TestData) error {
					f.Reset()
					close(done)
					return nil
				}),
			},
			term.Input(term.InputProps{Name: "name"}),
		)
	})

	h := termtest.Render(t, comp())
	defer h.Unmount()

	f := api.Ref.Current
	inp := f.FirstChild().EventTarget().(*element.InputElement)
	inp.SetValue("typed")
	f.Submit()

	// Flush on the main thread while async worker runs and calls api.Reset().
	h.Flush()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for async submit")
	}

	termtest.Eventually(t, func() bool {
		h.Flush()
		return inp.Value() == "" && !api.State().IsSubmitting
	}, 2*time.Second)
}

func TestReset_UnselectedRadioAndNilBoolPointer(t *testing.T) {
	type Prefs struct {
		Plan   string
		Notify *bool
	}

	var api form.API[Prefs]
	comp := kitex.FC("prefs", func(kitex.NoProps) kitex.Node {
		api = form.Use(form.Options[Prefs]{})
		return term.Form(
			term.FormProps{Ref: api.Ref},
			term.RadioGroup(
				term.RadioGroupProps{},
				term.Radio(term.RadioProps{Name: "plan", Value: "free"}),
				term.Radio(term.RadioProps{Name: "plan", Value: "pro"}),
			),
			term.Checkbox(term.CheckboxProps{Name: "notify", Checked: true}),
		)
	})

	h := termtest.Render(t, comp())
	defer h.Unmount()

	f := api.Ref.Current
	rg := f.FirstChild().EventTarget().(*element.RadioGroupElement)
	cb := f.LastChild().EventTarget().(*element.CheckboxElement)
	if rg.Value() != "" || !cb.Checked() {
		t.Fatalf("unexpected initial state: rg=%q cb=%v", rg.Value(), cb.Checked())
	}

	api.Reset(Prefs{Plan: "pro", Notify: nil})
	h.Flush()

	if rg.Value() != "pro" {
		t.Fatalf("radio group value after Reset = %q, want %q", rg.Value(), "pro")
	}
	if cb.Checked() {
		t.Fatal("checkbox should be unchecked after Reset with nil *bool")
	}
}

func TestHeaderCellUsesTableCellLayout(t *testing.T) {
	doc := dom.NewDocument()
	nodes := mountedChildren(t, term.TH(term.THProps{ColSpan: 2}, kitex.Text("Heading")), doc)
	if len(nodes) != 1 {
		t.Fatalf("header produced %d nodes", len(nodes))
	}
	cell, ok := nodes[0].(*element.TableCellElement)
	if !ok || cell.NodeName() != "th" || cell.ColSpan() != 2 {
		t.Fatalf("unexpected header cell: %#v", nodes[0])
	}
}
