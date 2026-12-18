---
apiVersion: warp/v1alpha1
kind: Rule
metadata:
  name: go-style
  description: Readable Go layout for every Go file, including generated code
spec:
  triggers:
    globs:
      - "**/*.go"
      - "internal/tools/gen*/**"
    useWhen: Writing or reviewing any Go code, or a code generator
---
Background: `AGENTS.md` → "Coding conventions". Code is read far more than it is
written; optimise for a reader who skims top-down.

**Functions**
- Separate logical steps with one blank line: setup, validation, the work, the
  reply. A function that is one dense block of 15+ lines is not done.
- Nest at most three levels. Extract a named helper or return early instead of
  `else` chains and callbacks inside callbacks.

  ```go
  // Bad: HTTP → PostMacro → callback → if/else, four levels deep.
  // Good: the posted work calls buildReply(doc, win, query) (status, []byte).
  ```
- Multi-statement func literals never go on one line.

**Literals and calls**
- A struct literal, call or signature fits on one line, or puts one item per
  line with a trailing comma. Never wrap in the middle of a list.

  ```go
  // Bad
  m := &marked{Text: text, Start: start, CaretHidden: hidden,
      Targets: [][2]int{}}
  // Good
  m := &marked{
      Text:        text,
      Start:       start,
      CaretHidden: hidden,
      Targets:     [][2]int{},
  }
  ```
- Struct literals use field names, also for types in the same package:
  `idleWait{before: before, finish: finish}`, not `idleWait{before, finish}`.
- No bare numbers: `http.StatusBadRequest`, not `400`; limits and sizes are
  named constants with a short why-comment.

**Names and comments**
- Descriptive names outside tiny scopes: `start, end`, not `a, b`; a one-letter
  receiver or loop variable is fine.
- Non-trivial unexported types and functions get a one-line comment saying what
  they are or why they exist. Exported identifiers keep full doc comments.

**File order**
- Types, then constructors, then methods grouped by receiver, then helpers, so
  the file reads top-down.

**Generators**
- Generators (`internal/tools/gen*`) emit code that follows this rule; fix the
  template, never the generated file.

**Lint coverage**
- Repo-wide: `usestdlibvars` checks HTTP methods and status codes, `whitespace`
  checks block edges, and `nestif` flags conditional complexity of 6 or more.
- Changed lines outside generated output: `lll` checks 100 columns (tab = 4),
  `gocognit` flags function declarations scoring above 25, and `nlreturn`
  checks spacing before returns and branches.
- Review-only: exact nesting depth, logical step boundaries, list wrapping,
  keyed literals, bare numbers, naming, comments and file order.
