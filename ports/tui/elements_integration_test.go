package tui_test

import (
	"reflect"
	"runtime"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/internal/focus"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitextest"
	"github.com/masterkeysrd/kite/ports/tui"
	"github.com/masterkeysrd/kite/ports/tui/element"
	"github.com/masterkeysrd/kite/ports/tui/style"
)

func instantiateElement(n kitex.Node, doc dom.Document) dom.Node {
	reals := tui.Instantiate(n, doc)
	if len(reals) == 0 {
		return nil
	}
	return reals[0]
}

func updateElement(n kitex.Node, el dom.Node, old kitex.Node) {
	tui.Update(n, []dom.Node{el}, old)
}

func TestElementFactories(t *testing.T) {
	// Test Element node factory (Button)
	btnProps := tui.ButtonProps{
		ID:       "btn1",
		Class:    "primary",
		Disabled: true,
	}
	childText := kitex.Text("click me")
	btnNode := tui.Button(btnProps, childText)

	if btnNode.TagName() != "button" {
		t.Errorf("expected tag name button, got %s", btnNode.TagName())
	}
	if btnNode.Props().(tui.ButtonProps).ID != "btn1" {
		t.Errorf("expected ID btn1, got %s", btnNode.Props().(tui.ButtonProps).ID)
	}
	if len(btnNode.Children()) != 1 {
		t.Errorf("expected 1 child for button, got %d", len(btnNode.Children()))
	}
	if btnNode.Children()[0] != childText {
		t.Errorf("unexpected child node in button")
	}

	// Test Box node factory
	boxProps := tui.BoxProps{
		ID: "box1",
	}
	boxNode := tui.Box(boxProps)
	if boxNode.TagName() != "box" {
		t.Errorf("expected tag name box, got %s", boxNode.TagName())
	}

	// Test list node factories
	ulNode := tui.UL(tui.ULProps{ID: "list1"}, tui.LI(tui.LIProps{}, kitex.Text("item")))
	if ulNode.TagName() != "ul" {
		t.Errorf("expected tag name ul, got %s", ulNode.TagName())
	}
	if ulNode.Props().(tui.ULProps).ID != "list1" {
		t.Errorf("expected ID list1, got %s", ulNode.Props().(tui.ULProps).ID)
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
		btnProps := tui.ButtonProps{
			ID:       "btn1",
			Class:    "btn-class",
			Style:    style.S().Bold(true),
			Disabled: true,
			Active:   true,
		}
		btnNode := tui.Button(btnProps)
		realNode := instantiateElement(btnNode, doc)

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
		newBtnProps := tui.ButtonProps{
			ID:       "btn2",
			Class:    "btn-class-new",
			Style:    style.S().Bold(false),
			Disabled: false,
			Active:   false,
		}
		newBtnNode := tui.Button(newBtnProps)
		updateElement(newBtnNode, realNode, btnNode)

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
		cbProps := tui.CheckboxProps{
			ID:             "cb1",
			Checked:        false,
			UncheckedGlyph: "[off]",
			CheckedGlyph:   "[on]",
		}
		cbNode := tui.Checkbox(cbProps)
		realNode := instantiateElement(cbNode, doc)

		cbEl, ok := realNode.(*element.CheckboxElement)
		if !ok {
			t.Fatalf("expected *element.CheckboxElement, got %T", realNode)
		}

		if cbEl.Checked() {
			t.Errorf("expected checkbox to be unchecked")
		}

		// Update checked state and glyphs
		newCbProps := tui.CheckboxProps{
			ID:             "cb1",
			Checked:        true,
			UncheckedGlyph: "[off]",
			CheckedGlyph:   "[on]",
		}
		newCbNode := tui.Checkbox(newCbProps)
		updateElement(newCbNode, realNode, cbNode)

		if !cbEl.Checked() {
			t.Errorf("expected checkbox to be checked after update")
		}
	})

	t.Run("List instantiation and update", func(t *testing.T) {
		ulProps := tui.ULProps{
			ID:    "list1",
			Class: "items",
			Style: style.S().ListStyleType(style.ListStyleSquare),
		}
		ulNode := tui.UL(ulProps, tui.LI(tui.LIProps{}, kitex.Text("one")))
		realNode := instantiateElement(ulNode, doc)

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

		newULProps := tui.ULProps{
			ID:    "list2",
			Class: "items-updated",
			Style: style.S().ListStyleType(style.ListStyleCircle),
		}
		newULNode := tui.UL(newULProps, tui.LI(tui.LIProps{}, kitex.Text("one")))
		updateElement(newULNode, realNode, ulNode)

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
		inpProps := tui.InputProps{
			ID:    "inp1",
			Value: "initial input",
		}
		inpNode := tui.Input(inpProps)
		realInp := instantiateElement(inpNode, doc).(*element.InputElement)

		if realInp.Value() != "initial input" {
			t.Errorf("expected value 'initial input', got %s", realInp.Value())
		}

		newInpProps := tui.InputProps{
			ID:    "inp1",
			Value: "updated input",
		}
		newInpNode := tui.Input(newInpProps)
		updateElement(newInpNode, realInp, inpNode)

		if realInp.Value() != "updated input" {
			t.Errorf("expected updated value 'updated input', got %s", realInp.Value())
		}

		// TextArea
		txaProps := tui.TextAreaProps{
			ID:    "txa1",
			Value: "initial text",
		}
		txaNode := tui.TextArea(txaProps)
		realTxa := instantiateElement(txaNode, doc).(*element.TextAreaElement)

		if realTxa.Value() != "initial text" {
			t.Errorf("expected value 'initial text', got %s", realTxa.Value())
		}

		newTxaProps := tui.TextAreaProps{
			ID:    "txa1",
			Value: "updated text",
		}
		newTxaNode := tui.TextArea(newTxaProps)
		updateElement(newTxaNode, realTxa, txaNode)

		if realTxa.Value() != "updated text" {
			t.Errorf("expected updated value 'updated text', got %s", realTxa.Value())
		}
	})

	t.Run("Radio and RadioGroup instantiation and update", func(t *testing.T) {
		rProps := tui.RadioProps{
			ID:    "r1",
			Value: "val1",
		}
		rNode := tui.Radio(rProps)
		realRadio := instantiateElement(rNode, doc).(*element.RadioElement)

		if realRadio.Value() != "val1" {
			t.Errorf("expected value val1, got %s", realRadio.Value())
		}

		// Update value via reflection
		newRProps := tui.RadioProps{
			ID:    "r1",
			Value: "val2",
		}
		newRNode := tui.Radio(newRProps)
		updateElement(newRNode, realRadio, rNode)

		if realRadio.Value() != "val2" {
			t.Errorf("expected updated value val2, got %s", realRadio.Value())
		}
	})

	t.Run("Select and Option instantiation and update", func(t *testing.T) {
		optProps := tui.OptionProps{
			ID:    "opt1",
			Text:  "Option 1",
			Value: "val1",
		}
		optNode := tui.Option(optProps)
		realOpt := instantiateElement(optNode, doc).(*element.OptionElement)

		// Reflection updates text/value
		newOptProps := tui.OptionProps{
			ID:    "opt1",
			Text:  "Option 1 New",
			Value: "val1_new",
		}
		newOptNode := tui.Option(newOptProps)
		updateElement(newOptNode, realOpt, optNode)

		// Check unexported fields using reflection in test
		optVal := reflect.ValueOf(realOpt).Elem()
		if optVal.FieldByName("text").String() != "Option 1 New" {
			t.Errorf("expected text option field to update")
		}
		if optVal.FieldByName("value").String() != "val1_new" {
			t.Errorf("expected value option field to update")
		}

		// SelectElement
		selProps := tui.SelectProps{
			ID:    "sel1",
			Value: "val1",
		}
		selNode := tui.Select(selProps)
		realSel := instantiateElement(selNode, doc).(*element.SelectElement)

		if realSel.Value() != "val1" {
			t.Errorf("expected select value val1, got %s", realSel.Value())
		}

		// Update select value
		newSelProps := tui.SelectProps{
			ID:    "sel1",
			Value: "val2",
		}
		newSelNode := tui.Select(newSelProps)
		updateElement(newSelNode, realSel, selNode)

		if realSel.Value() != "val2" {
			t.Errorf("expected updated select value val2, got %s", realSel.Value())
		}
	})

	t.Run("Select VDOM children option synchronization", func(t *testing.T) {
		container := instantiateElement(tui.Div(tui.BoxProps{}), doc).(dom.Element)

		selNode := tui.Select(tui.SelectProps{
			Name:  "role",
			Value: "admin",
		},
			tui.Option(tui.OptionProps{Text: "Administrator", Value: "admin"}),
			tui.Option(tui.OptionProps{Text: "User", Value: "user"}),
		)

		tui.Render(selNode, container)

		realSel := container.FirstChild().(*element.SelectElement)

		uaRoot := dom.UARoot(realSel).(dom.Element)
		triggerBtn := uaRoot.FirstChild().(*element.ButtonElement)

		btnText := triggerBtn.TextContent()
		if btnText != "Administrator▼" {
			t.Errorf("expected button text to be 'Administrator▼', got %q (this means select options were not synchronized)", btnText)
		}
	})

	t.Run("Table, TD, TR, THead, TBody, TFoot instantiation and update", func(t *testing.T) {
		tdProps := tui.TDProps{
			ID:      "td1",
			ColSpan: 2,
			RowSpan: 3,
		}
		tdNode := tui.TD(tdProps)
		realTd := instantiateElement(tdNode, doc).(*element.TableCellElement)

		if realTd.ColSpan() != 2 {
			t.Errorf("expected colSpan 2, got %d", realTd.ColSpan())
		}
		if realTd.RowSpan() != 3 {
			t.Errorf("expected rowSpan 3, got %d", realTd.RowSpan())
		}

		newTdProps := tui.TDProps{
			ID:      "td1",
			ColSpan: 1,
			RowSpan: 1,
		}
		newTdNode := tui.TD(newTdProps)
		updateElement(newTdNode, realTd, tdNode)

		if realTd.ColSpan() != 1 {
			t.Errorf("expected updated colSpan 1, got %d", realTd.ColSpan())
		}
		if realTd.RowSpan() != 1 {
			t.Errorf("expected updated rowSpan 1, got %d", realTd.RowSpan())
		}
	})

	t.Run("Overlay and Dialog instantiation and update", func(t *testing.T) {
		overlayProps := tui.OverlayProps{
			ID:        "over1",
			ZIndex:    10,
			Placement: geom.PlacementTop,
			Flip:      true,
		}
		overlayNode := tui.Overlay(overlayProps, nil)
		realOverlay := instantiateElement(overlayNode, doc).(*element.OverlayElement)

		if realOverlay.Placement() != geom.PlacementTop {
			t.Errorf("expected overlay placement top")
		}

		newOverlayProps := tui.OverlayProps{
			ID:        "over1",
			ZIndex:    20,
			Placement: geom.PlacementBottom,
			Flip:      false,
		}
		newOverlayNode := tui.Overlay(newOverlayProps, nil)
		updateElement(newOverlayNode, realOverlay, overlayNode)

		if realOverlay.Placement() != geom.PlacementBottom {
			t.Errorf("expected updated overlay placement bottom")
		}

		// Dialog
		dialogProps := tui.DialogProps{
			ID:     "dial1",
			ZIndex: 50,
		}
		dialogNode := tui.Dialog(dialogProps, nil)
		realDialog := instantiateElement(dialogNode, doc).(*element.DialogElement)

		newDialogProps := tui.DialogProps{
			ID:     "dial1",
			ZIndex: 100,
		}
		newDialogNode := tui.Dialog(newDialogProps, nil)
		updateElement(newDialogNode, realDialog, dialogNode)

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

	btnNode1 := tui.Button(tui.ButtonProps{
		OnClick: fn1,
	})
	realBtn := instantiateElement(btnNode1, doc).(*element.ButtonElement)

	// Trigger click on realBtn
	realBtn.DispatchEvent(event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonLeft, 0))
	if clickCount1 != 1 {
		t.Errorf("expected clickCount1 to be 1, got %d", clickCount1)
	}

	// Update to fn2
	btnNode2 := tui.Button(tui.ButtonProps{
		OnClick: fn2,
	})
	updateElement(btnNode2, realBtn, btnNode1)

	// Trigger click on realBtn again
	realBtn.DispatchEvent(event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonLeft, 0))
	if clickCount1 != 1 {
		t.Errorf("expected clickCount1 to stay 1, got %d", clickCount1)
	}
	if clickCount2 != 1 {
		t.Errorf("expected clickCount2 to be 1, got %d", clickCount2)
	}

	// Update to nil (remove listener)
	btnNode3 := tui.Button(tui.ButtonProps{
		OnClick: nil,
	})
	updateElement(btnNode3, realBtn, btnNode2)

	// Trigger click on realBtn again
	realBtn.DispatchEvent(event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonLeft, 0))
	if clickCount2 != 1 {
		t.Errorf("expected clickCount2 to stay 1, got %d", clickCount2)
	}

	// Clear all subscriptions
	tui.ClearAllSubscriptions(realBtn)
}

