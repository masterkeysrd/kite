package form

import (
	"context"
	"fmt"
	"maps"
	"reflect"
	"strconv"
	"strings"
	"sync"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/scheduler"
	"github.com/masterkeysrd/kite/kitex"
)

// ValidationMode controls when Options.Validate runs for a form.
type ValidationMode uint8

const (
	// ValidateOnSubmit validates only when the form is submitted (default).
	ValidateOnSubmit ValidationMode = iota
	// ValidateOnBlur validates touched fields whenever a control loses focus.
	ValidateOnBlur
	// ValidateOnChange validates whenever a control value changes.
	ValidateOnChange
)

// State stores form values, field errors, and submission/interaction metadata.
type State[T any] struct {
	Values       T
	Errors       map[string]string
	IsSubmitting bool
	IsValid      bool
	IsDirty      bool
	Touched      map[string]bool
	SubmitCount  int
}

// Options configures the form hook.
type Options[T any] struct {
	InitialValues T
	Validate      func(T) map[string]string
	Mode          ValidationMode
}

// API provides refs, state access, submission handlers, and error/reset helpers.
type API[T any] struct {
	SetValue          func(T)
	SetField          func(string, any) error
	Touch             func(string)
	Submit            func()
	SubmitValues      func(T)
	SubmitAsync       func(func(context.Context, T) error)
	Ref               kitex.Ref[dom.FormElement]
	State             func() State[T]
	HandleSubmit      func(func(T) error) func(map[string]any)
	HandleSubmitAsync func(func(context.Context, T) error) func(map[string]any)
	SetError          func(string, string)
	ClearErrors       func(...string)
	Reset             func(...T)
}

func (opts Options[T]) validate(v T) map[string]string {
	errs := make(map[string]string)
	if opts.Validate != nil {
		maps.Copy(errs, opts.Validate(v))
	}
	return errs
}

func (opts Options[T]) validatesInteraction(blur bool) bool {
	return (blur && opts.Mode == ValidateOnBlur) || (!blur && opts.Mode == ValidateOnChange)
}

func (s State[T]) interact(v T, field string, blur bool, errs map[string]string) State[T] {
	s.Values = v
	if blur {
		s.Touched = maps.Clone(s.Touched)
		s.Touched[field] = true
	} else {
		s.IsDirty = true
	}
	if errs != nil {
		s.Errors = errs
		if blur {
			maps.DeleteFunc(s.Errors, func(k, _ string) bool { return k != "root" && !s.Touched[k] })
		}
		s.IsValid = len(s.Errors) == 0
	}
	return s
}

func initialState[T any](v T) State[T] {
	return State[T]{Values: v, Errors: map[string]string{}, Touched: map[string]bool{}, IsValid: true}
}

type submission[T any] struct {
	mu            sync.Mutex
	opts          Options[T]
	cancel        context.CancelFunc
	closed        bool
	pendingGen    uint64
	appliedGen    uint64
	pendingTarget T
}

func (g *submission[T]) stop() {
	if g.cancel != nil {
		g.cancel()
		g.cancel = nil
	}
}

func (opts Options[T]) read(raw map[string]any, validate bool) (T, map[string]string) {
	var v T
	errs := make(map[string]string)
	if err := decodeFormData(raw, &v); err != nil {
		errs["root"] = "Form data mapping failed: " + err.Error()
	} else if validate && opts.Validate != nil {
		maps.Copy(errs, opts.Validate(v))
	}
	return v, errs
}

