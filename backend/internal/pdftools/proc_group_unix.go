//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package pdftools

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
	"time"
)

// configureProcessGroup puts the tool in its own process group and cancels the
// whole group on timeout/shutdown, so Poppler children (pdftoppm, pdftotext,
// pdfinfo, pdftohtml) do not outlive the Python process.
func configureProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return os.ErrProcessDone
		}
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		}
		return err
	}
	cmd.WaitDelay = 10 * time.Second
}
