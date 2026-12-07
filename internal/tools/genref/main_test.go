package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type stubGenerator struct {
	name string
	out  string
}

func (s *stubGenerator) Name() string { return s.name }
func (s *stubGenerator) Render(req Request) (string, error) {
	return s.out + ":" + req.Args["id"], nil
}

func repoRootFromTest(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	root := filepath.Clean(filepath.Join(wd, "..", "..", ".."))
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		t.Fatalf("could not locate repo root from %s: %v", wd, err)
	}
	return root
}

func TestParseStartDirective(t *testing.T) {
	tests := []struct {
		name     string
		line     string
		wantKind string
		wantArgs map[string]string
		wantErr  string
	}{
		{
			name:     "simple attributes",
			line:     "<!-- genref:start elements port=gfx -->",
			wantKind: "elements",
			wantArgs: map[string]string{"port": "gfx"},
		},
		{
			name:     "quoted attribute with spaces",
			line:     `<!-- genref:start props pkg=gfx type=TextInputProps omit=ElementProps details="Props (gfx.TextInputProps)" -->`,
			wantKind: "props",
			wantArgs: map[string]string{
				"pkg":     "gfx",
				"type":    "TextInputProps",
				"omit":    "ElementProps",
				"details": "Props (gfx.TextInputProps)",
			},
		},
		{
			name:    "empty directive",
			line:    "<!-- genref:start   -->",
			wantErr: "empty genref:start",
		},
		{
			name:    "missing kind",
			line:    "<!-- genref:start pkg=gfx -->",
			wantErr: "expected generator kind",
		},
		{
			name:    "unterminated quote",
			line:    `<!-- genref:start props details="unclosed -->`,
			wantErr: "unterminated quote",
		},
		{
			name:    "duplicate attribute",
			line:    "<!-- genref:start props pkg=gfx pkg=term -->",
			wantErr: "duplicate attribute",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			kind, args, err := parseStartDirective(tc.line)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("err = %v, want substring %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if kind != tc.wantKind {
				t.Fatalf("kind = %q, want %q", kind, tc.wantKind)
			}
			if len(args) != len(tc.wantArgs) {
				t.Fatalf("args = %v, want %v", args, tc.wantArgs)
			}
			for k, want := range tc.wantArgs {
				if args[k] != want {
					t.Fatalf("args[%q] = %q, want %q", k, args[k], want)
				}
			}
		})
	}
}

func TestPatchContentExtensibleAndFencedSafe(t *testing.T) {
	reg := NewRegistry()
	reg.Register(&stubGenerator{name: "custom", out: "rendered"})

	input := strings.Join([]string{
		"# Example",
		"",
		"```markdown",
		"<!-- genref:start custom id=ignored -->",
		"old fenced content",
		"<!-- genref:end -->",
		"```",
		"",
		"<!-- genref:start custom id=live -->",
		"stale body",
		"<!-- genref:end -->",
		"",
	}, "\n")

	got, blocks, err := PatchContent("example.md", input, ".", reg, NewPackageLoader("."))
	if err != nil {
		t.Fatalf("PatchContent failed: %v", err)
	}
	if blocks != 1 {
		t.Fatalf("blocks = %d, want 1", blocks)
	}
	if !strings.Contains(got, "old fenced content") {
		t.Fatalf("fenced code block should not have been modified:\n%s", got)
	}
	if !strings.Contains(got, "rendered:live") {
		t.Fatalf("expected live block to be patched:\n%s", got)
	}
	if strings.Contains(got, "stale body") {
		t.Fatalf("stale body should have been replaced:\n%s", got)
	}
}

func TestPatchContentErrors(t *testing.T) {
	reg := NewRegistry()
	reg.Register(&stubGenerator{name: "custom", out: "ok"})

	cases := []struct {
		name    string
		content string
		wantErr string
	}{
		{
			name:    "unclosed block",
			content: "<!-- genref:start custom id=a -->\nhello\n",
			wantErr: "unclosed genref:start",
		},
		{
			name:    "unexpected end",
			content: "hello\n<!-- genref:end -->\n",
			wantErr: "unexpected <!-- genref:end -->",
		},
		{
			name:    "nested start",
			content: "<!-- genref:start custom id=a -->\n<!-- genref:start custom id=b -->\n<!-- genref:end -->\n",
			wantErr: "nested genref:start",
		},
		{
			name:    "unknown kind",
			content: "<!-- genref:start nope -->\n<!-- genref:end -->\n",
			wantErr: `unknown genref kind "nope"`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := PatchContent("doc.md", tc.content, ".", reg, NewPackageLoader("."))
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("err = %v, want substring %q", err, tc.wantErr)
			}
		})
	}
}

