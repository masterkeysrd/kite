package stage

import (
	"github.com/masterkeysrd/kite/kitex"
)

// Scene represents a single rendering scenario of a component.
type Scene struct {
	Name   string
	Render func(c *Context) kitex.Node
}

// Stage manages components and their scenes for isolation testing.
type Stage struct {
	*Registry
	decorator func(*Context, kitex.Node) kitex.Node
	globals   []Control
}

// New creates a new Stage manager.
func New() *Stage {
	return &Stage{
		Registry: NewRegistry(),
	}
}

// WithDecorator sets a wrapper function that is applied around every rendered
// scene node. Use it to inject global providers — theme contexts, store
// providers, or any kitex.Node wrapper — without modifying individual scenes.
//
// Example:
//
//	stg := stage.New()
//	stg.WithDecorator(func(n kitex.Node) kitex.Node {
//		return ThemeCtx.Provider(myTheme, n)
//	})
func (s *Stage) WithDecorator(fn func(kitex.Node) kitex.Node) *Stage {
	s.decorator = func(c *Context, n kitex.Node) kitex.Node {
		return fn(n)
	}
	return s
}

// WithContextDecorator sets a context-aware wrapper function that is applied
// around every rendered scene node, exposing global controls to the decorator.
func (s *Stage) WithContextDecorator(fn func(*Context, kitex.Node) kitex.Node) *Stage {
	s.decorator = fn
	return s
}

// GlobalText registers a global text control.
func (s *Stage) GlobalText(name string, defaultValue string) *Stage {
	s.globals = append(s.globals, Control{
		Name:    name,
		Type:    ControlTypeText,
		Default: defaultValue,
	})
	return s
}

// GlobalBool registers a global boolean control.
func (s *Stage) GlobalBool(name string, defaultValue bool) *Stage {
	s.globals = append(s.globals, Control{
		Name:    name,
		Type:    ControlTypeBool,
		Default: defaultValue,
	})
	return s
}

// GlobalSelect registers a global dropdown select control.
func (s *Stage) GlobalSelect(name string, options []string, defaultValue string) *Stage {
	s.globals = append(s.globals, Control{
		Name:    name,
		Type:    ControlTypeSelect,
		Default: defaultValue,
		Options: options,
	})
	return s
}

// GlobalInt registers a global integer control.
func (s *Stage) GlobalInt(name string, defaultValue int) *Stage {
	s.globals = append(s.globals, Control{
		Name:    name,
		Type:    ControlTypeInt,
		Default: defaultValue,
	})
	return s
}

// Register registers a list of scenes for a component.
func (s *Stage) Register(component string, scenes []Scene) {
	s.RegisterRaw(component, scenes)
}

// Merge merges components from another sub-registry into this stage,
// prepending the given prefix (if any) to the component paths.
func (s *Stage) Merge(prefix string, reg *Registry) {
	for compName, scenes := range reg.components {
		fullPath := compName
		if prefix != "" {
			fullPath = prefix + "/" + compName
		}
		s.RegisterRaw(fullPath, scenes)
	}
}

func (s *Stage) Scenes() map[string][]Scene                       { return s.components }
func (s *Stage) Globals() []Control                               { return s.globals }
func (s *Stage) Decorator() func(*Context, kitex.Node) kitex.Node { return s.decorator }
