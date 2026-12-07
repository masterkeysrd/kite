// Package glslc locates a SPIR-V compiler and compiles the scene shaders with the exact
// flags the driver expects. It is used by both the generator in internal/tools/genvulkan and the drift test,
// so the two can never disagree about how the committed binaries were produced.
package glslc

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Stage identifies a shader stage by its source extension.
type Stage string

const (
	Vertex   Stage = "vert"
	Fragment Stage = "frag"
)

// TargetEnv is the Vulkan environment the shaders are compiled against. Vulkan 1.1 is the
// minimum the driver requires, so nothing newer than that leaks into the binaries.
const TargetEnv = "vulkan1.1"

// Tool is a discovered SPIR-V compiler and the one-line version it reports.
type Tool struct {
	Path    string
	Name    string
	Version string
}

// Fingerprint names the toolchain that produced the committed binaries. The drift test only
// compares bytes when this matches, because different glslang releases legitimately emit
// different (equally valid) SPIR-V for the same source.
func (t Tool) Fingerprint() string {
	return fmt.Sprintf("%s %s target-env=%s optimize=size", t.Name, t.Version, TargetEnv)
}

var candidates = []struct {
	name string
	// args builds the compile invocation: input, output.
	args func(input, output string) []string
}{
	{"glslangValidator", func(in, out string) []string {
		return []string{"-V", "--target-env", TargetEnv, "-Os", "-o", out, in}
	}},
	{"glslang", func(in, out string) []string {
		return []string{"-V", "--target-env", TargetEnv, "-Os", "-o", out, in}
	}},
	{"glslc", func(in, out string) []string {
		return []string{"-x", "glsl", "--target-env=" + TargetEnv, "-Os", "-o", out, in}
	}},
}

// Find returns the first installed compiler, or false when the SDK is absent.
func Find() (Tool, bool) {
	for _, candidate := range candidates {
		path, err := exec.LookPath(candidate.name)
		if err != nil {
			continue
		}
		return Tool{Path: path, Name: candidate.name, Version: version(path, candidate.name)}, true
	}
	return Tool{}, false
}

func version(path, name string) string {
	var out []byte
	var err error
	switch name {
	case "glslc":
		out, err = exec.Command(path, "--version").CombinedOutput()
	default:
		out, err = exec.Command(path, "--version").CombinedOutput()
	}
	if err != nil {
		return "unknown"
	}
	for _, line := range strings.Split(string(out), "\n") {
		if name == "glslc" && strings.HasPrefix(line, "glslc ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "glslc "))
		}
		if strings.HasPrefix(line, "Glslang Version:") {
			return strings.TrimSpace(strings.TrimPrefix(line, "Glslang Version:"))
		}
	}
	return "unknown"
}

// Compile builds one shader source into SPIR-V bytes.
func (t Tool) Compile(dir, source string) ([]byte, error) {
	var build func(input, output string) []string
	for _, candidate := range candidates {
		if candidate.name == t.Name {
			build = candidate.args
			break
		}
	}
	if build == nil {
		return nil, fmt.Errorf("glslc: no flags known for %s", t.Name)
	}

	tmp, err := os.MkdirTemp("", "kite-spirv")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)

	output := filepath.Join(tmp, source+".spv")
	cmd := exec.Command(t.Path, build(source, output)...)
	cmd.Dir = dir
	if combined, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("glslc: %s %s: %v\n%s", t.Name, source, err, combined)
	}
	spv, err := os.ReadFile(output)
	if err != nil {
		return nil, fmt.Errorf("glslc: read %s: %w", source, err)
	}
	if len(spv) < 20 {
		return nil, errors.New("glslc: " + source + " produced a truncated module")
	}
	return spv, nil
}