// Use initializes and returns a typed form API for struct T.
func Use[T any](opts Options[T]) API[T] {
	get, set := kitex.UseState(initialState(opts.InitialValues))
	resetSeq, setResetSeq := kitex.UseState(uint64(0))
	ref := kitex.UseRef[dom.FormElement](nil)
	host := kitex.UseHost()
	guard := kitex.UseMemo(func() *submission[T] { return new(submission[T]) })
	guard.mu.Lock()
	guard.opts = opts
	guard.mu.Unlock()

	type listenerBinding struct {
		form dom.FormElement
		subs []event.Subscription
	}
	bindingRef := kitex.UseRef[*listenerBinding](nil)

	cancelListeners := func() {
		if b := bindingRef.Current; b != nil {
			for _, sub := range b.subs {
				sub.Cancel()
			}
			bindingRef.Current = nil
		}
	}

	kitex.UseLayoutEffectCleanup(func() func() {
		return func() {
			cancelListeners()
			guard.mu.Lock()
			defer guard.mu.Unlock()
			guard.closed = true
			guard.stop()
		}
	})

	kitex.UseLayoutEffect(func() {
		guard.mu.Lock()
		if guard.appliedGen == guard.pendingGen {
			guard.mu.Unlock()
			return
		}
		target := guard.pendingTarget
		guard.appliedGen = guard.pendingGen
		guard.mu.Unlock()

		if f := ref.Current; f != nil {
			f.SetValues(encodeValues(target, f.Values()))
		}
	}, resetSeq())

	api := API[T]{Ref: ref, State: get}
	api.SetError = func(field, msg string) {
		set.Update(func(s State[T]) State[T] {
			s.Errors = maps.Clone(s.Errors)
			if msg == "" {
				delete(s.Errors, field)
			} else {
				s.Errors[field] = msg
			}
			s.IsValid = len(s.Errors) == 0
			return s
		})
	}
	api.ClearErrors = func(fields ...string) {
		set.Update(func(s State[T]) State[T] {
			if len(fields) == 0 {
				s.Errors = map[string]string{}
			} else {
				s.Errors = maps.Clone(s.Errors)
				for _, k := range fields {
					delete(s.Errors, k)
				}
			}
			s.IsValid = len(s.Errors) == 0
			return s
		})
	}
	resetState := func(target T, syncDOM bool) {
		guard.mu.Lock()
		guard.stop()
		var gen uint64
		if syncDOM {
			guard.pendingGen++
			guard.pendingTarget = target
			gen = guard.pendingGen
		}
		guard.mu.Unlock()

		set(initialState(target))
		if syncDOM {
			setResetSeq(gen)
		}
	}
	api.Reset = func(values ...T) {
		guard.mu.Lock()
		target := guard.opts.InitialValues
		if len(values) > 0 {
			target = values[0]
		}
		guard.stop()
		guard.pendingGen++
		guard.pendingTarget = target
		gen := guard.pendingGen
		guard.mu.Unlock()

		set(initialState(target))
		setResetSeq(gen)
	}
	submit := func(fn func(context.Context, T) error, async bool, raw map[string]any, values *T) {
		guard.mu.Lock()
		if guard.closed || guard.cancel != nil {
			guard.mu.Unlock()
			return
		}
		curOpts := guard.opts
		ctx, cancel := context.WithCancel(context.Background())
		guard.cancel = cancel
		guard.mu.Unlock()
		var v T
		var errs map[string]string
		if values == nil {
			v, errs = curOpts.read(raw, true)
		} else {
			v = *values
			errs = curOpts.validate(v)
		}
		set.Update(func(s State[T]) State[T] {
			if ctx.Err() != nil {
				return s
			}
			s.SubmitCount++
			s.IsDirty = s.IsDirty || !reflect.DeepEqual(s.Values, v)
			s.Values = v
			s.Errors = errs
			s.IsValid = len(errs) == 0
			s.IsSubmitting = s.IsValid
			return s
		})
		if len(errs) > 0 {
			guard.mu.Lock()
			if ctx.Err() == nil {
				guard.stop()
			}
			guard.mu.Unlock()
			return
		}
		if ctx.Err() != nil {
			return
		}
		run := func() {
			var err error
			if fn != nil {
				err = fn(ctx, v)
			}
			set.Update(func(s State[T]) State[T] {
				guard.mu.Lock()
				defer guard.mu.Unlock()
				if ctx.Err() != nil {
					return s
				}
				guard.stop()
				s.IsSubmitting = false
				if err != nil {
					s.Errors = maps.Clone(s.Errors)
					s.Errors["root"] = err.Error()
					s.IsValid = false
				}
				return s
			})
		}
		if !async {
			run()
			return
		}
		if term, ok := host.(interface{ Scheduler() scheduler.Scheduler }); ok {
			if sched := term.Scheduler(); sched != nil {
				sched.Spawn(func(schedCtx context.Context) {
					stopAfter := context.AfterFunc(schedCtx, cancel)
					defer stopAfter()
					run()
				})
				return
			}
		}
		go run()
	}
	api.HandleSubmitAsync = func(fn func(context.Context, T) error) func(map[string]any) {
		return func(raw map[string]any) { submit(fn, true, raw, nil) }
	}
	api.HandleSubmit = func(fn func(T) error) func(map[string]any) {
		return func(raw map[string]any) {
			submit(func(_ context.Context, v T) error {
				if fn == nil {
					return nil
				}
				return fn(v)
			}, false, raw, nil)
		}
	}
	api.SubmitValues = func(v T) { submit(nil, false, nil, &v) }
	api.Submit = func() { api.SubmitValues(get().Values) }
	api.SubmitAsync = func(fn func(context.Context, T) error) {
		v := get().Values
		submit(fn, true, nil, &v)
	}
	currentOptions := func() Options[T] {
		guard.mu.Lock()
		defer guard.mu.Unlock()
		return guard.opts
	}
	interact := func(v T, field string, blur bool) {
		opts := currentOptions()
		var errs map[string]string
		if opts.validatesInteraction(blur) {
			errs = opts.validate(v)
		}
		set.Update(func(s State[T]) State[T] { return s.interact(v, field, blur, errs) })
	}
	api.SetValue = func(v T) { interact(v, "", false) }
	api.SetField = func(field string, value any) error {
		v := get().Values
		if err := decodeFormData(map[string]any{field: value}, &v); err != nil {
			return err
		}
		api.SetValue(v)
		return nil
	}
	api.Touch = func(field string) { interact(get().Values, field, true) }

	kitex.UseEffectEveryRender(func() {
		f := ref.Current
		if b := bindingRef.Current; b != nil && b.form == f {
			return
		}
		cancelListeners()
		if f == nil {
			return
		}

		listen := func(e event.Event) {
			blur := e.Type() == event.EventFocusOut
			name := ""
			if c, ok := e.Target().(dom.FormControl); ok {
				name = c.Name()
			} else if _, ok := e.Target().(interface{ Value() string }); !ok {
				return
			}
			if blur && name == "" {
				return
			}
			opts := currentOptions()
			validate := opts.validatesInteraction(blur)
			v, errs := opts.read(f.Values(), validate)
			if !validate {
				errs = nil
			}
			set.Update(func(s State[T]) State[T] { return s.interact(v, name, blur, errs) })
		}
		reset := func(e event.Event) {
			if r, ok := e.(interface{ AfterReset(func()) }); ok && e.Target() == f {
				r.AfterReset(func() {
					guard.mu.Lock()
					initVals := guard.opts.InitialValues
					guard.mu.Unlock()
					resetState(initVals, false)
				})
			}
		}

		bindingRef.Current = &listenerBinding{
			form: f,
			subs: []event.Subscription{
				f.AddEventListener(event.EventChange, listen, event.Capture()),
				f.AddEventListener(event.EventInput, listen, event.Capture()),
				f.AddEventListener(event.EventFocusOut, listen, event.Capture()),
				f.AddEventListener(event.EventReset, reset, event.Capture()),
			},
		}
	})
	return api
}

