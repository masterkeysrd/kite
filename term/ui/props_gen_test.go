package ui

import (
	"reflect"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term/style"
)

func TestGeneratedProps_ForwardAllElementProps(t *testing.T) {
	ref := kitex.CreateRef[dom.Node]()
	expected := ElementProps{
		Key:                         "key-1",
		ID:                          "id-1",
		Class:                       "cls-1",
		Style:                       style.S().Bold(true),
		Hidden:                      true,
		Disabled:                    true,
		CursorNavigable:             true,
		Attributes:                  map[string]string{"data-test": "ok"},
		OnKeyDown:                   func(*event.KeyEvent) {},
		OnKeyDownCapture:            func(*event.KeyEvent) {},
		OnKeyUp:                     func(*event.KeyEvent) {},
		OnKeyUpCapture:              func(*event.KeyEvent) {},
		OnMouseDown:                 func(*event.MouseEvent) {},
		OnMouseDownCapture:          func(*event.MouseEvent) {},
		OnMouseUp:                   func(*event.MouseEvent) {},
		OnMouseUpCapture:            func(*event.MouseEvent) {},
		OnMouseMove:                 func(*event.MouseEvent) {},
		OnMouseMoveCapture:          func(*event.MouseEvent) {},
		OnClick:                     func(*event.MouseEvent) {},
		OnClickCapture:              func(*event.MouseEvent) {},
		OnDrag:                      func(*event.DragEvent) {},
		OnDragCapture:               func(*event.DragEvent) {},
		OnWheel:                     func(*event.WheelEvent) {},
		OnWheelCapture:              func(*event.WheelEvent) {},
		OnFocus:                     func(*event.FocusEvent) {},
		OnFocusCapture:              func(*event.FocusEvent) {},
		OnBlur:                      func(*event.FocusEvent) {},
		OnBlurCapture:               func(*event.FocusEvent) {},
		OnFocusIn:                   func(*event.FocusEvent) {},
		OnFocusInCapture:            func(*event.FocusEvent) {},
		OnFocusOut:                  func(*event.FocusEvent) {},
		OnFocusOutCapture:           func(*event.FocusEvent) {},
		OnChange:                    func(*event.ChangeEvent) {},
		OnChangeCapture:             func(*event.ChangeEvent) {},
		OnBeforeInput:               func(*event.InputEvent) {},
		OnBeforeInputCapture:        func(*event.InputEvent) {},
		OnInput:                     func(*event.InputEvent) {},
		OnInputCapture:              func(*event.InputEvent) {},
		OnScroll:                    func(*event.ScrollEvent) {},
		OnBeforeToggle:              func(*event.ToggleEvent) {},
		OnToggle:                    func(*event.ToggleEvent) {},
		OnInvalid:                   func(event.Event) {},
		Popover:                     dom.PopoverAuto,
		OnScrollCapture:             func(*event.ScrollEvent) {},
		OnSelectionChange:           func(*event.SelectionChangeEvent) {},
		OnSelectionChangeCapture:    func(*event.SelectionChangeEvent) {},
		OnPaste:                     func(*event.ClipboardEvent) {},
		OnPasteCapture:              func(*event.ClipboardEvent) {},
		OnCopy:                      func(*event.ClipboardEvent) {},
		OnCopyCapture:               func(*event.ClipboardEvent) {},
		OnCut:                       func(*event.ClipboardEvent) {},
		OnCutCapture:                func(*event.ClipboardEvent) {},
		OnMouseEnter:                func(*event.MouseEvent) {},
		OnMouseLeave:                func(*event.MouseEvent) {},
		OnMouseOver:                 func(*event.MouseEvent) {},
		OnMouseOverCapture:          func(*event.MouseEvent) {},
		OnMouseOut:                  func(*event.MouseEvent) {},
		OnMouseOutCapture:           func(*event.MouseEvent) {},
		Draggable:                   true,
		OnPointerDown:               func(*event.PointerEvent) {},
		OnPointerDownCapture:        func(*event.PointerEvent) {},
		OnPointerMove:               func(*event.PointerEvent) {},
		OnPointerMoveCapture:        func(*event.PointerEvent) {},
		OnPointerUp:                 func(*event.PointerEvent) {},
		OnPointerUpCapture:          func(*event.PointerEvent) {},
		OnPointerCancel:             func(*event.PointerEvent) {},
		OnPointerCancelCapture:      func(*event.PointerEvent) {},
		OnPointerOver:               func(*event.PointerEvent) {},
		OnPointerOverCapture:        func(*event.PointerEvent) {},
		OnPointerOut:                func(*event.PointerEvent) {},
		OnPointerOutCapture:         func(*event.PointerEvent) {},
		OnPointerEnter:              func(*event.PointerEvent) {},
		OnPointerLeave:              func(*event.PointerEvent) {},
		OnGotPointerCapture:         func(*event.PointerEvent) {},
		OnGotPointerCaptureCapture:  func(*event.PointerEvent) {},
		OnLostPointerCapture:        func(*event.PointerEvent) {},
		OnLostPointerCaptureCapture: func(*event.PointerEvent) {},
		OnDragStart:                 func(*event.DragEvent) {},
		OnDragStartCapture:          func(*event.DragEvent) {},
		OnDragEnter:                 func(*event.DragEvent) {},
		OnDragEnterCapture:          func(*event.DragEvent) {},
		OnDragOver:                  func(*event.DragEvent) {},
		OnDragOverCapture:           func(*event.DragEvent) {},
		OnDragLeave:                 func(*event.DragEvent) {},
		OnDragLeaveCapture:          func(*event.DragEvent) {},
		OnDragEnd:                   func(*event.DragEvent) {},
		OnDragEndCapture:            func(*event.DragEvent) {},
		OnDrop:                      func(*event.DragEvent) {},
		OnDropCapture:               func(*event.DragEvent) {},
		Ref:                         ref,
	}

	type converter interface {
		elementProps() ElementProps
	}

	propTypes := []reflect.Type{
		reflect.TypeFor[ButtonProps](),
		reflect.TypeFor[CheckboxProps](),
		reflect.TypeFor[RadioGroupProps](),
		reflect.TypeFor[RadioProps](),
		reflect.TypeFor[SelectProps](),
		reflect.TypeFor[OptionProps](),
		reflect.TypeFor[InputProps](),
		reflect.TypeFor[TextAreaProps](),
		reflect.TypeFor[TDProps](),
		reflect.TypeFor[DialogProps](),
		reflect.TypeFor[FormProps](),
	}

	srcVal := reflect.ValueOf(expected)
	srcType := srcVal.Type()

	for _, pt := range propTypes {
		t.Run(pt.Name(), func(t *testing.T) {
			dst := reflect.New(pt).Elem()
			for i := range srcType.NumField() {
				sf := srcType.Field(i)
				df := dst.FieldByName(sf.Name)
				if !df.IsValid() {
					t.Fatalf("%s missing ElementProps field %q", pt.Name(), sf.Name)
				}
				if df.Type() != sf.Type {
					t.Fatalf("%s.%s has type %v, want %v", pt.Name(), sf.Name, df.Type(), sf.Type)
				}
				df.Set(srcVal.Field(i))
			}

			got := dst.Interface().(converter).elementProps()
			gotVal := reflect.ValueOf(got)
			for i := range srcType.NumField() {
				sf := srcType.Field(i)
				gf := gotVal.Field(i)
				ef := srcVal.Field(i)

				switch sf.Type.Kind() {
				case reflect.Func:
					if gf.IsNil() {
						t.Errorf("%s.elementProps().%s is nil", pt.Name(), sf.Name)
					} else if gf.Pointer() != ef.Pointer() {
						t.Errorf("%s.elementProps().%s pointer mismatch", pt.Name(), sf.Name)
					}
				case reflect.Interface:
					if gf.IsNil() || gf.Interface() != ef.Interface() {
						t.Errorf("%s.elementProps().%s interface mismatch", pt.Name(), sf.Name)
					}
				default:
					if !reflect.DeepEqual(gf.Interface(), ef.Interface()) {
						t.Errorf("%s.elementProps().%s = %v, want %v", pt.Name(), sf.Name, gf.Interface(), ef.Interface())
					}
				}
			}
		})
	}
}
