package kitexdt

import (
	_ "embed"

	"github.com/masterkeysrd/kite/devtools/inspector"

	"github.com/masterkeysrd/kite/kitex"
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

func (k kitexExtension) GetPayload(eng inspector.Target) any {
	var lookup func(any) (string, any)
	if source, ok := eng.(interface {
		InspectionLookup() func(any) (string, any)
	}); ok {
		lookup = source.InspectionLookup()
	}
	return kitex.BuildDevToolsSnapshot(lookup)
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
