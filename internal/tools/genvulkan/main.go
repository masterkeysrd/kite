package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/masterkeysrd/kite/internal/gpu/vulkan/shaders"
	"github.com/masterkeysrd/kite/internal/gpu/vulkan/shaders/glslc"
	"github.com/masterkeysrd/kite/internal/tools/codegen"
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
	check := fs.Bool("check", false, "verify generated files are up to date without writing")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if err := generateABI(*dir, *headers, false, "", *check); err != nil {
		return err
	}
	return generateShaders(filepath.Join(*dir, "shaders"), *check)
}

func runABI(args []string) error {
	fs := flag.NewFlagSet("abi", flag.ExitOnError)
	dir := fs.String("dir", ".", "directory holding vk_abi.go and vk_api.go")
	headers := fs.String("headers", "", "directory containing vulkan_core.h (overrides VK_HEADER_DIR)")
	emitC := fs.Bool("c", false, "print the C layout introspection program to stdout")
	layoutDump := fs.String("layout", "", "path to abi_dump.txt; refreshes vk_abi_layout.go in -dir")
	check := fs.Bool("check", false, "verify generated files are up to date without writing")
	if err := fs.Parse(args); err != nil {
		return err
	}
	return generateABI(*dir, *headers, *emitC, *layoutDump, *check)
}

func generateABI(dir, headerDir string, emitC bool, layoutDump string, check bool) error {
	if headerDir == "" {
		found, ok := abi.FindHeaderDir()
		if !ok {
			if emitC || layoutDump != "" {
				return fmt.Errorf("vulkan headers not found (set VK_HEADER_DIR or pass -headers)")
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

	writeLayoutTest := func() error {
		dump, err := os.ReadFile(layoutDump)
		if err != nil {
			return err
		}
		out, err := h.EmitLayoutTest(string(dump))
		if err != nil {
			return err
		}
		changed, err := codegen.WriteOrCheck([]codegen.Output{
			{Path: filepath.Join(dir, "vk_abi_layout.go"), Content: out},
		}, check)
		if err != nil {
			return err
		}
		if check && len(changed) > 0 {
			return fmt.Errorf("out of date: %s", strings.Join(changed, ", "))
		}
		if len(changed) > 0 {
			fmt.Printf("genvulkan abi: wrote vk_abi_layout.go (%d bytes)\n", len(out))
		} else {
			fmt.Println("genvulkan abi: vk_abi_layout.go up to date")
		}
		return nil
	}

	if layoutDump != "" {
		return writeLayoutTest()
	}

	abiBytes, err := h.EmitGo()
	if err != nil {
		return err
	}
	apiBytes, err := h.EmitAPI()
	if err != nil {
		return err
	}
	changed, err := codegen.WriteOrCheck([]codegen.Output{
		{Path: filepath.Join(dir, "vk_abi.go"), Content: abiBytes},
		{Path: filepath.Join(dir, "vk_api.go"), Content: apiBytes},
	}, check)
	if err != nil {
		return err
	}
	if check && len(changed) > 0 {
		return fmt.Errorf("out of date: %s", strings.Join(changed, ", "))
	}
	if len(changed) == 0 {
		fmt.Printf("genvulkan abi: %s - vk_abi.go and vk_api.go up to date\n", headerDir)
		return nil
	}
	for _, p := range changed {
		fmt.Printf("genvulkan abi: wrote %s\n", filepath.Base(p))
	}
	return nil
}

func runShaders(args []string) error {
	fs := flag.NewFlagSet("shaders", flag.ExitOnError)
	dir := fs.String("dir", ".", "directory holding the shader sources and binaries")
	check := fs.Bool("check", false, "verify compiled shader binaries are up to date without writing")
	if err := fs.Parse(args); err != nil {
		return err
	}
	return generateShaders(*dir, *check)
}

func generateShaders(dir string, check bool) error {
	tool, ok := glslc.Find()
	if !ok {
		fmt.Println("genvulkan shaders: no SPIR-V compiler found (glslangValidator, glslang or glslc); leaving committed binaries untouched")
		return nil
	}
	outputs := make([]codegen.Output, 0, len(shaderSources)+1)
	outputs = append(outputs, codegen.Output{
		Path:    filepath.Join(dir, shaders.ToolchainFile),
		Content: []byte(tool.Fingerprint() + "\n"),
	})
	for _, source := range shaderSources {
		spv, err := tool.Compile(dir, source)
		if err != nil {
			return err
		}
		outputs = append(outputs, codegen.Output{
			Path:    filepath.Join(dir, source+".spv"),
			Content: spv,
		})
	}
	changed, err := codegen.WriteOrCheck(outputs, check)
	if err != nil {
		return err
	}
	if check && len(changed) > 0 {
		return fmt.Errorf("out of date: %s", strings.Join(changed, ", "))
	}
	if len(changed) == 0 {
		fmt.Println("genvulkan shaders:", tool.Fingerprint(), "- binaries up to date")
		return nil
	}
	for _, p := range changed {
		fmt.Printf("genvulkan shaders: wrote %s\n", filepath.Base(p))
	}
	return nil
}