func encodeValues[T any](value T, names map[string]any) map[string]any {
	out := make(map[string]any)
	var walk func(reflect.Value)
	walk = func(v reflect.Value) {
		if v.Kind() != reflect.Struct {
			return
		}
		for i := range v.NumField() {
			sf := v.Type().Field(i)
			if !sf.IsExported() {
				continue
			}
			fv := v.Field(i)
			_, ft := sf.Tag.Lookup("form")
			_, jt := sf.Tag.Lookup("json")
			if sf.Anonymous && fv.Kind() == reflect.Struct && !ft && !jt {
				walk(fv)
				continue
			}
			k, skip := resolveFieldKey(sf)
			if skip {
				continue
			}
			if k == "" {
				k = sf.Name
				for name := range names {
					if strings.EqualFold(k, name) {
						k = name
						break
					}
				}
			}
			for fv.Kind() == reflect.Pointer && !fv.IsNil() {
				fv = fv.Elem()
			}
			if fv.Kind() == reflect.Pointer {
				elemType := fv.Type()
				for elemType.Kind() == reflect.Pointer {
					elemType = elemType.Elem()
				}
				if elemType.Kind() == reflect.Bool {
					out[k] = false
				} else {
					out[k] = ""
				}
			} else {
				out[k] = fv.Interface()
			}
		}
	}
	walk(reflect.ValueOf(value))
	return out
}

