package data

import "fmt"

const (
	Columns = 120
	Lines   = 40
)

type Row struct {
	Title string
	Badge string
}

type Dashboard struct {
	Header  string
	Sidebar []string
	Rows    []Row
}

func NewDashboard() Dashboard {
	return NewDashboardRows(2_000)
}

func NewDashboardRows(rows int) Dashboard {
	d := Dashboard{Header: "Dashboard Header", Sidebar: make([]string, 10), Rows: make([]Row, rows)}
	for i := range d.Sidebar {
		d.Sidebar[i] = fmt.Sprintf("Sidebar Link %d", i)
	}
	for i := range d.Rows {
		d.Rows[i] = Row{Title: fmt.Sprintf("Item Title #%d", i), Badge: "ACTIVE"}
	}
	return d
}
