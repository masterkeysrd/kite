package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/masterkeysrd/kite/internal/tools/codegen"
)

type config struct {
	pkgDir   string
	specFile string
	outFile  string
	buildTag string
	hint     string
	check    bool
}

func main() {
	var cfg config
	flag.StringVar(&cfg.pkgDir, "pkg", ".", "target package directory")
	flag.StringVar(&cfg.specFile, "spec", "cabi_spec.go", "input spec file inside -pkg")
	flag.StringVar(&cfg.outFile, "out", "cabi_gen.go", "output filename inside -pkg")
	flag.StringVar(&cfg.buildTag, "build", "", "optional //go:build tag for generated file")
	flag.StringVar(&cfg.hint, "hint", "", "optional go generate hint shown in header")
	flag.BoolVar(&cfg.check, "check", false, "verify generated file is up to date without writing")
	flag.Parse()

	changed, err := run(cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "gencabi: %v\n", err)
		os.Exit(1)
	}
	if cfg.check && len(changed) > 0 {
		fmt.Fprintf(os.Stderr, "gencabi: %d file(s) out of date:\n  - %s\n", len(changed), strings.Join(changed, "\n  - "))
		os.Exit(1)
	}
}

func run(cfg config) ([]string, error) {
	spec, err := parseSpecFile(cfg.pkgDir, cfg.specFile)
	if err != nil {
		return nil, err
	}
	selected := spec.Libs[:0]
	for _, lib := range spec.Libs {
		if lib.Build == "" || lib.Build == cfg.buildTag {
			selected = append(selected, lib)
		}
	}
	if len(selected) == 0 {
		return nil, fmt.Errorf("no library matches -build %q", cfg.buildTag)
	}
	spec.Libs = selected

	hint := cfg.hint
	if hint == "" {
		hint = "internal/tools/gencabi"
	}
	outBytes, err := renderCABI(spec, cfg.buildTag, hint)
	if err != nil {
		return nil, err
	}
	outPath := filepath.Join(cfg.pkgDir, cfg.outFile)
	return codegen.WriteOrCheck([]codegen.Output{{Path: outPath, Content: outBytes}}, cfg.check)
}
