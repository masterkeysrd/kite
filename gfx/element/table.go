package element

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/gfx/style"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
)

// TableElement lays its rows and cells out as a grid, like an HTML table.
type TableElement struct {
	elementBase[TableElement]
}

// TableSectionElement groups table rows as a header, body or footer, like an
// HTML thead, tbody or tfoot.
type TableSectionElement struct {
	elementBase[TableSectionElement]
}

// TableRowElement is one row of a table, like an HTML tr.
type TableRowElement struct {
	elementBase[TableRowElement]
}

// TableCellElement is a table cell, like an HTML td or th. It can span several
// columns or rows.
type TableCellElement struct {
	elementBase[TableCellElement]
	colSpan int
	rowSpan int
}

var (
	_ Element = (*TableElement)(nil)
	_ Element = (*TableSectionElement)(nil)
	_ Element = (*TableRowElement)(nil)
	_ Element = (*TableCellElement)(nil)
)

// NewTable creates a detached table in doc with the given children.
func NewTable(doc dom.Document, children ...any) *TableElement {
	el := &TableElement{}
	el.initBase(doc.CreateElement("table", el), el, elementStyles{Default: &displayTableStyle})
	return el.AddChild(children...)
}

// Table creates a detached table with the given children.
func Table(children ...any) *TableElement {
	return NewTable(orphanDocument, children...)
}

// Shared, read-only default styles of the table family.
var (
	displayTableStyle            = style.S().Display(style.DisplayTable)
	displayTableHeaderGroupStyle = style.S().Display(style.DisplayTableHeaderGroup)
	displayTableRowGroupStyle    = style.S().Display(style.DisplayTableRowGroup)
	displayTableFooterGroupStyle = style.S().Display(style.DisplayTableFooterGroup)
	displayTableRowStyle         = style.S().Display(style.DisplayTableRow)
	displayTableCellStyle        = style.S().Display(style.DisplayTableCell)
	tableHeaderCellStyle         = style.S().
					FontWeight(style.FontWeightBold).
					TextAlign(style.TextAlignCenter).
					Display(style.DisplayTableCell)
)

func newSection(
	doc dom.Document,
	tag string,
	def *style.Style,
	children []any,
) *TableSectionElement {
	el := &TableSectionElement{}
	el.initBase(doc.CreateElement(tag, el), el, elementStyles{Default: def})
	return el.AddChild(children...)
}

// NewTableHeader creates a detached header group (thead) in doc.
func NewTableHeader(doc dom.Document, children ...any) *TableSectionElement {
	return newSection(doc, "thead", &displayTableHeaderGroupStyle, children)
}

// NewTableBody creates a detached body group (tbody) in doc.
func NewTableBody(doc dom.Document, children ...any) *TableSectionElement {
	return newSection(doc, "tbody", &displayTableRowGroupStyle, children)
}

// NewTableFooter creates a detached footer group (tfoot) in doc.
func NewTableFooter(doc dom.Document, children ...any) *TableSectionElement {
	return newSection(doc, "tfoot", &displayTableFooterGroupStyle, children)
}

// THead creates a detached header group with the given rows.
func THead(children ...any) *TableSectionElement {
	return NewTableHeader(orphanDocument, children...)
}

// TBody creates a detached body group with the given rows.
func TBody(children ...any) *TableSectionElement {
	return NewTableBody(orphanDocument, children...)
}

// TFoot creates a detached footer group with the given rows.
func TFoot(children ...any) *TableSectionElement {
	return NewTableFooter(orphanDocument, children...)
}

// NewTableRow creates a detached row in doc with the given cells.
func NewTableRow(doc dom.Document, children ...any) *TableRowElement {
	el := &TableRowElement{}
	el.initBase(doc.CreateElement("tr", el), el, elementStyles{Default: &displayTableRowStyle})
	return el.AddChild(children...)
}

// TR creates a detached row with the given cells.
func TR(children ...any) *TableRowElement {
	return NewTableRow(orphanDocument, children...)
}

func newCell(
	doc dom.Document,
	tag string,
	def *style.Style,
	children []any,
) *TableCellElement {
	el := &TableCellElement{colSpan: 1, rowSpan: 1}
	el.initBase(doc.CreateElement(tag, el), el, elementStyles{Default: def})
	return el.AddChild(children...)
}

// NewTableCell creates a detached data cell (td) in doc with the given children.
func NewTableCell(doc dom.Document, children ...any) *TableCellElement {
	return newCell(doc, "td", &displayTableCellStyle, children)
}

// NewTableHeaderCell creates a detached header cell (th) in doc. Header cells
// are bold and centered by default.
func NewTableHeaderCell(doc dom.Document, children ...any) *TableCellElement {
	return newCell(doc, "th", &tableHeaderCellStyle, children)
}

// TD creates a detached data cell with the given children.
func TD(children ...any) *TableCellElement {
	return NewTableCell(orphanDocument, children...)
}

// TH creates a detached header cell with the given children.
func TH(children ...any) *TableCellElement {
	return NewTableHeaderCell(orphanDocument, children...)
}

// SetColSpan sets how many columns the cell covers. Values below 1 mean 1.
func (c *TableCellElement) SetColSpan(span int) *TableCellElement {
	c.assertMutable()
	c.colSpan = max(1, span)
	c.markChanged()
	return c
}

// ColSpan returns how many columns the cell covers.
func (c *TableCellElement) ColSpan() int { return c.colSpan }

// SetRowSpan sets how many rows the cell covers. Values below 1 mean 1.
func (c *TableCellElement) SetRowSpan(span int) *TableCellElement {
	c.assertMutable()
	c.rowSpan = max(1, span)
	c.markChanged()
	return c
}

// RowSpan returns how many rows the cell covers.
func (c *TableCellElement) RowSpan() int { return c.rowSpan }

func (c *TableCellElement) markChanged() {
	if d := internaldom.AsDirty(c); d != nil {
		d.MarkNeedsSync()
	}
}
