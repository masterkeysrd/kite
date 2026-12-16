package termtest_test

import (
	"os/exec"
	"strings"
	"testing"
)

func TestRuntimeDependencies(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", "-test", ".").CombinedOutput()
	if err != nil {
		t.Fatalf("go list -deps -test: %v\n%s", err, out)
	}
	for line := range strings.Lines(string(out)) {
		dep, _, _ := strings.Cut(strings.TrimSpace(line), " [")
		switch strings.TrimPrefix(dep, "github.com/masterkeysrd/kite/") {
		case "kitex", "kitex/kitextest", "term/ui", "gfx/ui",
			"internal/vdom", "internal/term/vdom", "internal/gfx/vdom":
			t.Errorf("terminal test environment depends on %s", dep)
		}
	}
}
