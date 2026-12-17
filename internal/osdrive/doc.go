//go:generate go run ../tools/gencabi -build darwin -out cabi_gen_darwin.go

// Package osdrive sends guarded desktop input for real-window tests.
// Use a session from one goroutine and always close it to restore the input source.
package osdrive
