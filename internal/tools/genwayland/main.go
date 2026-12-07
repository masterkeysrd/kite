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
	pkgName  string
	specFile string
	outFile  string
	buildTag string
	hint     string
	check    bool
}

func main() {
	var cfg config
	flag.StringVar(&cfg.pkgDir, "pkg", ".", "target Wayland package directory")
	flag.StringVar(&cfg.pkgName, "pkgname", "wayland", "Go package name for generated file")
	flag.StringVar(&cfg.specFile, "spec", "protocols.xml", "input Wayland XML file inside -pkg")
	flag.StringVar(&cfg.outFile, "out", "protocol_gen_linux.go", "output filename inside -pkg")
	flag.StringVar(&cfg.buildTag, "build", "linux && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)", "//go:build tag for generated file")
	flag.StringVar(&cfg.hint, "hint", "", "optional go generate hint shown in header")
	flag.BoolVar(&cfg.check, "check", false, "verify generated file is up to date without writing")
	flag.Parse()

	changed, err := run(cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "genwayland: %v\n", err)
		os.Exit(1)
	}
	if cfg.check && len(changed) > 0 {
		fmt.Fprintf(os.Stderr, "genwayland: %d file(s) out of date:\n  - %s\n", len(changed), strings.Join(changed, "\n  - "))
		os.Exit(1)
	}
}

func run(cfg config) ([]string, error) {
	ifaces, err := parseProtocolXML(cfg.pkgDir, cfg.specFile)
	if err != nil {
		return nil, err
	}
	hint := cfg.hint
	if hint == "" {
		hint = "internal/tools/genwayland"
	}
	outBytes, err := renderWayland(cfg.pkgName, ifaces, cfg.buildTag, hint)
	if err != nil {
		return nil, err
	}
	outPath := filepath.Join(cfg.pkgDir, cfg.outFile)
	return codegen.WriteOrCheck([]codegen.Output{{Path: outPath, Content: outBytes}}, cfg.check)
}
