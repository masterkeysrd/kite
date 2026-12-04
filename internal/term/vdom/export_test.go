package vdom

import "github.com/masterkeysrd/kite/core/dom"

func HasSubscriptions(n dom.Node) bool {
	subMutex.Lock()
	defer subMutex.Unlock()
	_, ok := subscriptions[n]
	return ok
}