func TestEventListenersClosureUpdate(t *testing.T) {
	doc := dom.NewDocument()

	var calledWithVal int
	makeBtn := func(val int) kitex.Node {
		return tui.Button(tui.ButtonProps{
			OnClick: func(e *event.MouseEvent) {
				calledWithVal = val
			},
		})
	}

	btnNode1 := makeBtn(10)
	realBtn := instantiateElement(btnNode1, doc).(*element.ButtonElement)

	// Trigger click on realBtn
	realBtn.DispatchEvent(event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonLeft, 0))
	if calledWithVal != 10 {
		t.Errorf("expected calledWithVal to be 10, got %d", calledWithVal)
	}

	// Update to a new button rendering with a new closure capturing 20
	btnNode2 := makeBtn(20)
	updateElement(btnNode2, realBtn, btnNode1)

	// Trigger click on realBtn again
	realBtn.DispatchEvent(event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonLeft, 0))
	if calledWithVal != 20 {
		t.Errorf("expected calledWithVal to be updated to 20, got %d (closure was not updated)", calledWithVal)
	}

	// Clear all subscriptions
	tui.ClearAllSubscriptions(realBtn)
}

func TestElementRefWiring(t *testing.T) {
	doc := dom.NewDocument()

	// 1. Test Ref with Box (uses BoxProps = ElementProps)
	boxRef := kitex.CreateRef[dom.Element]()
	boxNode := tui.Box(tui.BoxProps{
		Ref: boxRef,
		ID:  "my-box",
	})
	realBox := instantiateElement(boxNode, doc)
	if boxRef.Current == nil {
		t.Fatalf("expected boxRef.Current to be populated")
	}
	if boxRef.Current != realBox {
		t.Errorf("expected boxRef.Current to be realBox, got %v", boxRef.Current)
	}

	// 2. Test Ref with Button (uses custom ButtonProps struct)
	btnRef := kitex.CreateRef[*element.ButtonElement]()
	btnNode := tui.Button(tui.ButtonProps{
		Ref: btnRef,
		ID:  "my-btn",
	})
	realBtn := instantiateElement(btnNode, doc)
	if btnRef.Current == nil {
		t.Fatalf("expected btnRef.Current to be populated")
	}
	if btnRef.Current != realBtn {
		t.Errorf("expected btnRef.Current to be realBtn, got %v", btnRef.Current)
	}

	// 3. Test Ref with reconciler Render()
	container := instantiateElement(tui.Div(tui.BoxProps{}), doc).(dom.Element)
	reconcileRef := kitex.CreateRef[dom.Element]()

	tui.Render(tui.Box(tui.BoxProps{
		Ref: reconcileRef,
		ID:  "reconciled-box",
	}), container)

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
		_ = tui.Box(tui.BoxProps{
			ID:    "container",
			Class: "wrapper",
		},
			tui.Button(tui.ButtonProps{
				ID:       "btn-ok",
				Disabled: true,
			}, kitex.Text("OK")),
			tui.Button(tui.ButtonProps{
				ID: "btn-cancel",
			}, kitex.Text("Cancel")),
		)
	}
}

