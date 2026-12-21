package backend

import "github.com/masterkeysrd/kite/core/a11y"

// RawAccessibilityActionEvent reports that assistive technology asked the
// app to act on one node of the tree last published with
// [Window.UpdateAccessibility].
type RawAccessibilityActionEvent struct{ Request a11y.ActionRequest }

func (*RawAccessibilityActionEvent) rawEvent() {}
