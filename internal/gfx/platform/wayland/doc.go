//go:generate go run ../../../../internal/tools/genwayland
//go:generate go run ../../../../internal/tools/gencabi -build "linux && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)" -out cabi_gen_linux.go

// Package wayland implements native Linux Wayland windows via libwayland-client.so.0 and xdg-shell.
package wayland