func TestElementsGeneratorAgainstRealRepo(t *testing.T) {
	root := repoRootFromTest(t)
	loader := NewPackageLoader(root)
	gen := &ElementsGenerator{}

	for _, tc := range []struct {
		port        string
		wantEntries []string
	}{
		{
			port: "term",
			wantEntries: []string{
				"`term.Box` (`term.Div`)",
				"`element.Box`",
				"`term.TextArea` (`term.Textarea`)",
				"`term.Form`",
				"`term.Overlay`",
				"`term.Dialog`",
			},
		},
		{
			port: "gfx",
			wantEntries: []string{
				"`gfx.View` (`gfx.Div`)",
				"`element.View`",
				"`gfx.TextInput`",
				"`gfx.Select`, `gfx.SelectOption`",
				"`element.Select`, `element.Option`",
				"`gfx.Progress`",
				"`gfx.Image`",
				"`gfx.Dialog`",
			},
		},
	} {
		t.Run(tc.port, func(t *testing.T) {
			out, err := gen.Render(Request{
				RepoRoot: root,
				Kind:     "elements",
				Args:     map[string]string{"port": tc.port},
				Packages: loader,
			})
			if err != nil {
				t.Fatalf("Render(%s) failed: %v", tc.port, err)
			}
			for _, want := range tc.wantEntries {
				if !strings.Contains(out, want) {
					t.Errorf("port %s output missing %q:\n%s", tc.port, want, out)
				}
			}
		})
	}
}

func TestPropsGeneratorAgainstRealRepo(t *testing.T) {
	root := repoRootFromTest(t)
	loader := NewPackageLoader(root)
	gen := &PropsGenerator{}

	t.Run("gfx TextInputProps omit ElementProps with details", func(t *testing.T) {
		out, err := gen.Render(Request{
			RepoRoot: root,
			Kind:     "props",
			Args: map[string]string{
				"pkg":     "gfx",
				"type":    "TextInputProps",
				"omit":    "ElementProps",
				"details": "Props (`gfx.TextInputProps`)",
			},
			Packages: loader,
		})
		if err != nil {
			t.Fatalf("Render failed: %v", err)
		}
		for _, want := range []string{
			"<details>",
			"<summary>Props (<code>gfx.TextInputProps</code>)</summary>",
			"**Properties**",
			"| Property | Type | Description |",
			"| `Value` | `string` |",
			"| `Password` | `bool` |",
			"**Events**",
			"| Event | Type | Description |",
			"| `OnChange` | `func(string)` |",
			"Also accepts all shared `ElementProps` fields.",
			"</details>",
		} {
			if !strings.Contains(out, want) {
				t.Errorf("missing %q in output:\n%s", want, out)
			}
		}
		if strings.Contains(out, "| `Key` |") {
			t.Errorf("omitted base field Key should not appear:\n%s", out)
		}
	})

	t.Run("term ElementProps omit_suffix Capture", func(t *testing.T) {
		out, err := gen.Render(Request{
			RepoRoot: root,
			Kind:     "props",
			Args: map[string]string{
				"pkg":         "term",
				"type":        "ElementProps",
				"omit_suffix": "Capture",
			},
			Packages: loader,
		})
		if err != nil {
			t.Fatalf("Render failed: %v", err)
		}
		if !strings.Contains(out, "| `OnKeyDown` |") {
			t.Errorf("expected OnKeyDown in output:\n%s", out)
		}
		if strings.Contains(out, "OnKeyDownCapture") {
			t.Errorf("Capture handler should be omitted:\n%s", out)
		}
		if !strings.Contains(out, "On<Event>Capture") {
			t.Errorf("expected capture-phase note in output:\n%s", out)
		}
	})

	t.Run("gfx element OverlayConfig", func(t *testing.T) {
		out, err := gen.Render(Request{
			RepoRoot: root,
			Kind:     "props",
			Args:     map[string]string{"pkg": "gfx/element", "type": "OverlayConfig"},
			Packages: loader,
		})
		if err != nil {
			t.Fatalf("Render failed: %v", err)
		}
		for _, want := range []string{"| `Anchor` |", "| `Flip` |", "| `Placement` |", "| `ZIndex` |"} {
			if !strings.Contains(out, want) {
				t.Errorf("missing %q in output:\n%s", want, out)
			}
		}
		if strings.Contains(out, "| Is the ") {
			t.Errorf("expected leading 'Is the' to be cleaned:\n%s", out)
		}
		// Default ordering is alphabetical: Anchor < Flip < Placement < ZIndex.
		if !(strings.Index(out, "`Anchor`") < strings.Index(out, "`Flip`") &&
			strings.Index(out, "`Flip`") < strings.Index(out, "`Placement`") &&
			strings.Index(out, "`Placement`") < strings.Index(out, "`ZIndex`")) {
			t.Errorf("expected alphabetical ordering by default:\n%s", out)
		}

		declOut, err := gen.Render(Request{
			RepoRoot: root,
			Kind:     "props",
			Args:     map[string]string{"pkg": "gfx/element", "type": "OverlayConfig", "order": "decl"},
			Packages: loader,
		})
		if err != nil {
			t.Fatalf("Render order=decl failed: %v", err)
		}
		// Declaration order in OverlayConfig is Anchor, ZIndex, Placement, Flip.
		if !(strings.Index(declOut, "`Anchor`") < strings.Index(declOut, "`ZIndex`") &&
			strings.Index(declOut, "`ZIndex`") < strings.Index(declOut, "`Placement`") &&
			strings.Index(declOut, "`Placement`") < strings.Index(declOut, "`Flip`")) {
			t.Errorf("expected declaration ordering with order=decl:\n%s", declOut)
		}
	})
}

