package devtools

import (
	"bytes"
	"errors"
	"io"

	"github.com/masterkeysrd/kite/devtools/inspector"
	"github.com/masterkeysrd/kite/devtools/kdp"
	"github.com/masterkeysrd/kite/devtools/protocol"
	"github.com/masterkeysrd/kite/internal/kdpws"
)

var (
	_ io.Writer         = (*traceBuffer)(nil)
	_ overlayHandler    = (*rpcCall)(nil)
	_ tracingHandler    = (*rpcCall)(nil)
	_ extensionsHandler = (*rpcCall)(nil)
	_ inspectorHandler  = (*rpcCall)(nil)
)

type traceBuffer struct {
	data bytes.Buffer
}

// OverlaySetXRay toggles the target's box outlines.
func (call *rpcCall) OverlaySetXRay(
	p kdp.OverlaySetXRayParams,
	done func(kdp.OverlaySetXRayResult),
) {
	call.eng.SetDebugXRay(p.Enabled)
	call.server.broadcast()
	done(kdp.OverlaySetXRayResult{})
}

// OverlaySetGrid sets the grid spacing on pixel targets.
func (call *rpcCall) OverlaySetGrid(
	p kdp.OverlaySetGridParams,
	done func(kdp.OverlaySetGridResult),
) {
	grid, ok := call.eng.(inspector.GridTarget)
	if !ok {
		call.unsupported()

		return
	}

	grid.SetDebugGrid(p.Step)
	call.server.broadcast()
	done(kdp.OverlaySetGridResult{})
}

// OverlaySetPicker controls picking and terminal mouse tracking together.
func (call *rpcCall) OverlaySetPicker(
	p kdp.OverlaySetPickerParams,
	done func(kdp.OverlaySetPickerResult),
) {
	highlight, ok := call.eng.(inspector.HighlightTarget)
	if !ok || call.server.insp == nil {
		call.unsupported()

		return
	}

	call.server.insp.SetPickerActive(p.Active)
	if !p.Active {
		highlight.SetHighlightedNode(nil)
	}
	call.server.broadcast()
	done(kdp.OverlaySetPickerResult{})
}

// OverlayHighlight clears the highlight for an empty or stale key.
func (call *rpcCall) OverlayHighlight(
	p kdp.OverlayHighlightParams,
	done func(kdp.OverlayHighlightResult),
) {
	highlight, ok := call.eng.(inspector.HighlightTarget)
	if !ok {
		call.unsupported()

		return
	}

	highlight.SetHighlightedNode(highlight.NodeByKey(p.Key))
	call.server.broadcast()
	done(kdp.OverlayHighlightResult{})
}

// OverlayForcePseudo changes one forced state on a live node.
func (call *rpcCall) OverlayForcePseudo(
	p kdp.OverlayForcePseudoParams,
	done func(kdp.OverlayForcePseudoResult),
) {
	target, ok := call.eng.(inspector.PseudoTarget)
	if !ok {
		call.unsupported()

		return
	}
	if p.Key == "" {
		call.fail(protocol.InvalidParams, "node key is required")

		return
	}

	node := target.NodeByKey(p.Key)
	if node == nil {
		call.fail(protocol.InvalidParams, "unknown node key")

		return
	}

	target.SetForcedPseudoState(node, p.State, p.Enabled)
	call.server.broadcast()
	done(kdp.OverlayForcePseudoResult{})
}

// ExtensionsAction forwards plugin-defined JSON without converting numbers.
func (call *rpcCall) ExtensionsAction(
	p kdp.ExtensionsActionParams,
	done func(kdp.ExtensionsActionResult),
) {
	var ext inspector.Extension
	if call.server.insp != nil {
		ext = call.server.insp.GetExtension(p.ID)
	}
	if ext == nil {
		call.fail(protocol.InvalidParams, "extension not found")

		return
	}

	action, ok := ext.(inspector.ActionExtension)
	if !ok {
		call.fail(protocol.UnsupportedPort, "extension does not support actions")

		return
	}

	result, err := action.HandleAction(call.eng, p.Action, p.Params)
	if err != nil {
		call.fail(protocol.InvalidParams, err.Error())

		return
	}

	call.server.runOnEngine(call.server.broadcast)
	done(kdp.ExtensionsActionResult{OK: true, Result: result})
}

// TracingStart begins recording on the current document.
func (call *rpcCall) TracingStart(_ kdp.TracingStartParams, done func(kdp.TracingStartResult)) {
	call.eng.StartProfiling()
	done(kdp.TracingStartResult{Status: "started"})
}

// TracingStop returns a single Chrome Trace array without partial records.
func (call *rpcCall) TracingStop(_ kdp.TracingStopParams, done func(kdp.TracingStopResult)) {
	var trace traceBuffer
	if err := call.eng.WriteProfile(&trace); err != nil {
		call.fail(protocol.InternalError, "failed to write trace: "+err.Error())

		return
	}

	done(kdp.TracingStopResult{Trace: trace.data.Bytes()})
}

// Write bounds recording storage before the final envelope size check.
func (trace *traceBuffer) Write(data []byte) (int, error) {
	if len(data) > kdpws.MaxMessage-trace.data.Len() {
		return 0, errors.New("trace exceeds 16 MiB KDP message limit")
	}

	return trace.data.Write(data)
}
