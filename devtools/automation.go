package devtools

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/devtools/inspector"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/internal/text"
	term "github.com/masterkeysrd/kite/term/element"
)

func (s *DevToolsServer) automationRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /debug/query", s.snapshot)
	mux.HandleFunc("GET /debug/window", s.snapshot)
	idle := idleQueue{target: s.eng}
	mux.HandleFunc("GET /debug/idle", idle.handle)
	mux.HandleFunc("GET /debug/events", s.events)
}

type nodeInfo struct {
	Role     dom.Role   `json:"role"`
	Name     string     `json:"name"`
	ID       string     `json:"id"`
	Rect     geom.Rect  `json:"rect"`
	Screen   *geom.Rect `json:"screen"`
	Focused  bool       `json:"focused"`
	Disabled bool       `json:"disabled"`
	*textInfo
}

type textInfo struct {
	Value     string  `json:"value"`
	Selection [2]int  `json:"selection"`
	Caret     int     `json:"caret"`
	Preedit   *marked `json:"preedit"`
}

type marked struct {
	Text        string   `json:"text"`
	Start       int      `json:"start"`
	End         int      `json:"end"`
	Targets     [][2]int `json:"targets"`
	CaretHidden bool     `json:"caretHidden"`
}

func (t *textInfo) markedText(c element.MarkedText) {
	a, b, targets := c.Preedit()
	if targets == nil {
		return
	}
	m := &marked{Text: c.PreeditText(), Start: a, End: b, CaretHidden: c.PreeditCaretHidden(),
		Targets: [][2]int{}}
	for start, end := range targets {
		m.Targets = append(m.Targets, [2]int{start, end})
	}
	t.Preedit = m
}

func terminalText(c *text.Controller) *textInfo {
	a, b := c.SelectionRange()
	t := &textInfo{Value: c.CommittedValue(), Selection: [2]int{a, b}, Caret: c.Buffer().ByteOffset()}
	t.markedText(c)
	return t
}

func describe(el dom.Element, win *inspector.Window) nodeInfo {
	n := nodeInfo{Role: dom.RoleOf(el), Name: dom.AccessibleName(el), ID: el.ID(),
		Focused: el.OwnerDocument().CurrentFocus() == el}
	if d, ok := el.(dom.DisabledState); ok {
		n.Disabled = d.IsDisabled()
	}
	r, ok := el.GetBoundingClientRect()
	n.Rect = r
	if ok && win != nil && win.Origin != nil {
		r.Origin.X += win.Origin.X
		r.Origin.Y += win.Origin.Y
		n.Screen = &r
	}
	switch c := el.(type) {
	case element.TextControl:
		a, b := c.SelectionRange()
		n.textInfo = &textInfo{Selection: [2]int{a, b}, Caret: c.CaretOffset()}
		if control, ok := el.(dom.FormControl); ok {
			n.Value, _ = control.Value().(string)
		}
		n.markedText(c)
	case *term.InputElement:
		n.textInfo = terminalText(&c.Controller)
	case *term.TextAreaElement:
		n.textInfo = terminalText(&c.Controller)
	}
	return n
}

type snapshotReply struct {
	status int
	data   []byte
}

func (s *DevToolsServer) snapshot(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), inspectionTimeout)
	defer cancel()
	query := r.URL.Query().Get("q")
	window := r.URL.Path == "/debug/window"
	replies := make(chan snapshotReply, 1)
	s.eng.PostMacro(func() {
		if ctx.Err() != nil {
			return
		}
		s.eng.InspectWindow(func(win *inspector.Window) {
			if ctx.Err() != nil {
				return
			}
			doc := s.eng.Document()
			if win != nil {
				if view := gfx.ViewOf(doc); view != nil {
					win.Focused = view.State().Focused
				}
			}
			var result any = win
			status := http.StatusOK
			if window && win == nil {
				status = http.StatusNotFound
			}
			if !window {
				nodes, err := domtest.ForDocument(doc, nil).QueryAll(query)
				if err != nil {
					status = http.StatusBadRequest
					result = err.Error()
				} else {
					rows := make([]nodeInfo, len(nodes))
					for i, el := range nodes {
						rows[i] = describe(el, win)
					}
					result = rows
				}
			}
			data, err := json.Marshal(result)
			if err != nil {
				status = http.StatusInternalServerError
			}
			replies <- snapshotReply{status, data}
		})
	})
	select {
	case reply := <-replies:
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(reply.status)
		_, _ = w.Write(reply.data)
	case <-ctx.Done():
		http.Error(w, "not responding", http.StatusGatewayTimeout)
	}
}

type idleQueue struct {
	target  inspector.Target
	waiting map[chan struct{}]uint64
}

func (q *idleQueue) afterFrame() {
	if len(q.waiting) == 0 {
		return
	}
	count, idle := q.target.InspectionFrame()
	for done, before := range q.waiting {
		if idle && count > before {
			delete(q.waiting, done)
			close(done)
		}
	}
	if len(q.waiting) > 0 {
		q.target.Repaint()
	}
}

func (q *idleQueue) handle(w http.ResponseWriter, r *http.Request) {
	timeout := inspectionTimeout
	if raw := r.URL.Query().Get("timeout"); raw != "" {
		d, err := time.ParseDuration(raw)
		if err != nil || d <= 0 {
			http.Error(w, "expected positive duration", 400)
			return
		}
		timeout = min(d, inspectionTimeout)
	}
	ctx, cancel := context.WithTimeout(r.Context(), timeout)
	defer cancel()
	done := make(chan struct{})
	q.target.PostMacro(func() {
		if ctx.Err() != nil {
			return
		}
		if q.waiting == nil {
			q.waiting = make(map[chan struct{}]uint64)
			q.target.OnFrameRendered(q.afterFrame)
		}
		q.waiting[done], _ = q.target.InspectionFrame()
		q.target.Repaint()
	})
	select {
	case <-done:
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"idle":true}`))
	case <-ctx.Done():
		q.target.PostMacro(func() { delete(q.waiting, done) })
		http.Error(w, "not responding", http.StatusRequestTimeout)
	}
}
