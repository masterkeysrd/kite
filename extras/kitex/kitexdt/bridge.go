package kitexdt

import (
	_ "embed"

	"github.com/masterkeysrd/kite/devtools/inspector"
	"github.com/masterkeysrd/kite/engine"
	"github.com/masterkeysrd/kite/extras/kitex"
)

//go:embed plugin.js
var pluginJS []byte

type kitexExtension struct{}

var _ inspector.Extension = (*kitexExtension)(nil)

func (k kitexExtension) Name() string {
	return "kitex"
}

func (k kitexExtension) Title() string {
	return "Components"
}

func (k kitexExtension) GetPayload(eng *engine.Engine) any {
	return kitex.BuildDevToolsSnapshot(eng)
}

func (k kitexExtension) UIScript() []byte {
	return pluginJS
}

// Register registers the kitex devtools extension onto the given inspector.
func Register(insp *inspector.Inspector) {
	if insp != nil {
		insp.RegisterExtension(kitexExtension{})
	}
}
