package gfx

import (
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/kitex"
)

// Tags whose props are exactly [ElementProps].
type (
	// SpanProps configures a [Span] element.
	SpanProps ElementProps
	// BrProps configures a [Br] element.
	BrProps ElementProps
	// ULProps configures a [UL] element.
	ULProps ElementProps
	// OLProps configures an [OL] element.
	OLProps ElementProps
	// LIProps configures an [LI] element.
	LIProps ElementProps
	// TableProps configures a [Table] element.
	TableProps ElementProps
	// TableGroupProps configures [THead], [TBody] and [TFoot] elements.
	TableGroupProps ElementProps
	// TableRowProps configures a [TR] element.
	TableRowProps ElementProps
)

// HostRef returns the ref setter for the [Span] host element.
func (p SpanProps) HostRef() kitex.RefSetter          { return p.Ref }
func (p SpanProps) withStyle(s style.Style) SpanProps { p.Style = s; return p }

// HostRef returns the ref setter for the [Br] host element.
func (p BrProps) HostRef() kitex.RefSetter        { return p.Ref }
func (p BrProps) withStyle(s style.Style) BrProps { p.Style = s; return p }

// HostRef returns the ref setter for the [UL] host element.
func (p ULProps) HostRef() kitex.RefSetter        { return p.Ref }
func (p ULProps) withStyle(s style.Style) ULProps { p.Style = s; return p }

// HostRef returns the ref setter for the [OL] host element.
func (p OLProps) HostRef() kitex.RefSetter        { return p.Ref }
func (p OLProps) withStyle(s style.Style) OLProps { p.Style = s; return p }

// HostRef returns the ref setter for the [LI] host element.
func (p LIProps) HostRef() kitex.RefSetter        { return p.Ref }
func (p LIProps) withStyle(s style.Style) LIProps { p.Style = s; return p }

// HostRef returns the ref setter for the [Table] host element.
func (p TableProps) HostRef() kitex.RefSetter           { return p.Ref }
func (p TableProps) withStyle(s style.Style) TableProps { p.Style = s; return p }

// HostRef returns the ref setter for the table group host element.
func (p TableGroupProps) HostRef() kitex.RefSetter                { return p.Ref }
func (p TableGroupProps) withStyle(s style.Style) TableGroupProps { p.Style = s; return p }

// HostRef returns the ref setter for the [TR] host element.
func (p TableRowProps) HostRef() kitex.RefSetter              { return p.Ref }
func (p TableRowProps) withStyle(s style.Style) TableRowProps { p.Style = s; return p }
