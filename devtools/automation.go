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

// nodeInfo holds one public query match in document and screen coordinates.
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

// textInfo separates committed text from an active composition.
type textInfo struct {
	Value     string  `json:"value"`
	Selection [2]int  `json:"selection"`
	Caret     int     `json:"caret"`
	Preedit   *marked `json:"preedit"`
}

// marked describes provisional text and target ranges in display-text bytes.
type marked struct {
	Text        string   `json:"text"`
	Start       int      `json:"start"`
	End         int      `json:"end"`
	Targets     [][2]int `json:"targets"`
	CaretHidden bool     `json:"caretHidden"`
}

// snapshotReply returns encoded data, never live nodes, to the HTTP handler.
type snapshotReply struct {
	status int
	data   []byte
}

// idleQueue shares one frame callback among requests on the same document loop.
type idleQueue struct {
	target  inspector.Target
	waiting map[chan struct{}]idleWait
}

// idleWait requires a commit newer than the count observed at registration.
type idleWait struct {
	before uint64
	finish func()
}

func (s *DevToolsServer) automationRoutes(mux *http.ServeMux) {
	idle := idleQueue{target: s.eng}

	mux.HandleFunc("GET /debug/query", s.snapshot)
	mux.HandleFunc("GET /debug/window", s.snapshot)
	mux.HandleFunc("GET /debug/idle", idle.handle)
	mux.HandleFunc("GET /debug/events", s.events)
}

// snapshot bounds inspection even when a document is paused or closed.
func (s *DevToolsServer) snapshot(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), inspectionTimeout)
	defer cancel()

	query := r.URL.Query().Get("q")
	path := r.URL.Path
	replies := make(chan snapshotReply, 1)

	inspect := func(win *inspector.Window) {
		if ctx.Err() == nil {
			replies <- buildSnapshot(s.eng.Document(), win, path, query)
		}
	}

	s.eng.PostMacro(func() {
		if ctx.Err() == nil {
			s.eng.InspectWindow(inspect)
		}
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

// handle waits for a new idle frame and removes expired requests on the loop.
func (q *idleQueue) handle(w http.ResponseWriter, r *http.Request) {
	timeout := inspectionTimeout
	if raw := r.URL.Query().Get("timeout"); raw != "" {
		duration, err := time.ParseDuration(raw)
		if err != nil || duration <= 0 {
			http.Error(w, "expected positive duration", http.StatusBadRequest)

			return
		}
		timeout = min(duration, inspectionTimeout)
	}

	ctx, cancel := context.WithTimeout(r.Context(), timeout)
	defer cancel()

	done := make(chan struct{})
	q.target.PostMacro(func() {
		if ctx.Err() != nil {
			return
		}

		q.wait(done, func() { close(done) })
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

// wait records the current commit count before requesting a repaint.
func (q *idleQueue) wait(done chan struct{}, finish func()) {
	if q.waiting == nil {
		q.waiting = make(map[chan struct{}]idleWait)
		q.target.OnFrameRendered(q.afterFrame)
	}

	before, _ := q.target.InspectionFrame()
	q.waiting[done] = idleWait{before: before, finish: finish}
	q.target.Repaint()
}

// afterFrame completes eligible waits and keeps outstanding ones progressing.
func (q *idleQueue) afterFrame() {
	if len(q.waiting) == 0 {
		return
	}

	count, idle := q.target.InspectionFrame()
	for done, wait := range q.waiting {
		if !idle || count <= wait.before {
			continue
		}

		delete(q.waiting, done)
		wait.finish()
	}

	if len(q.waiting) > 0 {
		q.target.Repaint()
	}
}

// markedText preserves the distinction between no preedit and no target ranges.
func (info *textInfo) markedText(control element.MarkedText) {
	start, end, targets := control.Preedit()
	if targets == nil {
		return
	}

	preedit := &marked{
		Text:        control.PreeditText(),
		Start:       start,
		End:         end,
		CaretHidden: control.PreeditCaretHidden(),
		Targets:     [][2]int{},
	}
	for from, to := range targets {
		preedit.Targets = append(preedit.Targets, [2]int{from, to})
	}

	info.Preedit = preedit
}

// buildSnapshot resolves a window or query on the document loop.
func buildSnapshot(doc dom.Document, win *inspector.Window, path, query string) snapshotReply {
	if win != nil {
		if view := gfx.ViewOf(doc); view != nil {
			win.Focused = view.State().Focused
		}
	}

	if path == "/debug/window" {
		if win == nil {
			return encodeSnapshot(http.StatusNotFound, win)
		}

		return encodeSnapshot(http.StatusOK, win)
	}

	nodes, err := domtest.ForDocument(doc, nil).QueryAll(query)
	if err != nil {
		return encodeSnapshot(http.StatusBadRequest, err.Error())
	}

	rows := make([]nodeInfo, len(nodes))
	for index, el := range nodes {
		rows[index] = describe(el, win)
	}

	return encodeSnapshot(http.StatusOK, rows)
}

// encodeSnapshot keeps serialization on the document loop.
func encodeSnapshot(status int, result any) snapshotReply {
	data, err := json.Marshal(result)
	if err != nil {
		status = http.StatusInternalServerError
	}

	return snapshotReply{status: status, data: data}
}

// describe maps geometry to the screen when its origin is known.
func describe(el dom.Element, win *inspector.Window) nodeInfo {
	info := nodeInfo{
		Role:    dom.RoleOf(el),
		Name:    dom.AccessibleName(el),
		ID:      el.ID(),
		Focused: el.OwnerDocument().CurrentFocus() == el,
	}
	if state, ok := el.(dom.DisabledState); ok {
		info.Disabled = state.IsDisabled()
	}

	bounds, ok := el.GetBoundingClientRect()
	info.Rect = bounds
	if ok && win != nil && win.Origin != nil {
		bounds.Origin.X += win.Origin.X
		bounds.Origin.Y += win.Origin.Y
		info.Screen = &bounds
	}

	info.textInfo = controlText(el)

	return info
}

// controlText normalizes text controls without exposing their private subtrees.
func controlText(el dom.Element) *textInfo {
	switch control := el.(type) {
	case element.TextControl:
		start, end := control.SelectionRange()
		info := &textInfo{Selection: [2]int{start, end}, Caret: control.CaretOffset()}
		if form, ok := el.(dom.FormControl); ok {
			info.Value, _ = form.Value().(string)
		}
		info.markedText(control)

		return info
	case *term.InputElement:
		return terminalText(&control.Controller)
	case *term.TextAreaElement:
		return terminalText(&control.Controller)
	default:
		return nil
	}
}

// terminalText reads the committed value separately from the preedit.
func terminalText(controller *text.Controller) *textInfo {
	start, end := controller.SelectionRange()
	info := &textInfo{
		Value:     controller.CommittedValue(),
		Selection: [2]int{start, end},
		Caret:     controller.Buffer().ByteOffset(),
	}
	info.markedText(controller)

	return info
}
