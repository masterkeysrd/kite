package protocol

// Version identifies compatible bindings.
const Version = "0.1"

const (
	// ParseError indicates malformed JSON.
	ParseError = -32700
	// InvalidRequest indicates an invalid request envelope.
	InvalidRequest = -32600
	// UnknownMethod indicates an unrecognized command.
	UnknownMethod = -32601
	// InvalidParams indicates invalid command arguments.
	InvalidParams = -32602
	// InternalError indicates a server-side failure.
	InternalError = -32603
	// NotResponding indicates that the inspection deadline expired.
	NotResponding = -32000
	// TargetGone indicates that the target stopped during a request.
	TargetGone = -32001
	// UnsupportedPort indicates a missing target capability.
	UnsupportedPort = -32002
	// StaleNode indicates that a handle no longer resolves.
	StaleNode = -32003
)

// Errors lists wire errors and their meanings for discovery and documentation.
func Errors() map[int]string {
	return map[int]string{
		ParseError:      "parse error",
		InvalidRequest:  "invalid request",
		UnknownMethod:   "unknown method",
		InvalidParams:   "invalid parameters",
		InternalError:   "internal error",
		NotResponding:   "not responding",
		TargetGone:      "target gone",
		UnsupportedPort: "unsupported",
		StaleNode:       "stale node",
	}
}

// Definition describes a domain, record, command or notification.
type Definition struct {
	Name         string       `json:"name"`
	Description  string       `json:"description"`
	Experimental bool         `json:"experimental"`
	Deprecated   bool         `json:"deprecated"`
	Ports        []string     `json:"ports,omitempty"`
	Fields       string       `json:"fields,omitempty"`
	Params       string       `json:"params,omitempty"`
	Result       string       `json:"result,omitempty"`
	Commands     []Definition `json:"commands,omitempty"`
	Events       []Definition `json:"events,omitempty"`
}

func record(name, description, fields string) Definition {
	return Definition{Name: name, Description: description, Fields: fields}
}

// command defaults to both ports. GFX-only commands narrow Ports explicitly.
func command(name, description, params, result string) Definition {
	return Definition{
		Name:        name,
		Description: description,
		Params:      params,
		Result:      result,
		Ports:       []string{"gfx", "term"},
	}
}

// Types lists shared records. Fields are space-separated name:type pairs.
func Types() []Definition {
	return []Definition{
		record("Version", "Listener metadata.", "protocolVersion:string kite:string port:string"),
		record("Target", "Window, panel, popup or terminal.",
			"id:string type:string title:string url:string"),
		record("Point", "Logical coordinates.", "x:float32 y:float32"),
		record("Size", "Logical extent.", "width:float32 height:float32"),
		record("Rect", "Logical points or cells.", "origin:Point size:Size"),
		record("States", "Interaction state.", "focused:bool disabled:bool"),
		record("Clause", "UTF-8 byte range and numeric Kite clause kind.",
			"start:int end:int kind:uint8"),
		record("Marked", "Provisional display text and UTF-8 byte offsets.",
			"text:string start:int end:int targets:[][2]int caretHidden:bool"),
		record("Text", "Committed value and UTF-8 byte offsets.",
			"value:string selection:[2]int caret:int preedit:*Marked"),
	}
}

