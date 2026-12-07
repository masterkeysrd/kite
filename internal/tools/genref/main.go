package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	root := flag.String("root", ".", "repository root directory")
	docs := flag.String("docs", "docs", "docs directory relative to -root (or absolute path)")
	check := flag.Bool("check", false, "verify generated reference blocks are up to date without writing files")
	flag.Parse()

	absRoot, err := filepath.Abs(*root)
	if err != nil {
		fmt.Fprintf(os.Stderr, "genref: resolve root: %v\n", err)
		os.Exit(1)
	}
	docsDir := *docs
	if !filepath.IsAbs(docsDir) {
		docsDir = filepath.Join(absRoot, docsDir)
	}

	res, err := ProcessDocs(absRoot, docsDir, DefaultRegistry(), *check)
	if err != nil {
		fmt.Fprintf(os.Stderr, "genref: %v\n", err)
		os.Exit(1)
	}

	if *check {
		if len(res.ChangedFiles) > 0 {
			fmt.Fprintf(os.Stderr, "genref: %d file(s) out of date (run `go run ./internal/tools/genref`):\n  - %s\n",
				len(res.ChangedFiles), strings.Join(res.ChangedFiles, "\n  - "))
			os.Exit(1)
		}
		fmt.Printf("genref: %d reference block(s) across %d file(s) are up to date.\n", res.BlocksFound, res.FilesScanned)
		return
	}

	if len(res.ChangedFiles) == 0 {
		fmt.Printf("genref: %d reference block(s) across %d file(s) already up to date.\n", res.BlocksFound, res.FilesScanned)
		return
	}
	fmt.Printf("genref: updated %d file(s) (%d block(s)):\n  - %s\n",
		len(res.ChangedFiles), res.BlocksFound, strings.Join(res.ChangedFiles, "\n  - "))
}
