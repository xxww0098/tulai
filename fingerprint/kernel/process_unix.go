//go:build !windows

package kernel

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
)

func configureCommand(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func killProcessTree(child *os.Process) error {
	if err := syscall.Kill(-child.Pid, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
		return child.Kill()
	}
	return nil
}
