//go:build js && wasm

package webgl

import _ "embed"

//go:embed shaders.vert
var vertexSource string

//go:embed shaders.frag
var fragmentSource string