// Domains defines commands and server notifications in wire order.
func Domains() []Definition {
	composition := command(
		"setComposition",
		"Start, update or end an IME session (lowercase phase).",
		"phase:string preedit:string cursor:int clauses:[]Clause commit:string",
		"",
	)
	composition.Ports = []string{"gfx"}

	window := command(
		"get",
		"Read surface facts; screenOrigin is null without screen mapping.",
		"",
		"size:Size scale:float32 focused:bool caps:uint64 screenOrigin:*Point",
	)
	window.Ports = []string{"gfx"}

	grid := command("setGrid", "Set grid spacing or zero to hide.", "step:float32", "")
	grid.Ports = []string{"gfx"}

	return []Definition{
		{
			Name:        "DOM",
			Description: "Inspect public elements.",
			Commands: []Definition{
				command(
					"query",
					"Match a domtest selector in document order.",
					"q:string",
					"nodes:[]uint64",
				),
				command(
					"describe",
					"Read attributes, states and nullable text control data.",
					"node:uint64",
					"role:string name:string id:string tag:string "+
						"attributes:map[string]string states:States text:*Text",
				),
				command(
					"getBoxModel",
					"Read bounds; screen is null without mapping.",
					"node:uint64",
					"window:Rect screen:*Rect",
				),
			},
		},
		{
			Name:        "Input",
			Description: "Inject raw input via the synthesizer.",
			Commands: []Definition{
				command(
					"dispatchKeyEvent",
					"Send down or up with a key name and Kite modifier mask.",
					"type:string key:string text:string modifiers:uint16",
					"",
				),
				command(
					"dispatchMouseEvent",
					"Send down, up, move, wheel or click in window units.",
					"type:string x:float32 y:float32 button:string clickCount:int "+
						"deltaX:float32 deltaY:float32",
					"",
				),
				command(
					"insertText",
					"Type text into the focused control; never a paste.",
					"text:string",
					"",
				),
				composition,
			},
		},
		{
			Name:        "Document",
			Description: "Inspect the current document.",
			Ports:       []string{"gfx", "term"},
			Commands: []Definition{
				command(
					"waitIdle",
					"Wait for an idle loop and a new committed frame (kept or "+
						"submitted), not on-screen presentation. Default and maximum: 1000 ms.",
					"timeoutMs:int",
					"idle:bool",
				),
				command(
					"captureScreenshot",
					"Capture a node or the viewport (node omitted or zero). "+
						"Returns base64 PNG with GFX capture support, or plain terminal text.",
					"node:uint64",
					"format:string data:string",
				),
			},
		},
		{
			Name:        "Window",
			Description: "Inspect a GFX window, panel or popup.",
			Ports:       []string{"gfx"},
			Commands:    []Definition{window},
		},
		{
			Name:        "Overlay",
			Description: "Control visual inspection on the target.",
			Commands: []Definition{
				command("setXRay", "Toggle box outlines.", "enabled:bool", ""),
				grid,
				command("setPicker", "Toggle click-to-inspect.", "active:bool", ""),
				command(
					"highlight",
					"Highlight a key or clear with an empty key.",
					"key:string",
					"",
				),
				command(
					"forcePseudo",
					"Force or release one pseudo-state.",
					"key:string state:string enabled:bool",
					"",
				),
			},
		},
		{
			Name:        "Tracing",
			Description: "Record Chrome Trace events.",
			Commands: []Definition{
				command("start", "Begin recording.", "", "status:string"),
				command("stop", "Return the recorded array.", "", "trace:json.RawMessage"),
			},
		},
		{
			Name:        "Extensions",
			Description: "Interact with registered mini-plugins.",
			Commands: []Definition{
				command(
					"action",
					"Run an action with plugin-defined JSON parameters.",
					"id:string action:string params:json.RawMessage",
					"ok:bool result:any",
				),
			},
		},
		{
			Name:        "Inspector",
			Description: "Subscribe to dashboard state on this connection.",
			Commands: []Definition{
				command("enable", "Replay the latest snapshot and follow changes.", "", ""),
				command("disable", "Stop snapshot delivery.", "", ""),
			},
			Events: []Definition{
				command(
					"snapshot",
					"Inspector payload or status only.",
					"status:string debugXRay:bool hasOverlay:bool hasHighlight:bool "+
						"hasGrid:bool hasPseudo:bool debugGrid:float32 pickerActive:bool "+
						"highlightedKey:string selectedKey:string selectionSeq:uint64 "+
						"dom:json.RawMessage overlays:json.RawMessage fragments:json.RawMessage "+
						"overlayFragments:json.RawMessage extensions:json.RawMessage",
					"",
				),
			},
		},
		{
			Name:        "Events",
			Description: "Observe dispatch on this connection.",
			Commands: []Definition{
				command("enable", "Replace the capture filter.", "types:[]string", ""),
				command("disable", "Stop notifications.", "", ""),
			},
			Events: []Definition{
				command(
					"dispatched",
					"A captured event in sequence order; target zero means document.",
					"seq:uint64 type:string target:uint64 payload:map[string]any",
					"",
				),
			},
		},
	}
}
