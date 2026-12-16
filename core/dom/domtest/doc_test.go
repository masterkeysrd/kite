package domtest_test

import (
	"os/exec"
	"strings"
	"testing"
)

func TestCoreDependencies(t *testing.T) {
	const imports = `{{range .Imports}}{{println .}}{{end}}`
	out, err := exec.Command("go", "list", "-test", "-f", imports, ".").CombinedOutput()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, out)
	}
	for dep := range strings.Lines(string(out)) {
		dep, _, _ = strings.Cut(strings.TrimSpace(dep), " [")
		first, _, _ := strings.Cut(dep, "/")
		core := strings.HasPrefix(dep, "github.com/masterkeysrd/kite/core/")
		if strings.Contains(first, ".") && !core {
			t.Errorf("domtest imports %s", dep)
		}
	}
}
