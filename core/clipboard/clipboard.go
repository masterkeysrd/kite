package clipboard

import "github.com/masterkeysrd/kite/core/promise"

type Clipboard interface {
	ReadText() *promise.Promise[string]
	WriteText(text string) *promise.Promise[struct{}]

	ListFormats() *promise.Promise[[]string]
	Read(mime string) *promise.Promise[[]byte]
	Write(mime string, data []byte) *promise.Promise[struct{}]
}