func TestInput_ProgrammaticClearFocusReconciliation(t *testing.T) {
	scheduler := kitextest.InstallScheduler(t)
	doc := dom.NewDocument()
	fm := focus.NewManager(doc, event.NewDispatcher())
	doc.SetFocusHandle(fm)

	type State struct {
		value string
	}
	state := &State{value: "hello"}

	App := kitex.FC("App", func(_ kitex.NoProps) kitex.Node {
		return tui.Input(tui.InputProps{
			ID:    "inp1",
			Value: state.value,
		})
	})

	container := doc.CreateElement("container", nil)
	doc.AppendChild(container)
	tui.Render(App(), container)
	scheduler.Flush()

	realInp := container.FirstChild().(*element.InputElement)

	// Focus the input
	fm.Focus(realInp)
	if fm.Current() != realInp {
		t.Fatalf("expected input to be focused, got %v", fm.Current())
	}

	// Change state value to empty (clear programmatically) and re-render
	state.value = ""
	tui.Render(App(), container)
	scheduler.Flush()

	// Verify it remains focused
	if fm.Current() != realInp {
		t.Errorf("after programmatic VDOM clear: focused element = %v, want input", fm.Current())
	}
}

func TestVDOMAttributes(t *testing.T) {
	doc := dom.NewDocument()

	// Initial render with attributes
	boxNode := tui.Box(tui.BoxProps{
		Attributes: map[string]string{
			"type": "button",
			"name": "submit-btn",
		},
	})
	realNode := instantiateElement(boxNode, doc)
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
	newBoxNode := tui.Box(tui.BoxProps{
		Attributes: map[string]string{
			"type":  "submit",
			"value": "go",
		},
	})
	updateElement(newBoxNode, realNode, boxNode)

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
	inpProps := tui.InputProps{
		ID:    "inp1",
		Value: "hello",
	}
	inpNode := tui.Input(inpProps)
	realInp := instantiateElement(inpNode, doc).(*element.InputElement)

	// Set selection/cursor position in the middle
	realInp.SetSelectionRange(2, 2)
	start, end := realInp.SelectionRange()
	if start != 2 || end != 2 {
		t.Fatalf("expected selection range (2, 2), got (%d, %d)", start, end)
	}

	// Update with the same value
	newInpProps := tui.InputProps{
		ID:    "inp1",
		Value: "hello",
	}
	newInpNode := tui.Input(newInpProps)
	updateElement(newInpNode, realInp, inpNode)

	// Cursor position should be preserved (not reset to 5)
	start, end = realInp.SelectionRange()
	if start != 2 || end != 2 {
		t.Errorf("expected input selection range (2, 2) to be preserved, but got (%d, %d)", start, end)
	}

	// 2. TextArea Cursor Preservation Test
	txaProps := tui.TextAreaProps{
		ID:    "txa1",
		Value: "hello",
	}
	txaNode := tui.TextArea(txaProps)
	realTxa := instantiateElement(txaNode, doc).(*element.TextAreaElement)

	// Set selection/cursor position in the middle
	realTxa.SetSelectionRange(2, 2)
	start, end = realTxa.SelectionRange()
	if start != 2 || end != 2 {
		t.Fatalf("expected selection range (2, 2), got (%d, %d)", start, end)
	}

	// Update with the same value
	newTxaProps := tui.TextAreaProps{
		ID:    "txa1",
		Value: "hello",
	}
	newTxaNode := tui.TextArea(newTxaProps)
	updateElement(newTxaNode, realTxa, txaNode)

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
		tui.Button(tui.ButtonProps{Attributes: attrs}),
		tui.Checkbox(tui.CheckboxProps{Attributes: attrs}),
		tui.RadioGroup(tui.RadioGroupProps{Attributes: attrs}),
		tui.Radio(tui.RadioProps{Attributes: attrs}),
		tui.Select(tui.SelectProps{Attributes: attrs}),
		tui.Option(tui.OptionProps{Attributes: attrs}),
		tui.Input(tui.InputProps{Attributes: attrs}),
		tui.TextArea(tui.TextAreaProps{Attributes: attrs}),
		tui.TD(tui.TDProps{Attributes: attrs}),
		tui.Overlay(tui.OverlayProps{Attributes: attrs}, nil),
		tui.Dialog(tui.DialogProps{Attributes: attrs}, nil),
		tui.Form(tui.FormProps{Attributes: attrs}),
	}

	for _, n := range nodes {
		el := instantiateElement(n, doc).(dom.Element)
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
		btnNode := tui.Button(tui.ButtonProps{
			OnClick: func(e *event.MouseEvent) { clicks++ },
			OnPress: func() { presses++ },
		})
		btn := instantiateElement(btnNode, doc).(*element.ButtonElement)
		btn.DispatchEvent(event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonLeft, 0))
		btn.DispatchEvent(event.NewKeyEvent(event.EventKeyDown, key.Key{Code: key.KeyEnter}))
		if clicks != 2 || presses != 2 {
			t.Fatalf("expected clicks=2 presses=2, got clicks=%d presses=%d", clicks, presses)
		}

		// Updating OnClick must not drop OnPress.
		btnNode2 := tui.Button(tui.ButtonProps{
			OnClick: nil,
			OnPress: btnNode.Props().(tui.ButtonProps).OnPress,
		})
		updateElement(btnNode2, btn, btnNode)
		btn.DispatchEvent(event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonLeft, 0))
		if clicks != 2 || presses != 3 {
			t.Fatalf("expected clicks=2 presses=3 after removing OnClick, got clicks=%d presses=%d", clicks, presses)
		}
	})

	t.Run("Input OnValueChange and OnInput", func(t *testing.T) {
		var vals []string
		var inputs []string
		inpNode := tui.Input(tui.InputProps{
			Value:         "a",
			OnValueChange: func(v string) { vals = append(vals, v) },
			OnInput:       func(e *event.InputEvent) { inputs = append(inputs, e.Value) },
		})
		inp := instantiateElement(inpNode, doc).(*element.InputElement)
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
		txaNode := tui.TextArea(tui.TextAreaProps{
			Value:         "x",
			OnValueChange: func(v string) { vals = append(vals, v) },
			OnInput:       func(e *event.InputEvent) { inputs = append(inputs, e.Value) },
		})
		txa := instantiateElement(txaNode, doc).(*element.TextAreaElement)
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
		cbNode := tui.Checkbox(tui.CheckboxProps{
			Checked:         false,
			OnCheckedChange: func(checked bool) { states = append(states, checked) },
		})
		cb := instantiateElement(cbNode, doc).(*element.CheckboxElement)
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
		_ = tui.Box(tui.BoxProps{Style: s}, c1, c2)
	}
}

