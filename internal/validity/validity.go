// Package validity evaluates HTML constraint validation for form controls.
//
// It is shared by every port: the built-in controls embed [State], describe
// their current value with a [Control] snapshot, and the package derives the
// [dom.ValidityState], the validation message, "invalid" events and the
// interaction flag behind :user-invalid. It imports no port.
package validity

import (
	"fmt"
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
)

// Kind selects which constraints apply to a control.
type Kind uint8

const (
	// KindText covers text-like controls: input and textarea.
	KindText Kind = iota
	// KindSelect covers single-choice drop-downs.
	KindSelect
	// KindCheckbox covers a standalone checkbox.
	KindCheckbox
	// KindRadio covers a radio button and its group.
	KindRadio
)

// Control is a snapshot of the control state that constraints are checked
// against.
type Control struct {
	// Kind selects the applicable constraints.
	Kind Kind
	// Value is the text value of a text control or the selected option value.
	Value string
	// Checked is the checkbox state, or whether any radio of the group is
	// checked.
	Checked bool
}

// Attribute names that constrain a control.
const (
	attrRequired  = "required"
	attrReadOnly  = "readonly"
	attrMinLength = "minlength"
	attrMaxLength = "maxlength"
	attrPattern   = "pattern"
	attrType      = "type"
	attrMin       = "min"
	attrMax       = "max"
	attrStep      = "step"
)

// Input types that carry extra constraints.
const (
	typeEmail  = "email"
	typeURL    = "url"
	typeNumber = "number"
)

// stepAny disables step checking.
const stepAny = "any"

// stepTolerance absorbs binary floating point error when testing whether a
// value sits on a step increment.
const stepTolerance = 1e-9

// emailPattern is the "valid e-mail address" grammar of the HTML standard.
var emailPattern = regexp.MustCompile(
	"^[a-zA-Z0-9.!#$%&'*+/=?^_`{|}~-]+@" +
		"[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?" +
		"(?:\\.[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?)*$",
)

// State is the validation bookkeeping embedded in a control. Create it with
// [Bind]; the zero value is not usable. Its exported methods are promoted onto
// the embedding control and implement [dom.Validatable] and
// [dom.UserInteracted] together with the control's own FormControl methods.
type State struct {
	self       dom.Element
	probe      func() Control
	custom     string
	interacted bool
}

var _ dom.UserInteracted = (*State)(nil)

// Bind connects s to the control it belongs to. probe reports the control's
// current value on demand. Call it once from the constructor.
func Bind(s *State, self dom.Element, probe func() Control) {
	s.self = self
	s.probe = probe
}

// Watch marks the control as user-interacted when it receives input or blur,
// or any event in extra. It ignores change: controls also fire it for
// programmatic updates.
func Watch(s *State, extra ...dom.EventType) {
	mark := func(dom.Event) { s.SetUserInteracted(true) }
	types := append([]dom.EventType{
		event.EventInput,
		event.EventBlur,
	}, extra...)
	for _, typ := range types {
		s.self.AddEventListener(typ, mark)
	}
}

// Validity reports the violated constraints, ignoring WillValidate.
func (s *State) Validity() dom.ValidityState {
	return Evaluate(s.self, s.probe(), s.custom)
}

// ValidationMessage describes the first violated constraint. It is empty when
// the control is valid or does not validate.
func (s *State) ValidationMessage() string {
	if !s.WillValidate() {
		return ""
	}

	return Message(s.self, s.probe(), s.custom)
}

// WillValidate reports whether the control is a candidate for validation.
func (s *State) WillValidate() bool {
	return WillValidate(s.self)
}

// CheckValidity reports validity and fires "invalid" on a failing control.
func (s *State) CheckValidity() bool {
	valid, _ := s.check()

	return valid
}

// ReportValidity checks validity, marks the control as user-interacted and
// focuses it unless the "invalid" event was prevented.
func (s *State) ReportValidity() bool {
	s.SetUserInteracted(true)
	valid, prevented := s.check()
	if !valid && !prevented && s.self.IsFocusable() {
		s.self.Focus()
	}

	return valid
}

// SetCustomValidity sets the custom error message, or clears it when empty.
func (s *State) SetCustomValidity(message string) {
	if s.custom == message {
		return
	}
	s.custom = message
	s.touch()
}

// UserInteracted reports whether the control counts as user-interacted.
func (s *State) UserInteracted() bool {
	return s.interacted
}

