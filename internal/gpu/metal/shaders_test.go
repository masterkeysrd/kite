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
	requireMetalCompiler(t)
	tmp := t.TempDir()
	cmd := exec.Command("xcrun", "-sdk", "macosx", "metal",
		"-c", "shaders.metal",
		"-o", filepath.Join(tmp, "shaders.air"),
		"-fmodules-cache-path="+filepath.Join(tmp, "modules"),
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("compile shaders.metal: %v\n%s", err, out)
	}
}

// requireMetalCompiler skips unless the offline Metal compiler can run. Xcode
// ships a metal stub even without the separately downloaded Metal Toolchain
// component, so finding the tool is not enough: it has to execute. The
// runtime compiles shaders with NewLibraryWithSource and never needs it.
func requireMetalCompiler(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "darwin" {
		t.Skip("requires the macOS Metal compiler")
	}
	out, err := exec.Command("xcrun", "-sdk", "macosx", "metal", "--version").CombinedOutput()
	if err != nil {
		t.Skipf("Metal compiler cannot run (install it with "+
			"`xcodebuild -downloadComponent MetalToolchain`): %v\n%s", err, out)
	}
}
