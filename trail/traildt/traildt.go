package traildt

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/devtools/inspector"
	"github.com/masterkeysrd/kite/trail"
)

const maxHistoryEntries = 200

//go:embed plugin.js
var pluginJS []byte

// EntrySnapshot is the JSON-friendly representation of a captured scrollback flush.
type EntrySnapshot struct {
	Seq       uint64   `json:"seq"`
	Time      string   `json:"time"`
	Source    string   `json:"source"`
	LineCount int      `json:"lineCount"`
	Lines     []string `json:"lines"`
}

// Snapshot is the JSON-friendly payload returned by the trail DevTools extension.
type Snapshot struct {
	Running        bool            `json:"running"`
	Exiting        bool            `json:"exiting"`
	InterceptLog   bool            `json:"interceptLog"`
	LiveHeight     int             `json:"liveHeight"`
	ViewportWidth  int             `json:"viewportWidth"`
	TotalFlushes   uint64          `json:"totalFlushes"`
	TotalLines     uint64          `json:"totalLines"`
	ContainerKey   string          `json:"containerKey,omitempty"`
	ContainerDomID string          `json:"containerDomId,omitempty"`
	Entries        []EntrySnapshot `json:"entries"`
}

// Register attaches the trail DevTools extension onto insp and observes
// permanent scrollback flushes emitted by inst. The observer subscription is
// automatically cleaned up when the underlying engine stops.
func Register(insp *inspector.Inspector, inst *trail.Instance) {
	if insp == nil || inst == nil {
		return
	}
	if insp.GetExtension("trail") != nil {
		return
	}

	ext := newExtension(inst, maxHistoryEntries)
	ext.unsub = inst.OnScrollback(ext.record)
	if eng := inst.Engine(); eng != nil {
		eng.Loop().OnStop(ext.close)
	}
	insp.RegisterExtension(ext)
}

type extension struct {
	inst  *trail.Instance
	unsub func()

	mu      sync.RWMutex
	closed  bool
	cap     int
	entries []EntrySnapshot
	head    int
}

var (
	_ inspector.Extension       = (*extension)(nil)
	_ inspector.ActionExtension = (*extension)(nil)
)

func newExtension(inst *trail.Instance, capacity int) *extension {
	if capacity <= 0 {
		capacity = maxHistoryEntries
	}
	return &extension{
		inst: inst,
		cap:  capacity,
	}
}

func (e *extension) Name() string {
	return "trail"
}

func (e *extension) Title() string {
	return "Trail"
}

func (e *extension) UIScript() []byte {
	return pluginJS
}

func (e *extension) record(entry trail.ScrollbackEntry) {
	lines := make([]string, len(entry.Lines))
	copy(lines, entry.Lines)
	snap := EntrySnapshot{
		Seq:       entry.Seq,
		Time:      entry.Time.UTC().Format(time.RFC3339Nano),
		Source:    entry.Source,
		LineCount: len(lines),
		Lines:     lines,
	}

	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return
	}
	if len(e.entries) < e.cap {
		e.entries = append(e.entries, snap)
		return
	}
	e.entries[e.head] = snap
	e.head = (e.head + 1) % e.cap
}

func (e *extension) clear() {
	e.mu.Lock()
	e.entries = nil
	e.head = 0
	e.mu.Unlock()
}

func (e *extension) close() {
	e.mu.Lock()
	e.closed = true
	unsub := e.unsub
	e.unsub = nil
	e.mu.Unlock()
	if unsub != nil {
		unsub()
	}
}

func (e *extension) snapshotEntries() []EntrySnapshot {
	e.mu.RLock()
	defer e.mu.RUnlock()

	n := len(e.entries)
	out := make([]EntrySnapshot, n)
	if n == 0 {
		return out
	}
	if e.head == 0 {
		copy(out, e.entries)
		return out
	}
	tail := copy(out, e.entries[e.head:])
	copy(out[tail:], e.entries[:e.head])
	return out
}

func (e *extension) GetPayload(target inspector.Target) any {
	state := e.inst.InspectState()
	snap := Snapshot{
		Running:       state.Running,
		Exiting:       state.Exiting,
		InterceptLog:  state.InterceptLog,
		LiveHeight:    state.LiveHeight,
		ViewportWidth: state.ViewportWidth,
		TotalFlushes:  state.TotalFlushes,
		TotalLines:    state.TotalLines,
		Entries:       e.snapshotEntries(),
	}

	if container := e.inst.Container(); container != nil && target != nil {
		if kp, ok := target.(interface{ KeyForNode(dom.Node) string }); ok {
			snap.ContainerKey = kp.KeyForNode(container)
		}
		if lp, ok := target.(interface {
			InspectionLookup() func(any) (string, any)
		}); ok {
			if lookup := lp.InspectionLookup(); lookup != nil {
				domID, _ := lookup(container)
				snap.ContainerDomID = domID
			}
		}
	}

	return snap
}

func (e *extension) HandleAction(_ inspector.Target, action string, params json.RawMessage) (any, error) {
	switch action {
	case "clear":
		e.clear()
		return map[string]any{"action": "clear"}, nil

	case "emit":
		var p struct {
			Text string `json:"text"`
		}
		if len(params) > 0 {
			if err := json.Unmarshal(params, &p); err != nil {
				return nil, err
			}
		}
		if strings.TrimSpace(p.Text) == "" {
			return nil, errors.New("traildt: emit requires non-empty text")
		}
		e.inst.Println(p.Text)
		return map[string]any{"action": "emit", "text": p.Text}, nil

	default:
		return nil, fmt.Errorf("traildt: unknown action %q", action)
	}
}
