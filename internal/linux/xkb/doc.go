// Package xkb provides XKB keysym translation and pure-Go bindings to libxkbcommon.so.0.
package xkb

//go:generate go run ../../../internal/tools/gencabi -build linux -out cabi_gen_linux.go
