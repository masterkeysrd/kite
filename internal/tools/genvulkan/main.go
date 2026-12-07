package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/masterkeysrd/kite/internal/gpu/vulkan/shaders"
	"github.com/masterkeysrd/kite/internal/gpu/vulkan/shaders/glslc"
	"github.com/masterkeysrd/kite/internal/tools/genvulkan/abi"
)

var shaderSources = []string{"sdf.vert", "sdf.frag"}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "abi":
		err = runABI(os.Args[2:])
	case "shaders":
		err = runShaders(os.Args[2:])
	case "all":
		err = runAll(os.Args[2:])
	case "-h", "-help", "--help", "help":
		usage()
		return
	default:
		fmt.Fprintf(os.Stderr, "genvulkan: unknown subcommand %q\n", os.Args[1])
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "genvulkan:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: genvulkan <abi|shaders|all> [flags]")
}

func runAll(args []string) error {
	fs := flag.NewFlagSet("all", flag.ExitOnError)
	dir := fs.String("dir", ".", "path to internal/gpu/vulkan")
	headers := fs.String("headers", "", "directory containing vulkan_core.h (overrides VK_HEADER_DIR)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if err := generateABI(*dir, *headers, false, ""); err != nil {
		return err
	}
	return generateShaders(filepath.Join(*dir, "shaders"))
}

func runABI(args []string) error {
	fs := flag.NewFlagSet("abi", flag.ExitOnError)
	dir := fs.String("dir", ".", "directory holding vk_abi.go and vk_api.go")
	headers := fs.String("headers", "", "directory containing vulkan_core.h (overrides VK_HEADER_DIR)")
	emitC := fs.Bool("c", false, "print the C layout introspection program to stdout")
	layoutDump := fs.String("layout", "", "path to abi_dump.txt; refreshes vk_abi_layout.go in -dir")
	if err := fs.Parse(args); err != nil {
		return err
	}
	return generateABI(*dir, *headers, *emitC, *layoutDump)
}

func generateABI(dir, headerDir string, emitC bool, layoutDump string) error {
	if headerDir == "" {
		found, ok := abi.FindHeaderDir()
		if !ok {
			if emitC || layoutDump != "" {
				return fmt.Errorf("Vulkan headers not found (set VK_HEADER_DIR or pass -headers)")
			}
			fmt.Println("genvulkan abi: Vulkan headers absent; leaving committed vk_abi.go and vk_api.go untouched")
			return nil
		}
		headerDir = found
	}
	h, err := abi.Load(headerDir)
	if err != nil {
		return err
	}
	if emitC {
		src, err := h.EmitC()
		if err != nil {
			return err
		}
		_, err = os.Stdout.Write(src)
		return err
	}
	if layoutDump != "" {
		dump, err := os.ReadFile(layoutDump)
		if err != nil {
			return err
		}
		out, err := h.EmitLayoutTest(string(dump))
		if err != nil {
			return err
		}
		wrote, err := writeIfChanged(filepath.Join(dir, "vk_abi_layout.go"), out)
		if err != nil {
			return err
		}
		if wrote {
			fmt.Printf("genvulkan abi: wrote vk_abi_layout.go (%d bytes)\n", len(out))
		} else {
			fmt.Println("genvulkan abi: vk_abi_layout.go up to date")
		}
		return nil
	}

	abiBytes, err := h.EmitGo()
	if err != nil {
		return err
	}
	apiBytes, err := h.EmitAPI()
	if err != nil {
		return err
	}
	changed := false
	for _, f := range []struct {
		name string
		data []byte
	}{
		{"vk_abi.go", abiBytes},
		{"vk_api.go", apiBytes},
	} {
		wrote, err := writeIfChanged(filepath.Join(dir, f.name), f.data)
		if err != nil {
			return err
		}
		if wrote {
			fmt.Printf("genvulkan abi: wrote %s (%d bytes)\n", f.name, len(f.data))
			changed = true
		}
	}
	if !changed {
		fmt.Printf("genvulkan abi: %s - vk_abi.go and vk_api.go up to date\n", headerDir)
	}
	return nil
}

func runShaders(args []string) error {
	fs := flag.NewFlagSet("shaders", flag.ExitOnError)
	dir := fs.String("dir", ".", "directory holding the shader sources and binaries")
	if err := fs.Parse(args); err != nil {
		return err
	}
	return generateShaders(*dir)
}

func generateShaders(dir string) error {
	tool, ok := glslc.Find()
	if !ok {
		fmt.Println("genvulkan shaders: no SPIR-V compiler found (glslangValidator, glslang or glslc); leaving committed binaries untouched")
		return nil
	}
	toolchain := []byte(tool.Fingerprint() + "\n")
	if _, err := writeIfChanged(filepath.Join(dir, shaders.ToolchainFile), toolchain); err != nil {
		return err
	}
	changed := false
	for _, source := range shaderSources {
		spv, err := tool.Compile(dir, source)
		if err != nil {
			return err
		}
		wrote, err := writeIfChanged(filepath.Join(dir, source+".spv"), spv)
		if err != nil {
			return err
		}
		if wrote {
			fmt.Printf("genvulkan shaders: wrote %s.spv (%d bytes)\n", source, len(spv))
			changed = true
		}
	}
	if !changed {
		fmt.Println("genvulkan shaders:", tool.Fingerprint(), "- binaries up to date")
	}
	return nil
}

func writeIfChanged(path string, data []byte) (bool, error) {
	existing, err := os.ReadFile(path)
	if err == nil && bytes.Equal(existing, data) {
		return false, nil
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return false, err
	}
	return true, nil
}
