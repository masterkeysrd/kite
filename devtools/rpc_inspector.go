package devtools

import (
	"bytes"
	"context"
	"encoding/json"
	"time"

	"github.com/masterkeysrd/kite/devtools/inspector"
	"github.com/masterkeysrd/kite/devtools/kdp"
)

// InspectorEnable registers immediately, even when the document is stalled.
func (call *rpcCall) InspectorEnable(
	_ kdp.InspectorEnableParams,
	done func(kdp.InspectorEnableResult),
) {
	s := call.server
	if s.insp == nil {
		call.unsupported()

		return
	}

	s.mu.Lock()
	first := len(s.clients) == 0
	s.clients[call.rpcSession] = struct{}{}
	call.conn.ReplaceLatest(s.lastSnapshot)
	if first {
		ctx, cancel := context.WithCancel(context.Background())
		s.stopProbe = cancel
		go s.probe(ctx)
	}
	s.mu.Unlock()

	done(kdp.InspectorEnableResult{})
}

// InspectorDisable drops unread state without affecting event subscriptions.
func (call *rpcCall) InspectorDisable(
	_ kdp.InspectorDisableParams,
	done func(kdp.InspectorDisableResult),
) {
	call.leaveInspector()
	done(kdp.InspectorDisableResult{})
}

func (session *rpcSession) leaveInspector() {
	s := session.server
	s.mu.Lock()
	_, subscribed := s.clients[session]
	delete(s.clients, session)
	session.conn.ReplaceLatest(nil)
	last := subscribed && len(s.clients) == 0
	if last {
		s.stopProbe()
		s.stopProbe = nil
	}
	s.mu.Unlock()

	if last {
		s.runOnEngine(s.resetDebugOverlays)
	}
}

// probe shares a single outstanding loop task across all subscribers.
func (s *DevToolsServer) probe(ctx context.Context) {
	ticker := time.NewTicker(inspectionTimeout)
	defer ticker.Stop()

	answer := make(chan struct{}, 1)
	pending := true
	stalled := false
	s.runOnEngine(func() {
		if ctx.Err() == nil {
			s.broadcast()
		}
		answer <- struct{}{}
	})

	for {
		select {
		case <-ctx.Done():
			return
		case <-answer:
			pending = false
			if stalled {
				stalled = false
				s.Broadcast()
			}
		case <-ticker.C:
			if pending {
				stalled = true
				s.reportStall(ctx)

				continue
			}
			pending = true
			s.runOnEngine(func() { answer <- struct{}{} })
		}
	}
}

func (s *DevToolsServer) reportStall(ctx context.Context) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ctx.Err() != nil {
		return
	}

	s.lastSnapshot = []byte(`{"method":"Inspector.snapshot","params":{"status":"not responding"}}`)
	for session := range s.clients {
		session.conn.ReplaceLatest(s.lastSnapshot)
	}
}

// Broadcast requests a snapshot on the document loop from any goroutine.
func (s *DevToolsServer) Broadcast() {
	if s.HasClients() {
		s.runOnEngine(s.broadcast)
	}
}

func (s *DevToolsServer) broadcast() {
	if !s.HasClients() {
		return
	}

	data, err := json.Marshal(map[string]any{
		"method": "Inspector.snapshot",
		"params": s.insp.TakeSnapshot(),
	})
	if err != nil {
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if bytes.Equal(data, s.lastSnapshot) {
		return
	}

	s.lastSnapshot = data
	for session := range s.clients {
		session.conn.ReplaceLatest(data)
	}
}

func (s *DevToolsServer) resetDebugOverlays() {
	if s.eng.DebugXRay() {
		s.eng.SetDebugXRay(false)
	}
	if s.insp.PickerActive() {
		s.insp.SetPickerActive(false)
	}
	if grid, ok := s.eng.(inspector.GridTarget); ok && grid.DebugGrid() != 0 {
		grid.SetDebugGrid(0)
	}
	if hl, ok := s.eng.(inspector.HighlightTarget); ok && hl.HighlightedNode() != nil {
		hl.SetHighlightedNode(nil)
	}
	if pt, ok := s.eng.(inspector.PseudoTarget); ok {
		pt.ClearForcedPseudoStates()
	}
}