func decodeFormData(rawData map[string]any, dst any) error {
	if len(rawData) == 0 {
		return nil
	}

	rv := reflect.ValueOf(dst)
	if rv.Kind() != reflect.Pointer || rv.IsNil() {
		return fmt.Errorf("destination must be a non-nil pointer, got %T", dst)
	}
	elem := rv.Elem()
	if elem.Kind() != reflect.Struct {
		return fmt.Errorf("destination must point to a struct, got %s", elem.Kind())
	}

	return decodeStruct(rawData, elem)
}

func decodeStruct(rawData map[string]any, target reflect.Value) error {
	t := target.Type()
	for i := range t.NumField() {
		sf := t.Field(i)
		if !sf.IsExported() {
			continue
		}

		if sf.Anonymous && sf.Type.Kind() == reflect.Struct {
			if _, hasForm := sf.Tag.Lookup("form"); !hasForm {
				if _, hasJSON := sf.Tag.Lookup("json"); !hasJSON {
					if err := decodeStruct(rawData, target.Field(i)); err != nil {
						return err
					}
					continue
				}
			}
		}

		key, skip := resolveFieldKey(sf)
		if skip {
			continue
		}

		raw, found := lookupFieldValue(rawData, key, sf.Name)
		if !found {
			continue
		}

		displayKey := key
		if displayKey == "" {
			displayKey = sf.Name
		}

		if err := assignFieldValue(target.Field(i), displayKey, raw); err != nil {
			return err
		}
	}
	return nil
}

func resolveFieldKey(sf reflect.StructField) (key string, skip bool) {
	if tag, ok := sf.Tag.Lookup("form"); ok {
		name, _, _ := strings.Cut(tag, ",")
		if name == "-" {
			return "", true
		}
		if name != "" {
			return name, false
		}
	}
	if tag, ok := sf.Tag.Lookup("json"); ok {
		name, _, _ := strings.Cut(tag, ",")
		if name == "-" {
			return "", true
		}
		if name != "" {
			return name, false
		}
	}
	return "", false
}

func lookupFieldValue(rawData map[string]any, tagKey, fieldName string) (any, bool) {
	if tagKey != "" {
		v, ok := rawData[tagKey]
		return v, ok
	}
	if v, ok := rawData[fieldName]; ok {
		return v, true
	}
	for k, v := range rawData {
		if strings.EqualFold(k, fieldName) {
			return v, true
		}
	}
	return nil, false
}

func assignFieldValue(fieldVal reflect.Value, fieldName string, raw any) error {
	if raw == nil {
		return nil
	}

	if fieldVal.Kind() == reflect.Pointer {
		ptr := reflect.New(fieldVal.Type().Elem())
		if err := assignFieldValue(ptr.Elem(), fieldName, raw); err != nil {
			return err
		}
		fieldVal.Set(ptr)
		return nil
	}

	rv := reflect.ValueOf(raw)
	if rv.Type().AssignableTo(fieldVal.Type()) {
		fieldVal.Set(rv)
		return nil
	}

	if s, ok := raw.(string); ok {
		return assignFromString(fieldVal, fieldName, s)
	}

	if isNumericKind(rv.Kind()) && isNumericKind(fieldVal.Kind()) {
		return assignNumeric(fieldVal, fieldName, rv)
	}

	return fmt.Errorf("field %s: cannot assign %T to %s", fieldName, raw, fieldVal.Type())
}

