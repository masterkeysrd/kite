package vdom

import (
	"github.com/masterkeysrd/kite/core/dom"
)

type Tag[P any] struct {
	Name   string
	Create func(dom.Document, *P) dom.Node
	Apply  func(dom.Node, *P, *P)
}

func newTag[P any](name string, create func(dom.Document, *P) dom.Node, apply func(dom.Node, *P, *P)) Tag[P] {
	return Tag[P]{name, create, apply}
}
