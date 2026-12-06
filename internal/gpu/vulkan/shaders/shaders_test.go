package shaders

import (
	"bytes"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/internal/gpu/vulkan/shaders/glslc"
)

const spirvMagic = 0x07230203

// checkModule validates the fixed SPIR-V header so a truncated or wrong-endian blob fails
// here rather than inside vkCreateShaderModule.
func checkModule(t *testing.T, name string, module []byte) {
	t.Helper()
	if len(module) < 20 {
		t.Fatalf("%s: %d bytes, shorter than the SPIR-V header", name, len(module))
	}
	if len(module)%4 != 0 {
		t.Errorf("%s: %d bytes is not a whole number of words", name, len(module))
	}
	if got := binary.LittleEndian.Uint32(module); got != spirvMagic {
		t.Fatalf("%s: magic 0x%08x, want 0x%08x", name, got, spirvMagic)
	}
	version := binary.LittleEndian.Uint32(module[4:8])
	if major, minor := version>>16, version>>8&0xff; major > 1 || (major == 1 && minor > 6) {
		t.Errorf("%s: SPIR-V %d.%d is newer than the 1.6 the driver accepts", name, major, minor)
	}
	// Header words: magic, version, generator, bound, schema (reserved, always zero).
	if bound := binary.LittleEndian.Uint32(module[12:16]); bound == 0 {
		t.Errorf("%s: SPIR-V id bound is zero", name)
	}
	if schema := binary.LittleEndian.Uint32(module[16:20]); schema != 0 {
		t.Errorf("%s: reserved schema word is %d, want 0", name, schema)
	}
	// Walk the instruction stream: a module whose instructions do not land exactly on the
	// end of the file is truncated or padded.
	words := len(module) / 4
	i := 5
	for i < words {
		length := int(binary.LittleEndian.Uint32(module[i*4:]) >> 16)
		if length == 0 || i+length > words {
			t.Fatalf("%s: instruction at word %d claims %d words, module has %d", name, i, length, words)
		}
		i += length
	}
	if i != words {
		t.Errorf("%s: instructions end at word %d of %d", name, i, words)
	}
}

func TestEmbeddedModules(t *testing.T) {
	for name, module := range map[string][]byte{"vertex": Vertex, "fragment": Fragment} {
		checkModule(t, name, module)
	}
}

// TestCommittedBinariesMatchSource is the drift guard: with a SPIR-V compiler installed it
// recompiles the sources and requires the committed .spv files to be byte-identical, so an
// edited shader can never ship with a stale binary.
func TestCommittedBinariesMatchSource(t *testing.T) {
	tool, ok := glslc.Find()
	if !ok {
		t.Skip("no SPIR-V compiler installed (glslangValidator, glslang or glslc)")
	}
	recorded, err := os.ReadFile(ToolchainFile)
	if err != nil {
		t.Fatalf("read %s: %v (run: go generate ./internal/gpu/vulkan/shaders)", ToolchainFile, err)
	}
	if got := strings.TrimSpace(string(recorded)); got != tool.Fingerprint() {
		t.Skipf("committed binaries were built by %s, local toolchain is %s; "+
			"byte-for-byte comparison only applies to the same compiler", got, tool.Fingerprint())
	}

	for source, committed := range map[string][]byte{"sdf.vert": Vertex, "sdf.frag": Fragment} {
		fresh, err := tool.Compile(".", source)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(fresh, committed) {
			t.Errorf("%s.spv is stale: %s produced %d bytes, committed %d bytes, first difference at offset %d "+
				"(run: go generate ./internal/gpu/vulkan/shaders)",
				source, tool.Name, len(fresh), len(committed), firstDifference(fresh, committed))
		}
	}
}

// firstDifference reports the byte offset where two modules start to differ, or the length
// of the shorter one when one is a prefix of the other.
func firstDifference(a, b []byte) int {
	for i := range min(len(a), len(b)) {
		if a[i] != b[i] {
			return i
		}
	}
	return min(len(a), len(b))
}

// TestValidateModules runs the official SPIR-V validator over the committed binaries.
func TestValidateModules(t *testing.T) {
	path, err := exec.LookPath("spirv-val")
	if err != nil {
		t.Skip("spirv-val not installed")
	}
	for _, module := range []string{"sdf.vert.spv", "sdf.frag.spv"} {
		out, err := exec.Command(path, filepath.Clean(module)).CombinedOutput()
		if err != nil {
			t.Errorf("spirv-val %s: %v\n%s", module, err, out)
		}
	}
}