func assignFromString(fieldVal reflect.Value, fieldName, s string) error {
	trimmed := strings.TrimSpace(s)
	switch fieldVal.Kind() {
	case reflect.String:
		fieldVal.SetString(s)
		return nil
	case reflect.Bool:
		b, err := strconv.ParseBool(trimmed)
		if err != nil {
			return fmt.Errorf("field %s: invalid bool %q: %w", fieldName, s, err)
		}
		fieldVal.SetBool(b)
		return nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		n, err := strconv.ParseInt(trimmed, 10, fieldVal.Type().Bits())
		if err != nil {
			return fmt.Errorf("field %s: invalid integer %q: %w", fieldName, s, err)
		}
		fieldVal.SetInt(n)
		return nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		u, err := strconv.ParseUint(trimmed, 10, fieldVal.Type().Bits())
		if err != nil {
			return fmt.Errorf("field %s: invalid unsigned integer %q: %w", fieldName, s, err)
		}
		fieldVal.SetUint(u)
		return nil
	case reflect.Float32, reflect.Float64:
		f, err := strconv.ParseFloat(trimmed, fieldVal.Type().Bits())
		if err != nil {
			return fmt.Errorf("field %s: invalid float %q: %w", fieldName, s, err)
		}
		fieldVal.SetFloat(f)
		return nil
	default:
		return fmt.Errorf("field %s: cannot convert string %q to %s", fieldName, s, fieldVal.Type())
	}
}

func isNumericKind(k reflect.Kind) bool {
	switch k {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr,
		reflect.Float32, reflect.Float64:
		return true
	default:
		return false
	}
}

func assignNumeric(fieldVal reflect.Value, fieldName string, rv reflect.Value) error {
	switch fieldVal.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		var v int64
		switch rv.Kind() {
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
			v = rv.Int()
		case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
			u := rv.Uint()
			v = int64(u)
		case reflect.Float32, reflect.Float64:
			v = int64(rv.Float())
		}
		if fieldVal.OverflowInt(v) {
			return fmt.Errorf("field %s: value %v overflows %s", fieldName, rv.Interface(), fieldVal.Type())
		}
		fieldVal.SetInt(v)
		return nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		var u uint64
		switch rv.Kind() {
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
			iv := rv.Int()
			if iv < 0 {
				return fmt.Errorf("field %s: negative value %d cannot convert to %s", fieldName, iv, fieldVal.Type())
			}
			u = uint64(iv)
		case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
			u = rv.Uint()
		case reflect.Float32, reflect.Float64:
			fv := rv.Float()
			if fv < 0 {
				return fmt.Errorf("field %s: negative value %v cannot convert to %s", fieldName, fv, fieldVal.Type())
			}
			u = uint64(fv)
		}
		if fieldVal.OverflowUint(u) {
			return fmt.Errorf("field %s: value %v overflows %s", fieldName, rv.Interface(), fieldVal.Type())
		}
		fieldVal.SetUint(u)
		return nil
	case reflect.Float32, reflect.Float64:
		var f float64
		switch rv.Kind() {
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
			f = float64(rv.Int())
		case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
			f = float64(rv.Uint())
		case reflect.Float32, reflect.Float64:
			f = rv.Float()
		}
		if fieldVal.OverflowFloat(f) {
			return fmt.Errorf("field %s: value %v overflows %s", fieldName, rv.Interface(), fieldVal.Type())
		}
		fieldVal.SetFloat(f)
		return nil
	}
	return fmt.Errorf("field %s: cannot convert %T to %s", fieldName, rv.Interface(), fieldVal.Type())
}
