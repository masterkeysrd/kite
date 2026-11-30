package winddt

import (
	_ "embed"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"

	"github.com/masterkeysrd/kite/devtools/inspector"
	"github.com/masterkeysrd/kite/engine"
	"github.com/masterkeysrd/kite/extras/wind"
)

//go:embed plugin.js
var pluginJS []byte

var (
	registryMu     sync.RWMutex
	trackedClients []*wind.Client
)

// TrackClient registers a wind.Client to be inspected by the winddt DevTools extension.
func TrackClient(client *wind.Client) {
	if client == nil {
		return
	}
	registryMu.Lock()
	defer registryMu.Unlock()
	if !slices.Contains(trackedClients, client) {
		trackedClients = append(trackedClients, client)
	}
}

// UntrackClient removes a wind.Client from the winddt DevTools registry.
func UntrackClient(client *wind.Client) {
	if client == nil {
		return
	}
	registryMu.Lock()
	defer registryMu.Unlock()
	for i, c := range trackedClients {
		if c == client {
			trackedClients = slices.Delete(trackedClients, i, i+1)
			break
		}
	}
}

// ResetRegistry clears all tracked wind clients (intended for tests).
func ResetRegistry() {
	registryMu.Lock()
	defer registryMu.Unlock()
	trackedClients = nil
}

// Register attaches the wind DevTools extension onto insp and tracks the given clients.
func Register(insp *inspector.Inspector, clients ...*wind.Client) {
	for _, c := range clients {
		TrackClient(c)
	}
	if insp != nil && insp.GetExtension("wind") == nil {
		insp.RegisterExtension(&windExtension{})
	}
}

type windExtension struct{}

var (
	_ inspector.Extension       = (*windExtension)(nil)
	_ inspector.ActionExtension = (*windExtension)(nil)
)

func (e *windExtension) Name() string {
	return "wind"
}

func (e *windExtension) Title() string {
	return "Queries"
}

func (e *windExtension) UIScript() []byte {
	return pluginJS
}

func (e *windExtension) GetPayload(_ *engine.Engine) any {
	registryMu.RLock()
	clients := slices.Clone(trackedClients)
	registryMu.RUnlock()

	out := make([]wind.QuerySnapshot, 0)
	for _, c := range clients {
		if c == nil {
			continue
		}
		out = append(out, c.SnapshotQueries()...)
	}

	if len(clients) > 1 {
		slices.SortFunc(out, func(a, b wind.QuerySnapshot) int {
			if c := strings.Compare(a.Key, b.Key); c != 0 {
				return c
			}
			return strings.Compare(a.ID, b.ID)
		})
	}

	return out
}

func (e *windExtension) HandleAction(_ *engine.Engine, action string, params json.RawMessage) (any, error) {
	var p struct {
		Key string `json:"key"`
		ID  string `json:"id"`
	}
	if len(params) > 0 {
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
	}

	key := p.ID
	if key == "" {
		key = p.Key
	}
	if key == "" {
		return nil, errors.New("winddt: missing query key")
	}

	registryMu.RLock()
	clients := slices.Clone(trackedClients)
	registryMu.RUnlock()

	var lastErr error
	for _, c := range clients {
		if c == nil {
			continue
		}
		err := c.PerformDevToolsAction(action, key)
		if err == nil {
			return map[string]any{
				"action": action,
				"key":    key,
			}, nil
		}
		if !errors.Is(err, wind.ErrQueryNotFound) && !errors.Is(err, wind.ErrClientClosed) {
			return nil, err
		}
		lastErr = err
	}

	if lastErr != nil {
		return nil, lastErr
	}
	return nil, errors.New("winddt: no tracked wind clients")
}
