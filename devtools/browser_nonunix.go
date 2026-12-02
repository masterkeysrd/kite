//go:build !unix

package devtools

import "os/exec"

func configureBrowserProcess(*exec.Cmd) {}
