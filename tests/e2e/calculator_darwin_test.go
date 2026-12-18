//go:build e2e

package e2e

import (
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/x/osdrive"
)

// calculatorBundle identifies the system Calculator. Launch constraints stop
// system apps from starting outside launchd, so tests open it with open(1).
const calculatorBundle = "com.apple.calculator"

// calculatorPIDs lists Calculator processes already running so the test
// drives, and later kills, only the instance it launched.
func calculatorPIDs(t *testing.T) map[int]bool {
	t.Helper()
	list, err := osdrive.Windows(osdrive.WindowOptions{IncludeAll: true})
	check(t, err)

	pids := map[int]bool{}
	for _, w := range list {
		if w.Owner.BundleID == calculatorBundle {
			pids[w.Owner.PID] = true
		}
	}

	return pids
}

func TestCalculatorAccessibility(t *testing.T) {
	p := osdrive.Check()
	if !p.Accessibility || !p.ScreenRecording || !p.Unlocked {
		t.Skipf("desktop: %+v", p)
	}
	running := calculatorPIDs(t)
	launch := exec.CommandContext(t.Context(), "/usr/bin/open", "-n", "-a", "Calculator")
	check(t, launch.Run())

	var w osdrive.Window
	eventually(t, "Calculator window", func() bool {
		list, err := osdrive.Windows(osdrive.WindowOptions{})
		check(t, err)
		for _, candidate := range list {
			if candidate.Owner.BundleID == calculatorBundle && !running[candidate.Owner.PID] {
				w = candidate

				return true
			}
		}

		return false
	})
	t.Cleanup(func() {
		if proc, err := os.FindProcess(w.Owner.PID); err == nil {
			_ = proc.Kill()
		}
	})
	w = settledWindow(t, w)
	eventually(t, "Calculator accessibility window", func() bool {
		err := w.Focus()
		if errors.Is(err, osdrive.ErrNotFound) {
			return false
		}
		check(t, err)

		return true
	})
	session := guarded(t, w)
	check(t, session.Key(osdrive.Key{Code: osdrive.Escape}, osdrive.Press))
	tree, ref := calculatorNode(t, w, func(n *osdrive.Node) bool {
		return n.Role == "button" && digit(n, "7")
	})
	button, ok := tree.Find(ref)
	if !ok || button == nil || button.Bounds.Size.Width <= 0 || button.Bounds.Size.Height <= 0 {
		t.Fatalf("missing 7 button: %q", ref)
	}

	calculatorDisplay(t, w, "0")
	check(t, session.Mouse(osdrive.MouseEvent{Position: button.Center()}))
	calculatorDisplay(t, w, "7")
}

func calculatorDisplay(t *testing.T, w osdrive.Window, value string) {
	t.Helper()
	calculatorNode(t, w, func(n *osdrive.Node) bool {
		text := n.Role == "statictext" || n.Role == "textfield" || n.Role == "textarea"

		return text && digit(n, value)
	})
}

func digit(n *osdrive.Node, value string) bool {
	for _, s := range []string{n.Title, n.Description, n.Value} {
		if strings.TrimSpace(s) == value {
			return true
		}
	}

	return false
}

func calculatorNode(
	t *testing.T,
	w osdrive.Window,
	match func(*osdrive.Node) bool,
) (*osdrive.Tree, string) {
	t.Helper()
	var tree *osdrive.Tree
	var ref string
	eventually(t, "Calculator accessibility element", func() bool {
		snapshot, err := w.Read(osdrive.ReadOptions{})
		if errors.Is(err, osdrive.ErrNotFound) {
			return false
		}
		check(t, err)
		tree = snapshot
		ref = findRef(tree.Root, match)

		return ref != ""
	})

	return tree, ref
}

func findRef(n *osdrive.Node, match func(*osdrive.Node) bool) string {
	if n == nil {
		return ""
	}
	if match(n) {
		return n.Ref
	}

	for _, child := range n.Children {
		if ref := findRef(child, match); ref != "" {
			return ref
		}
	}

	return ""
}
