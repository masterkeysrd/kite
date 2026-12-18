package devtools

import (
	"maps"
	"strconv"
	"strings"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/devtools/inspector"
	"github.com/masterkeysrd/kite/devtools/kdp"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/internal/gfx/host"
	term "github.com/masterkeysrd/kite/internal/term/host"
)

// Inspector keys use a decimal suffix that fits a KDP node handle.
const (
	nodeIDBase = 10
	nodeIDBits = 64
)

// handle reuses stable inspector keys instead of retaining another node map.
func (session *rpcSession) handle(el dom.Element) uint64 {
	var key string
	switch engine := session.eng.(type) {
	case *host.Window:
		key = engine.KeyForNode(el)
	case *term.Terminal:
		key = engine.KeyForNode(el)
	}

	id, _ := strconv.ParseUint(strings.TrimPrefix(key, "n"), nodeIDBase, nodeIDBits)

	return id
}

// resolve rejects missing handles and nodes no longer in this document.
func (call *rpcCall) resolve(id uint64) dom.Element {
	if id == 0 {
		call.invalid()

		return nil
	}

	key := "n" + strconv.FormatUint(id, nodeIDBase)
	var node dom.Node
	switch engine := call.eng.(type) {
	case *host.Window:
		node = engine.NodeByKey(key)
	case *term.Terminal:
		node = engine.NodeByKey(key)
	}

	el, ok := node.(dom.Element)
	if !ok || !el.IsConnected() || el.OwnerDocument() != call.eng.Document() {
		call.fail(staleNode, "stale node")

		return nil
	}

	return el
}

// DOMQuery returns handles in public document order.
func (call *rpcCall) DOMQuery(params kdp.DOMQueryParams, done func(kdp.DOMQueryResult)) {
	elements, err := domtest.ForDocument(call.eng.Document(), nil).QueryAll(params.Q)
	if err != nil {
		call.invalid()

		return
	}

	nodes := make([]uint64, len(elements))
	for index, el := range elements {
		nodes[index] = call.handle(el)
	}

	done(kdp.DOMQueryResult{Nodes: nodes})
}

// DOMDescribe reports attributes, interaction state and optional text.
func (call *rpcCall) DOMDescribe(params kdp.DOMDescribeParams, done func(kdp.DOMDescribeResult)) {
	el := call.resolve(params.Node)
	if el == nil {
		return
	}

	info := describe(el, nil)
	attrs := maps.Collect(el.EachAttribute)
	result := kdp.DOMDescribeResult{
		Role:       string(info.Role),
		Name:       info.Name,
		ID:         info.ID,
		Tag:        el.TagName(),
		Attributes: attrs,
		States:     kdp.States{Focused: info.Focused, Disabled: info.Disabled},
	}

	if info.textInfo != nil {
		result.Text = &kdp.Text{
			Value:     info.Value,
			Selection: info.Selection,
			Caret:     info.Caret,
			Preedit:   (*kdp.Marked)(info.Preedit),
		}
	}

	done(result)
}

// DOMGetBoxModel resolves the node after asynchronous screen mapping completes.
func (call *rpcCall) DOMGetBoxModel(
	params kdp.DOMGetBoxModelParams,
	done func(kdp.DOMGetBoxModelResult),
) {
	call.eng.InspectWindow(func(win *inspector.Window) {
		if call.ctx.Err() != nil {
			return
		}

		el := call.resolve(params.Node)
		if el == nil {
			return
		}

		info := describe(el, win)
		result := kdp.DOMGetBoxModelResult{Window: rect(info.Rect)}
		if info.Screen != nil {
			screen := rect(*info.Screen)
			result.Screen = &screen
		}

		done(result)
	})
}

// WindowGet reads GFX surface facts on the document loop.
func (call *rpcCall) WindowGet(_ kdp.WindowGetParams, done func(kdp.WindowGetResult)) {
	call.eng.InspectWindow(func(win *inspector.Window) {
		if call.ctx.Err() != nil {
			return
		}
		if win == nil {
			call.unsupported()

			return
		}

		if view := gfx.ViewOf(call.eng.Document()); view != nil {
			win.Focused = view.State().Focused
		}

		result := kdp.WindowGetResult{
			Size:    kdp.Size{Width: win.Size.Width, Height: win.Size.Height},
			Scale:   win.Scale,
			Focused: win.Focused,
			Caps:    win.Caps,
		}
		if win.Origin != nil {
			result.ScreenOrigin = &kdp.Point{X: win.Origin.X, Y: win.Origin.Y}
		}

		done(result)
	})
}

func rect(bounds geom.Rect) kdp.Rect {
	return kdp.Rect{
		Origin: kdp.Point{X: bounds.Origin.X, Y: bounds.Origin.Y},
		Size:   kdp.Size{Width: bounds.Size.Width, Height: bounds.Size.Height},
	}
}
