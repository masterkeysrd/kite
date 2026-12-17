package main

import (
	"testing"

	"github.com/masterkeysrd/kite/term/termtest"
	"github.com/masterkeysrd/kite/term/ui/uitest"
)

func mountKitex(t *testing.T, w, h int) *uitest.Harness {
	t.Helper()
	return uitest.Render(t, AppWithBar(), termtest.Config{Width: w, Height: h})
}

func TestKitexShowcase_AllTabs(t *testing.T) {
	h := mountKitex(t, 100, 42)

	// 1. List/Map tab
	h.ExpectScreen().
		ToContainText("Kitex Reactive Components Showcase").
		ToContainText("[F12] devtools").
		ToContainText("[Ctrl+D] x-ray").
		ToContainText("[Ctrl+Shift+C] pick").
		ToContainText("Kitex VDOM Reconciler Dashboard").
		ToContainText("Item A (Clicks: 0)")

	h.User().Click(h.Screen().GetByID("list-add-btn"))
	h.Flush()
	h.ExpectScreen().ToContainText("Item D (Clicks: 0)")

	h.User().Click(h.Screen().GetByID("list-inc-1"))
	h.Flush()
	h.ExpectScreen().ToContainText("Item A (Clicks: 1)")

	// 2. Hooks tab
	h.KeyPress("2")
	h.Flush()
	h.ExpectScreen().
		ToContainText("Kitex Convenience Hooks Demo").
		ToContainText("Last key: None")

	h.KeyPress("x")
	h.Flush()
	h.ExpectScreen().ToContainText("Last key: x")

	// 3. Context tab
	h.KeyPress("3")
	h.Flush()
	h.ExpectScreen().
		ToContainText("Kitex Context System Demo").
		ToContainText("Default Consumer - Outside Provider (Theme: light)").
		ToContainText("Outer Provider (Providing: dark)").
		ToContainText("Nested Inner Provider (Providing: blue)")

	h.User().Click(h.Screen().GetByID("ctx-toggle-outer"))
	h.Flush()
	h.ExpectScreen().ToContainText("Outer Provider (Providing: blue)")

	// 4. Refs tab
	h.KeyPress("4")
	h.Flush()
	h.ExpectScreen().
		ToContainText("Kitex Ref & Hook Demonstration").
		ToContainText("Ref Clicks (won't update UI directly): 0")

	h.User().Click(h.Screen().GetByID("refs-inc-btn"))
	h.Flush()
	h.ExpectScreen().ToContainText("Ref Clicks (won't update UI directly): 0")

	h.User().Click(h.Screen().GetByID("refs-render-btn"))
	h.Flush()
	h.ExpectScreen().ToContainText("Ref Clicks (won't update UI directly): 1")

	h.User().Click(h.Screen().GetByID("refs-focus-btn"))
	h.Flush()
	if !h.Env.HasFocus(h.GetNodeByID("refs-input")) {
		t.Fatalf("expected refs-input to be focused after clicking Focus Input Field via Ref")
	}

	// Typing '5' inside focused input should NOT switch away from Refs tab.
	h.KeyPress("5")
	h.Flush()
	h.ExpectScreen().ToContainText("Kitex Ref & Hook Demonstration")

	// Switch to Effects tab via clickable tab button.
	h.User().Click(h.Screen().GetByID("tab-effects"))
	h.Flush()
	h.ExpectScreen().
		ToContainText("Kitex Effect Hooks & Lifecycle Demo").
		ToContainText("Elapsed Time:").
		ToContainText("Total Messages Received: 0")

	h.User().Click(h.Screen().GetByID("effects-broadcast-btn"))
	h.Flush()
	h.ExpectScreen().ToContainText("Total Messages Received: 1")

	h.User().Click(h.Screen().GetByID("effects-toggle-sub-btn"))
	h.Flush()
	h.ExpectScreen().ToNotContainText("Total Messages Received:")

	// 6. Reducer tab
	h.KeyPress("6")
	h.Flush()
	h.ExpectScreen().
		ToContainText("Kitex VDOM UseReducer Form Demo").
		ToContainText("Role: Developer")

	h.User().Click(h.Screen().GetByID("reducer-role-Designer"))
	h.Flush()
	h.ExpectScreen().ToContainText("Role: Designer")

	h.User().Click(h.Screen().GetByID("reducer-submit"))
	h.Flush()
	h.ExpectScreen().ToContainText("Form Submitted Successfully!")
}
