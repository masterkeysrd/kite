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
	"github.com/masterkeysrd/kite/devtools/protocol"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/element"
	gfxruntime "github.com/masterkeysrd/kite/internal/gfx/runtime"
	termruntime "github.com/masterkeysrd/kite/internal/term/runtime"
	"github.com/masterkeysrd/kite/internal/text"
	terminal "github.com/masterkeysrd/kite/term/element"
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
	case *gfxruntime.Window:
		key = engine.KeyForNode(el)
	case *termruntime.Terminal:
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
	case *gfxruntime.Window:
		node = engine.NodeByKey(key)
	case *termruntime.Terminal:
		node = engine.NodeByKey(key)
	}

	el, ok := node.(dom.Element)
	if !ok || !el.IsConnected() || el.OwnerDocument() != call.eng.Document() {
		call.fail(protocol.StaleNode, "stale node")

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

	done(describe(el))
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

		bounds, ok := el.GetBoundingClientRect()
		result := kdp.DOMGetBoxModelResult{Window: rect(bounds)}
		if ok && win != nil && win.Origin != nil {
			bounds.Origin.X += win.Origin.X
			bounds.Origin.Y += win.Origin.Y
			screen := rect(bounds)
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

		if host := gfx.HostOf(call.eng.Document()); host != nil {
			win.Focused = host.State().Focused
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

func describe(el dom.Element) kdp.DOMDescribeResult {
	states := kdp.States{Focused: el.OwnerDocument().IsElementFocused(el)}
	if state, ok := el.(dom.DisabledState); ok {
		states.Disabled = state.IsDisabled()
	}

	return kdp.DOMDescribeResult{
		Role:       string(dom.RoleOf(el)),
		Name:       dom.AccessibleName(el),
		ID:         el.ID(),
		Tag:        el.TagName(),
		Attributes: maps.Collect(el.EachAttribute),
		States:     states,
		Text:       controlText(el),
	}
}

func controlText(el dom.Element) *kdp.Text {
	switch control := el.(type) {
	case element.TextControl:
		start, end := control.SelectionRange()
		info := &kdp.Text{
			Selection: [2]int{start, end},
			Caret:     control.CaretOffset(),
			Preedit:   markedText(control),
		}
		if form, ok := el.(dom.FormControl); ok {
			info.Value, _ = form.Value().(string)
		}

		return info
	case *terminal.InputElement:
		return terminalText(&control.Controller)
	case *terminal.TextAreaElement:
		return terminalText(&control.Controller)
	default:
		return nil
	}
}

func terminalText(controller *text.Controller) *kdp.Text {
	start, end := controller.SelectionRange()

	return &kdp.Text{
		Value:     controller.CommittedValue(),
		Selection: [2]int{start, end},
		Caret:     controller.Buffer().ByteOffset(),
		Preedit:   markedText(controller),
	}
}

func markedText(control element.MarkedText) *kdp.Marked {
	start, end, targets := control.Preedit()
	if targets == nil {
		return nil
	}

	preedit := &kdp.Marked{
		Text:        control.PreeditText(),
		Start:       start,
		End:         end,
		CaretHidden: control.PreeditCaretHidden(),
		Targets:     [][2]int{},
	}
	for from, to := range targets {
		preedit.Targets = append(preedit.Targets, [2]int{from, to})
	}

	return preedit
}

func rect(bounds geom.Rect) kdp.Rect {
	return kdp.Rect{
		Origin: kdp.Point{X: bounds.Origin.X, Y: bounds.Origin.Y},
		Size:   kdp.Size{Width: bounds.Size.Width, Height: bounds.Size.Height},
	}
}
