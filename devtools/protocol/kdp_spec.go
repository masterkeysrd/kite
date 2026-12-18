package protocol

// Version identifies compatible bindings.
const Version = "0.1"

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
