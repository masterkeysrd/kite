package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/masterkeysrd/kite/internal/tools/codegen"
)

const (
	markerStartPrefix = "<!-- genref:start "
	markerSuffix      = "-->"
	markerEndExact    = "<!-- genref:end -->"
)

// PatchResult reports the outcome of running genref across a docs tree.
type PatchResult struct {
	FilesScanned int
	BlocksFound  int
	ChangedFiles []string
}

// ProcessDocs walks docsDir under repoRoot, evaluates every <!-- genref:start ... -->
// directive, and either writes updated files (check == false) or reports stale files
// without modifying disk (check == true).
func ProcessDocs(repoRoot, docsDir string, reg *Registry, check bool) (PatchResult, error) {
	loader := NewPackageLoader(repoRoot)
	var files []string

	err := filepath.WalkDir(docsDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(path))
		if ext == ".md" || ext == ".mdx" {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		return PatchResult{}, fmt.Errorf("walk docs dir %q: %w", docsDir, err)
	}
	sort.Strings(files)

	result := PatchResult{FilesScanned: len(files)}
	var outputs []codegen.Output
	for _, path := range files {
		raw, err := os.ReadFile(path)
		if err != nil {
			return result, fmt.Errorf("read %s: %w", path, err)
		}
		original := string(raw)
		patched, blocks, err := PatchContent(path, original, repoRoot, reg, loader)
		if err != nil {
			return result, err
		}
		result.BlocksFound += blocks
		if patched != original {
			outputs = append(outputs, codegen.Output{
				Path:    path,
				Content: []byte(patched),
			})
		}
	}

	changed, err := codegen.WriteOrCheck(outputs, check)
	for _, path := range changed {
		rel, relErr := filepath.Rel(repoRoot, path)
		if relErr != nil {
			rel = path
		}
		result.ChangedFiles = append(result.ChangedFiles, filepath.ToSlash(rel))
	}
	if err != nil {
		return result, err
	}
	return result, nil
}

// PatchContent evaluates all genref markers inside content and returns the patched document
// along with the number of blocks expanded.
func PatchContent(docPath, content, repoRoot string, reg *Registry, loader *PackageLoader) (string, int, error) {
	hasTrailingNewline := strings.HasSuffix(content, "\n")
	lines := strings.Split(strings.TrimSuffix(content, "\n"), "\n")
	if content == "" {
		return "", 0, nil
	}

	var out []string
	var fenceChar byte
	var fenceLen int
	inBlock := false
	blockStartLine := 0
	var activeKind string
	var activeArgs map[string]string
	blocks := 0

	for i, line := range lines {
		lineNum := i + 1
		trimmed := strings.TrimSpace(line)

		if !inBlock && trimmed == markerEndExact && fenceLen == 0 {
			err := fmt.Errorf(
				"%s:%d: unexpected %s without matching start marker",
				docPath,
				lineNum,
				markerEndExact,
			)

			return "", blocks, err
		}

		if !inBlock {
			if nextChar, nextLen, toggled := updateFence(trimmed, fenceChar, fenceLen); toggled {
				fenceChar, fenceLen = nextChar, nextLen
				out = append(out, line)
				continue
			}
			if fenceLen > 0 {
				out = append(out, line)
				continue
			}

			if strings.HasPrefix(trimmed, markerStartPrefix) && strings.HasSuffix(trimmed, markerSuffix) {
				kind, args, err := parseStartDirective(trimmed)
				if err != nil {
					return "", blocks, fmt.Errorf("%s:%d: %w", docPath, lineNum, err)
				}
				inBlock = true
				blockStartLine = lineNum
				activeKind = kind
				activeArgs = args
				out = append(out, line)
				continue
			}
			out = append(out, line)
			continue
		}

		// Inside an active genref block: ignore old body until matching end marker.
		if strings.HasPrefix(trimmed, markerStartPrefix) && strings.HasSuffix(trimmed, markerSuffix) {
			return "", blocks, fmt.Errorf("%s:%d: nested genref:start inside block opened at line %d", docPath, lineNum, blockStartLine)
		}
		if trimmed == markerEndExact {
			gen, ok := reg.Get(activeKind)
			if !ok {
				return "", blocks, fmt.Errorf("%s:%d: unknown genref kind %q (available: %s)", docPath, blockStartLine, activeKind, strings.Join(reg.Names(), ", "))
			}
			rendered, err := gen.Render(Request{
				RepoRoot: repoRoot,
				DocPath:  docPath,
				Kind:     activeKind,
				Args:     activeArgs,
				Packages: loader,
			})
			if err != nil {
				return "", blocks, fmt.Errorf("%s:%d (%s): %w", docPath, blockStartLine, activeKind, err)
			}
			rendered = strings.TrimRight(rendered, "\n")
			if rendered != "" {
				out = append(out, rendered)
			}
			out = append(out, line)
			inBlock = false
			blocks++
		}
	}

	if inBlock {
		return "", blocks, fmt.Errorf("%s:%d: unclosed genref:start %q (missing %s)", docPath, blockStartLine, activeKind, markerEndExact)
	}

	joined := strings.Join(out, "\n")
	if hasTrailingNewline {
		joined += "\n"
	}
	return joined, blocks, nil
}