func TestFormatDoc(t *testing.T) {
	tests := []struct {
		raw    string
		symbol string
		want   string
	}{
		{
			raw:    `CheckedGlyph Custom glyph shown when checked (defaults to "[X]").`,
			symbol: "CheckedGlyph",
			want:   `Custom glyph shown when checked (defaults to "[X]").`,
		},
		{
			raw:    "Source is the image to display.",
			symbol: "Source",
			want:   "The image to display.",
		},
		{
			raw:    "RadioGroup owns a set of [Radio] elements.",
			symbol: "RadioGroup",
			want:   "Owns a set of `Radio` elements.",
		},
		{
			raw:    "Placeholder is shown while empty.",
			symbol: "Placeholder",
			want:   "Is shown while empty.",
		},
	}
	for _, tc := range tests {
		if got := FormatDoc(tc.raw, tc.symbol); got != tc.want {
			t.Errorf("FormatDoc(%q, %q) = %q, want %q", tc.raw, tc.symbol, got, tc.want)
		}
	}
}

func TestProcessDocsCheckAndWrite(t *testing.T) {
	tmp := t.TempDir()
	docsDir := filepath.Join(tmp, "docs")
	if err := os.MkdirAll(docsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	docPath := filepath.Join(docsDir, "sample.md")
	initial := "# Title\n\n<!-- genref:start custom id=42 -->\noutdated\n<!-- genref:end -->\n"
	if err := os.WriteFile(docPath, []byte(initial), 0o644); err != nil {
		t.Fatal(err)
	}

	reg := NewRegistry()
	reg.Register(&stubGenerator{name: "custom", out: "fresh"})

	// Check mode detects drift without writing.
	res, err := ProcessDocs(tmp, docsDir, reg, true)
	if err != nil {
		t.Fatalf("ProcessDocs check failed: %v", err)
	}
	if len(res.ChangedFiles) != 1 || res.ChangedFiles[0] != "docs/sample.md" {
		t.Fatalf("ChangedFiles = %v, want [docs/sample.md]", res.ChangedFiles)
	}
	stillRaw, _ := os.ReadFile(docPath)
	if string(stillRaw) != initial {
		t.Fatalf("check mode must not write files")
	}

	// Write mode updates the file.
	res, err = ProcessDocs(tmp, docsDir, reg, false)
	if err != nil {
		t.Fatalf("ProcessDocs write failed: %v", err)
	}
	if len(res.ChangedFiles) != 1 {
		t.Fatalf("ChangedFiles = %v, want 1", res.ChangedFiles)
	}

	// Second check mode sees zero drift.
	res, err = ProcessDocs(tmp, docsDir, reg, true)
	if err != nil {
		t.Fatalf("ProcessDocs second check failed: %v", err)
	}
	if len(res.ChangedFiles) != 0 {
		t.Fatalf("expected zero drift after write, got %v", res.ChangedFiles)
	}
}