// SetUserInteracted records or clears the interaction and restyles the
// control when the flag changes.
func (s *State) SetUserInteracted(interacted bool) {
	if s.interacted == interacted {
		return
	}
	s.interacted = interacted
	s.touch()
}

// checker is implemented by every [State], including through embedding, but
// only code in this package can call it.
type checker interface {
	check() (valid, prevented bool)
}

// CheckAll validates controls in order and fires "invalid" on each failing
// one. When report is set it also marks every control as user-interacted and
// focuses the first failing control whose event was not prevented. It reports
// whether every control is valid.
func CheckAll(controls []dom.Validatable, report bool) bool {
	var focus dom.Element
	allValid := true

	for _, control := range controls {
		if report {
			markInteracted(control)
		}

		valid, prevented := checkOne(control)
		if valid {
			continue
		}
		allValid = false

		el, isElement := control.(dom.Element)
		if report && focus == nil && isElement && !prevented {
			focus = el
		}
	}

	if focus != nil && focus.IsFocusable() {
		focus.Focus()
	}

	return allValid
}

// ClearInteraction clears the user-interacted flag of every control.
func ClearInteraction(controls []dom.Validatable) {
	for _, control := range controls {
		if u, ok := control.(dom.UserInteracted); ok {
			u.SetUserInteracted(false)
		}
	}
}

func markInteracted(control dom.Validatable) {
	if u, ok := control.(dom.UserInteracted); ok {
		u.SetUserInteracted(true)
	}
}

func checkOne(control dom.Validatable) (valid, prevented bool) {
	if c, ok := control.(checker); ok {
		return c.check()
	}

	return control.CheckValidity(), false
}

// check fires "invalid" on a failing control and reports whether the event
// was prevented.
func (s *State) check() (valid, prevented bool) {
	if !s.WillValidate() || s.Validity().Valid() {
		return true, false
	}
	init := event.Init{Cancelable: true}
	notPrevented := internaldom.Fire(s.self, event.New(event.EventInvalid, init))

	return false, !notPrevented
}

// touch restyles the control so :valid, :invalid and :user-invalid refresh.
func (s *State) touch() {
	if d := internaldom.AsDirtyElement(s.self); d != nil {
		d.MarkStyleDirty()
	}
}

// WillValidate reports whether el is a candidate for constraint validation:
// not disabled, read-only or inert, and not inside a disabled or inert
// ancestor.
func WillValidate(el dom.Element) bool {
	if d, ok := el.(dom.DisabledState); ok && d.IsDisabled() {
		return false
	}
	if el.HasAttribute(attrReadOnly) {
		return false
	}

	for cur := dom.Element(el); cur != nil; cur = cur.ParentElement() {
		if cur.Inert() {
			return false
		}
		if d, ok := cur.(dom.DisabledState); ok && d.IsDisabled() {
			return false
		}
	}

	return true
}

// Evaluate computes the violated constraints of el for the given value. The
// custom message sets CustomError when non-empty.
func Evaluate(el dom.Element, c Control, custom string) dom.ValidityState {
	var v dom.ValidityState

	v.CustomError = custom != ""
	v.ValueMissing = valueMissing(el, c)
	if c.Kind == KindText && c.Value != "" {
		evaluateText(el, c.Value, &v)
	}

	return v
}

func valueMissing(el dom.Element, c Control) bool {
	if !el.HasAttribute(attrRequired) {
		return false
	}
	switch c.Kind {
	case KindCheckbox, KindRadio:
		return !c.Checked
	default:
		return c.Value == ""
	}
}

func evaluateText(el dom.Element, value string, v *dom.ValidityState) {
	length := utf8.RuneCountInString(value)
	if limit, ok := intAttr(el, attrMinLength); ok && length < limit {
		v.TooShort = true
	}
	if limit, ok := intAttr(el, attrMaxLength); ok && length > limit {
		v.TooLong = true
	}
	if pattern, _ := el.Attribute(attrPattern); pattern != "" {
		v.PatternMismatch = !matchesPattern(pattern, value)
	}

	kind, _ := el.Attribute(attrType)
	switch strings.ToLower(kind) {
	case typeEmail:
		v.TypeMismatch = !emailPattern.MatchString(strings.TrimSpace(value))
	case typeURL:
		v.TypeMismatch = !isAbsoluteURL(strings.TrimSpace(value))
	case typeNumber:
		evaluateNumber(el, value, v)
	}
}

// matchesPattern anchors pattern to the whole value. An invalid pattern is
// ignored, as in HTML.
func matchesPattern(pattern, value string) bool {
	re, err := regexp.Compile("^(?:" + pattern + ")$")
	if err != nil {
		return true
	}

	return re.MatchString(value)
}

