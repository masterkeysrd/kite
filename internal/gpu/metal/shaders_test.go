package metal

import (
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func TestShaderSource(t *testing.T) {
	if shaderSource == "" {
		t.Fatal("embedded shader source is empty")
	}
}

func TestCompileShaders(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("requires the macOS Metal compiler")
	}
	if out, err := exec.Command("xcrun", "-sdk", "macosx", "--find", "metal").CombinedOutput(); err != nil {
		t.Skipf("Metal compiler unavailable: %v\n%s", err, out)
	}
	tmp := t.TempDir()
	cmd := exec.Command("xcrun", "-sdk", "macosx", "metal", "-c", "shaders.metal", "-o", filepath.Join(tmp, "shaders.air"), "-fmodules-cache-path="+filepath.Join(tmp, "modules"))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("compile shaders.metal: %v\n%s", err, out)
	}
}