func updateFence(trimmed string, curChar byte, curLen int) (byte, int, bool) {
	if len(trimmed) < 3 {
		return curChar, curLen, false
	}
	ch := trimmed[0]
	if ch != '`' && ch != '~' {
		return curChar, curLen, false
	}
	n := 0
	for n < len(trimmed) && trimmed[n] == ch {
		n++
	}
	if n < 3 {
		return curChar, curLen, false
	}
	if curLen == 0 {
		return ch, n, true
	}
	if ch == curChar && n >= curLen && strings.TrimSpace(trimmed[n:]) == "" {
		return 0, 0, true
	}
	return curChar, curLen, false
}

// parseStartDirective parses `<!-- genref:start <kind> key=value key="quoted" -->`.
func parseStartDirective(trimmed string) (string, map[string]string, error) {
	body := strings.TrimPrefix(trimmed, markerStartPrefix)
	body = strings.TrimSuffix(body, markerSuffix)
	body = strings.TrimSpace(body)
	if body == "" {
		return "", nil, fmt.Errorf("empty genref:start directive")
	}

	tokens, err := splitDirectiveTokens(body)
	if err != nil {
		return "", nil, err
	}
	if len(tokens) == 0 {
		return "", nil, fmt.Errorf("missing generator kind in genref:start directive")
	}
	kind := tokens[0]
	if strings.Contains(kind, "=") {
		return "", nil, fmt.Errorf("expected generator kind before attributes, got %q", kind)
	}
	args := make(map[string]string, len(tokens)-1)
	for _, tok := range tokens[1:] {
		k, v, ok := strings.Cut(tok, "=")
		if !ok || k == "" {
			return "", nil, fmt.Errorf("invalid attribute %q (expected key=value)", tok)
		}
		if _, dup := args[k]; dup {
			return "", nil, fmt.Errorf("duplicate attribute %q", k)
		}
		args[k] = v
	}
	return kind, args, nil
}

func splitDirectiveTokens(s string) ([]string, error) {
	var tokens []string
	var cur strings.Builder
	inQuote := false
	hasToken := false

	for i := 0; i < len(s); i++ {
		c := s[i]
		if inQuote {
			if c == '\\' && i+1 < len(s) && (s[i+1] == '"' || s[i+1] == '\\') {
				i++
				cur.WriteByte(s[i])
				continue
			}
			if c == '"' {
				inQuote = false
				continue
			}
			cur.WriteByte(c)
			continue
		}
		switch c {
		case '"':
			inQuote = true
			hasToken = true
		case ' ', '\t':
			if hasToken {
				tokens = append(tokens, cur.String())
				cur.Reset()
				hasToken = false
			}
		default:
			cur.WriteByte(c)
			hasToken = true
		}
	}
	if inQuote {
		return nil, fmt.Errorf("unterminated quote in genref:start directive")
	}
	if hasToken {
		tokens = append(tokens, cur.String())
	}
	return tokens, nil
}
