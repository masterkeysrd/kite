//go:generate go run ../../../../internal/tools/gencabi -build "linux && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)" -out cabi_gen_linux.go

// Package x11 implements native Linux X11/Xlib windows and translates X11 input to Kite events.
package x11
