//go:build !linux

package xdg

// DetectReducedTransparency returns false on non-Linux hosts (macOS and
// Windows windows report their own OS-level reduce-transparency signals).
func DetectReducedTransparency() bool {
	return false
}
