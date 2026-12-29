//go:build !(linux || darwin || freebsd || netbsd || openbsd || dragonfly)

package pdftools

import (
	"os/exec"
	"time"
)

// configureProcessGroup uses os/exec's default process cancellation on
// platforms without POSIX process groups (local Windows development).
func configureProcessGroup(cmd *exec.Cmd) {
	cmd.WaitDelay = 10 * time.Second
}
