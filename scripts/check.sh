#!/usr/bin/env bash
# Runs the same checks as CI. CI calls one step per job; run it with no
# arguments locally to run every step in order.
#
#   scripts/check.sh            # all steps
#   scripts/check.sh vet test   # selected steps
#   scripts/check.sh -l         # list steps
set -euo pipefail

cd "$(dirname "$0")/.."

export CGO_ENABLED=0

# Cross-compilation targets vetted and built from any host.
CROSS_TARGETS=(
	darwin/amd64 darwin/arm64
	linux/amd64 linux/arm64
	windows/amd64 windows/arm64
)

# Packages that build for the browser.
WASM_PKGS=(
	./term/backend/wasm/...
	./gfx/...
	./internal/gfx/platform/web/...
	./internal/gpu/webgl/...
)

# tree_state hashes tracked changes and untracked files so a step can tell
# whether it changed the tree, even when the tree was already dirty.
tree_state() {
	{
		git diff HEAD --binary
		git ls-files --others --exclude-standard
	} | git hash-object --stdin
}

# expect_unchanged runs a command and fails if it changed the tree.
expect_unchanged() {
	local before
	before=$(tree_state)
	"$@"
	if [ "$(tree_state)" != "$before" ]; then
		echo "'$*' changed files; commit the result:" >&2
		git status --short >&2
		return 1
	fi
}

step_mod() {
	expect_unchanged go mod tidy
}

step_fmt() {
	local files
	files=$(gofmt -l $(git ls-files '*.go'))
	if [ -n "$files" ]; then
		echo "gofmt needed:" >&2
		echo "$files" >&2
		return 1
	fi
}

step_vet() {
	go vet ./...
}

# step_cross vets and builds every CROSS_TARGETS entry, or only the
# GOOS/GOARCH pair passed as $1 (CI runs one target per job).
step_cross() {
	local targets=("${CROSS_TARGETS[@]}")
	if [ $# -gt 0 ]; then
		targets=("$1")
	fi
	for target in "${targets[@]}"; do
		echo "-- $target"
		GOOS=${target%/*} GOARCH=${target#*/} go vet ./...
		GOOS=${target%/*} GOARCH=${target#*/} go build ./...
	done
}

step_wasm() {
	GOOS=js GOARCH=wasm go vet "${WASM_PKGS[@]}"
	GOOS=js GOARCH=wasm go build "${WASM_PKGS[@]}"
}

step_examples() {
	go build ./examples/...
}

# step_test uses the race detector where it needs no cgo toolchain.
step_test() {
	if [ "$(go env GOOS)" = windows ]; then
		go test -tags kitestrict -timeout 60s ./...
		go test -timeout 60s -run '^TestDocumentTaskScope$' ./internal/engine
	else
		CGO_ENABLED=1 go test -race -tags kitestrict -timeout 60s ./...
		CGO_ENABLED=0 go test -timeout 60s ./...
	fi
}

step_generate() {
	expect_unchanged go generate ./...
}

build_devtools_ui() {
	(cd devtools/ui && npm ci && npm run build -- --emptyOutDir)
}

step_devtools() {
	expect_unchanged build_devtools_ui
}

# Linters only see files for the target OS, so each OS gets its own pass;
# otherwise *_linux.go and *_windows.go code is never linted from macOS.
LINT_GOOS=(darwin linux windows js)

# step_lint lints every LINT_GOOS entry, or only the GOOS passed as $1.
step_lint() {
	run_lint "${1:-}"
}

step_lint-new() {
	run_lint "${1:-}" --enable-only lll,gocognit,nlreturn \
		--new-from-merge-base "${KITE_LINT_BASE:-origin/main}"
}

run_lint() {
	local targets=("${LINT_GOOS[@]}")
	if [ -n "$1" ]; then
		targets=("$1")
	fi
	shift
	for goos in "${targets[@]}"; do
		local goarch=amd64
		if [ "$goos" = js ]; then
			goarch=wasm
		fi
		echo "-- $goos"
		GOOS=$goos GOARCH=$goarch golangci-lint run "$@"
	done
	# The website's example packages are generated and git-ignored.
	(cd website && go run ./wasm/cmd/genexamples && golangci-lint run "$@")
}

step_website() {
	GOOS=js GOARCH=wasm go vet ./term/backend/wasm
	(
		cd website
		npm ci
		go run ./wasm/cmd/genexamples
		go vet ./...
		GOOS=js GOARCH=wasm go vet ./wasm/term ./wasm/gfx
		CGO_ENABLED=1 go test -race -timeout 30s ./...
		npm run test:docs
		npm run check:docs
		npm run check:ref
		npm run test:wasm
		npm run build
		npm run check:links
	)
}

ALL_STEPS=(mod fmt vet cross wasm examples test generate devtools lint lint-new website)

if [ "${1:-}" = "-l" ]; then
	printf '%s\n' "${ALL_STEPS[@]}"
	exit 0
fi

if [ $# -eq 0 ]; then
	set -- "${ALL_STEPS[@]}"
fi

# "cross linux/arm64" runs one target; any other argument is a step name.
while [ $# -gt 0 ]; do
	step=$1
	shift
	if ! declare -F "step_$step" >/dev/null; then
		echo "unknown step: $step (see $0 -l)" >&2
		exit 2
	fi
	echo "== $step"
	if [ "$step" = cross ] && [ $# -gt 0 ] && [[ $1 == */* ]]; then
		step_cross "$1"
		shift
	elif [[ $step == lint || $step == lint-new ]] && [ $# -gt 0 ] &&
		[[ " ${LINT_GOOS[*]} " == *" $1 "* ]]; then
		"step_$step" "$1"
		shift
	else
		"step_$step"
	fi
done