func BenchmarkBox_Style(b *testing.B) {
	kitex.EnableDevMode = false
	s := style.S().Padding(1, 2).Bold(true)
	c1 := kitex.Text("one")
	c2 := kitex.Text("two")
	b.ReportAllocs()
	for b.Loop() {
		_ = tui.Box.Style(s, c1, c2)
	}
}

func TestInputProps_MaskAndPassword(t *testing.T) {
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)

	getUAText := func(inp *element.InputElement) string {
		uaRoot := dom.UARoot(inp)
		uaDiv := uaRoot.FirstChild()
		for c := uaDiv.FirstChild(); c != nil; c = c.NextSibling() {
			if tn, ok := c.(dom.TextNode); ok {
				return tn.Data()
			}
		}
		return ""
	}

	// 1. Mount with Password: true
	tui.Render(tui.Input(tui.InputProps{
		ID:       "pwd",
		Name:     "password",
		Value:    "secret",
		Password: true,
	}), container)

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
	tui.Render(tui.Input(tui.InputProps{
		ID:       "pwd",
		Name:     "password",
		Value:    "secret",
		Password: true,
		Mask:     '*',
	}), container)

	if realInp.Mask() != '*' {
		t.Errorf("expected Mask() == '*', got %q", realInp.Mask())
	}
	if got := getUAText(realInp); got != "******" {
		t.Errorf("expected UA text %q, got %q", "******", got)
	}

	// 3. Clear custom Mask back to 0 while keeping Password: true -> reverts to '•'
	tui.Render(tui.Input(tui.InputProps{
		ID:       "pwd",
		Name:     "password",
		Value:    "secret",
		Password: true,
		Mask:     0,
	}), container)

	if realInp.Mask() != element.DefaultPasswordMask {
		t.Errorf("expected Mask() == %q, got %q", element.DefaultPasswordMask, realInp.Mask())
	}
	if got := getUAText(realInp); got != "••••••" {
		t.Errorf("expected UA text %q, got %q", "••••••", got)
	}

	// 4. Toggle Password off -> unmasked
	tui.Render(tui.Input(tui.InputProps{
		ID:       "pwd",
		Name:     "password",
		Value:    "secret",
		Password: false,
	}), container)

	if realInp.Password() || realInp.Mask() != 0 {
		t.Errorf("expected unmasked state, got Password=%v Mask=%q", realInp.Password(), realInp.Mask())
	}
	if got := getUAText(realInp); got != "secret" {
		t.Errorf("expected UA text %q, got %q", "secret", got)
	}
}

func matchingComponents(name string) []*kitex.VDOMSnapshot {
	var out []*kitex.VDOMSnapshot
	for _, root := range kitex.BuildDevToolsSnapshot(nil) {
		if root.Name == name {
			out = append(out, root)
		}
	}
	return out
}

func hasComponent(name string) bool { return len(matchingComponents(name)) > 0 }

func TestStyleSourceLines(t *testing.T) {
	kitex.EnableDevMode = true
	defer func() { kitex.EnableDevMode = false }()
	_, _, expectedBoxStyleLine, _ := runtime.Caller(0)
	n5 := tui.Box.Style(style.S().Bold(true), kitex.Text("styled"))
	_, _, expectedInputStyleLine, _ := runtime.Caller(0)
	n6 := tui.Input.Style(style.S().Padding(0, 1))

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