func isAbsoluteURL(value string) bool {
	u, err := url.Parse(value)

	return err == nil && u.Scheme != ""
}

func evaluateNumber(el dom.Element, value string, v *dom.ValidityState) {
	number, ok := parseNumber(strings.TrimSpace(value))
	if !ok {
		v.BadInput = true

		return
	}

	lower, hasMin := floatAttr(el, attrMin)
	upper, hasMax := floatAttr(el, attrMax)
	v.RangeUnderflow = hasMin && number < lower
	v.RangeOverflow = hasMax && number > upper

	step, hasStep := stepAttr(el)
	if hasStep {
		base := 0.0
		if hasMin {
			base = lower
		}
		v.StepMismatch = !onStep(number-base, step)
	}
}

// onStep reports whether offset, measured from the step base, is a whole
// number of steps.
func onStep(offset, step float64) bool {
	quotient := offset / step
	scale := math.Max(1, math.Abs(quotient))

	return math.Abs(quotient-math.Round(quotient)) <= stepTolerance*scale
}

// stepAttr returns the positive step, or false when step is absent, "any" or
// not a positive number. Unlike HTML, an absent step does not default to 1.
func stepAttr(el dom.Element) (float64, bool) {
	raw, present := el.Attribute(attrStep)
	if !present || strings.EqualFold(strings.TrimSpace(raw), stepAny) {
		return 0, false
	}

	step, ok := parseNumber(strings.TrimSpace(raw))

	return step, ok && step > 0
}

func parseNumber(raw string) (float64, bool) {
	number, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(number) || math.IsInf(number, 0) {
		return 0, false
	}

	return number, true
}

func floatAttr(el dom.Element, name string) (float64, bool) {
	raw, present := el.Attribute(name)
	if !present {
		return 0, false
	}

	return parseNumber(strings.TrimSpace(raw))
}

func intAttr(el dom.Element, name string) (int, bool) {
	raw, present := el.Attribute(name)
	if !present {
		return 0, false
	}
	limit, err := strconv.Atoi(strings.TrimSpace(raw))

	return limit, err == nil && limit >= 0
}

// Message describes the first violated constraint, preferring the custom
// message. It is empty for a valid control.
func Message(el dom.Element, c Control, custom string) string {
	v := Evaluate(el, c, custom)
	length := utf8.RuneCountInString(c.Value)

	switch {
	case v.CustomError:
		return custom
	case v.ValueMissing:
		return missingMessage(c.Kind)
	case v.TypeMismatch:
		return typeMessage(el)
	case v.BadInput:
		return "Please enter a number."
	case v.PatternMismatch:
		return "Please match the requested format."
	case v.TooShort:
		limit, _ := intAttr(el, attrMinLength)

		return fmt.Sprintf(
			"Please lengthen this text to %d characters or more "+
				"(you are currently using %d characters).",
			limit,
			length,
		)
	case v.TooLong:
		limit, _ := intAttr(el, attrMaxLength)

		return fmt.Sprintf(
			"Please shorten this text to %d characters or fewer "+
				"(you are currently using %d characters).",
			limit,
			length,
		)
	case v.RangeUnderflow:
		raw, _ := el.Attribute(attrMin)

		return "Value must be greater than or equal to " + raw + "."
	case v.RangeOverflow:
		raw, _ := el.Attribute(attrMax)

		return "Value must be less than or equal to " + raw + "."
	case v.StepMismatch:
		return "Please enter a valid value."
	}

	return ""
}

func missingMessage(kind Kind) string {
	switch kind {
	case KindCheckbox:
		return "Please check this box if you want to proceed."
	case KindRadio:
		return "Please select one of these options."
	case KindSelect:
		return "Please select an item in the list."
	default:
		return "Please fill out this field."
	}
}

func typeMessage(el dom.Element) string {
	kind, _ := el.Attribute(attrType)
	if strings.EqualFold(kind, typeURL) {
		return "Please enter a URL."
	}

	return "Please enter an email address."
}

// Flags derives the :valid, :invalid and :user-invalid states of n. A node
// that is not validatable, or is barred from validation, matches none.
func Flags(n dom.Node) (valid, invalid, userInvalid bool) {
	control, ok := n.(dom.Validatable)
	if !ok || !control.WillValidate() {
		return false, false, false
	}
	if control.Validity().Valid() {
		return true, false, false
	}

	tracker, tracked := control.(dom.UserInteracted)

	return false, true, tracked && tracker.UserInteracted()
}
