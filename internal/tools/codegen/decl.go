package codegen

// Param describes one parameter in a FuncSpec signature.
// Type may be a string or a codegen.Ident.
type Param struct {
	Name string
	Type any
}

// FuncSpec describes a Go function or method signature emitted by File.Func.
// Return may be nil/"" (void), a string, or a codegen.Ident.
type FuncSpec struct {
	Receiver string
	Name     string
	Params   []Param
	Return   any
}

// Func emits a Go function or method declaration ("func ... { ... }") followed
// by a blank line. Statements written inside body are indented by gofmt.
func (f *File) Func(spec FuncSpec, body func()) {
	args := make([]any, 0, 8+len(spec.Params)*4)
	args = append(args, "func ")
	if spec.Receiver != "" {
		args = append(args, "(", spec.Receiver, ") ")
	}
	args = append(args, spec.Name, "(")
	for i, p := range spec.Params {
		if i > 0 {
			args = append(args, ", ")
		}
		if p.Name != "" {
			args = append(args, p.Name, " ", p.Type)
		} else {
			args = append(args, p.Type)
		}
	}
	args = append(args, ")")
	if spec.Return != nil && spec.Return != "" {
		args = append(args, " ", spec.Return)
	}
	args = append(args, " {")
	f.P(args...)
	if body != nil {
		body()
	}
	f.P("}")
	f.P()
}

// Struct emits a Go struct declaration ("type <name> struct { ... }") followed
// by a blank line.
func (f *File) Struct(name string, body func(s *Struct)) {
	f.P("type ", name, " struct {")
	if body != nil {
		body(&Struct{f: f})
	}
	f.P("}")
	f.P()
}

// Struct builds fields inside a File.Struct block.
type Struct struct {
	f *File
}

// Comment writes one or more comment lines above the next field.
func (s *Struct) Comment(lines ...string) {
	s.f.Comment(lines...)
}

// Field appends a named field. typ may be a string or a codegen.Ident.
func (s *Struct) Field(name string, typ any) {
	s.f.P(name, " ", typ)
}

// FieldTag appends a named field with a raw struct tag (without surrounding backticks).
func (s *Struct) FieldTag(name string, typ any, tag string) {
	s.f.P(name, " ", typ, " `", tag, "`")
}

// Embed appends an embedded field type (string or codegen.Ident).
func (s *Struct) Embed(typ any) {
	s.f.P(typ)
}

// Const emits a grouped Go const block ("const ( ... )") followed by a blank line.
func (f *File) Const(body func(c *ConstBlock)) {
	f.P("const (")
	if body != nil {
		body(&ConstBlock{f: f})
	}
	f.P(")")
	f.P()
}

// ConstBlock builds entries inside a File.Const block.
type ConstBlock struct {
	f *File
}

// Comment writes one or more comment lines inside the const block.
func (c *ConstBlock) Comment(lines ...string) {
	c.f.Comment(lines...)
}

// Value appends a constant declaration. typ may be empty for untyped constants
// or a string / codegen.Ident for typed constants.
func (c *ConstBlock) Value(name string, typ any, expr any) {
	if typ == nil || typ == "" {
		c.f.P(name, " = ", expr)
		return
	}
	c.f.P(name, " ", typ, " = ", expr)
}
